package servo

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

const (
	maxDiff        = 4 << 20 // the longest diff that an answer holds, in bytes
	maxFiles       = 10000   // the most files that an answer lists
	maxRef         = 256     // the longest ref that the Servo takes
	maxInspections = 4       // the most inspections that run at once
	maxErrorText   = 4096    // the longest error text that goes to the core, in bytes
)

// extensionHarnesses are the harnesses that can take skills and plugins.
var extensionHarnesses = []string{"claude"}

var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// inspect answers m on c with an Inspected: its result, or only its error.
func (s *servo) inspect(ctx context.Context, c *conn, m protocol.Inspect) {
	got, err := s.inspection(ctx, m)
	if err == nil {
		var b []byte
		if b, err = protocol.Marshal(got); err == nil && len(b) > protocol.MaxBodyBytes {
			err = errors.New("the answer does not fit in a message")
		}
	}
	if err != nil {
		msg := errorText(err)
		got = protocol.Inspected{ID: m.ID, Error: &msg}
	}
	c.write(got)
}

// inspection reads the skill or the plugin at the link of m, and the diff
// from m.From when it is set. With no ref, it takes the last release that
// holds the folder, else HEAD.
func (s *servo) inspection(ctx context.Context, m protocol.Inspect) (protocol.Inspected, error) {
	ref, err := inspectRef(m)
	if err != nil {
		return protocol.Inspected{}, err
	}
	leave, err := s.inspectPlace(ctx)
	if err != nil {
		return protocol.Inspected{}, err
	}
	defer leave()
	unlock, err := s.lockSource(ctx, m.Source)
	if err != nil {
		return protocol.Inspected{}, err
	}
	defer unlock()
	mirror, ref, err := s.inspectedRef(ctx, m, ref)
	if err != nil {
		return protocol.Inspected{}, err
	}
	commit, err := s.git.output(ctx, mirror, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if _, answered := errors.AsType[*gitError](err); answered {
		return protocol.Inspected{}, errors.New("the ref is not a branch, a tag or a commit")
	} else if err != nil {
		return protocol.Inspected{}, err
	}
	dir := s.extensionsPath("inspect", m.ID.String())
	defer func() {
		// The answer is the result of the inspection: a tree that stays goes
		// at the next start of the Servo.
		_ = removeTree(dir)
	}()
	item := protocol.Extension{Source: m.Source, Path: m.Path, Commit: commit}
	err = s.writeTree(ctx, mirror, item, dir)
	if err != nil {
		return protocol.Inspected{}, err
	}
	got, err := readTree(ctx, dir)
	if err != nil {
		return protocol.Inspected{}, err
	}
	files, cut, err := listFiles(dir, maxFiles)
	if err != nil {
		return protocol.Inspected{}, err
	}
	got.ID, got.Commit, got.Files = m.ID, &commit, &files
	name, err := s.refName(ctx, mirror, ref)
	if err != nil {
		return protocol.Inspected{}, err
	}
	if name != "" {
		got.Ref = &name
	}
	if cut {
		got.FilesCut = &cut
	}
	if m.From != nil {
		err = s.compare(ctx, mirror, m, &got)
		if err != nil {
			return protocol.Inspected{}, err
		}
	}
	return got, nil
}

// compare gives got the diff of m.Path from m.From to its commit, and
// whether its commit comes after m.From.
func (s *servo) compare(ctx context.Context, mirror string, m protocol.Inspect, got *protocol.Inspected) error {
	commit := *got.Commit
	diff, cut, err := s.diff(ctx, mirror, m, commit)
	if err != nil {
		return err
	}
	got.Diff = &diff
	if cut {
		got.DiffCut = &cut
	}
	ahead, err := s.isAhead(ctx, mirror, commit, *m.From)
	if err != nil {
		return err
	}
	got.Ahead = &ahead
	return nil
}

// inspectRef gives the ref that m names, or "" for none, and refuses a ref
// that starts like a flag of git and a from that is no full commit id.
func inspectRef(m protocol.Inspect) (string, error) {
	ref := ""
	if m.Ref != nil {
		ref = *m.Ref
		if strings.HasPrefix(ref, "-") || len(ref) > maxRef || strings.ContainsFunc(ref, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
			return "", errors.New("the ref is not a branch, a tag or a commit")
		}
	}
	if m.From != nil && !commitPattern.MatchString(*m.From) {
		return "", fmt.Errorf("the source has no commit %s", *m.From)
	}
	return ref, nil
}

// inspectedRef gives the mirror of m.Source and the ref to read in it. A
// full commit id that the mirror holds needs no fetch, so Show Contents
// works with the source out of reach. With no ref, it is the last release
// that holds the folder of m, else HEAD. The caller holds lockSource of the
// source.
func (s *servo) inspectedRef(ctx context.Context, m protocol.Inspect, ref string) (string, string, error) {
	if commitPattern.MatchString(ref) {
		mirror, err := s.commitIn(ctx, m.Source, ref)
		return mirror, ref, err
	}
	mirror, err := s.mirror(ctx, m.Source, true)
	if err != nil || ref != "" {
		return mirror, ref, err
	}
	path := ""
	if m.Path != nil {
		path = *m.Path
	}
	tag, err := s.lastRelease(ctx, mirror, path)
	if err != nil || tag == "" {
		return mirror, "HEAD", err
	}
	return mirror, "refs/tags/" + tag, nil
}

// inspectPlace takes a place among the inspections that run, and gives the
// function that gives it back. The wait for a place ends with ctx, with its
// error.
func (s *servo) inspectPlace(ctx context.Context) (func(), error) {
	select {
	case s.inspections <- struct{}{}:
		return func() { <-s.inspections }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for a place to inspect: %w", context.Cause(ctx))
	}
}

// diff gives the diff of m.Path from m.From to commit, cut at maxDiff, and
// whether it is cut.
func (s *servo) diff(ctx context.Context, mirror string, m protocol.Inspect, commit string) (string, bool, error) {
	ok, err := s.hasCommit(ctx, mirror, *m.From)
	if err != nil {
		return "", false, err
	}
	if !ok {
		return "", false, fmt.Errorf("the source has no commit %s", *m.From)
	}
	path := "."
	if m.Path != nil && *m.Path != "" {
		path = *m.Path
	}
	w := &capWriter{limit: maxDiff}
	// No external diff or textconv of the person takes the place of the
	// patch.
	err = s.git.run(ctx, mirror, gitIO{out: w}, "diff", "--no-color", "--no-ext-diff", "--no-textconv",
		// The app reads a/ and b/, whatever diff.noprefix of the person says.
		"--src-prefix=a/", "--dst-prefix=b/", "--end-of-options", *m.From, commit, "--", path)
	if err != nil {
		return "", false, err
	}
	return strings.ToValidUTF8(string(w.buf), "\uFFFD"), w.cut, nil
}

// errorText gives the text of err for the core, which can quote a tree of
// anybody: valid UTF-8 of at most maxErrorText bytes, cut at a character
// with … at its end.
func errorText(err error) string {
	text := strings.ToValidUTF8(err.Error(), "\uFFFD")
	if len(text) <= maxErrorText {
		return text
	}
	n := maxErrorText - len("…")
	for !utf8.RuneStart(text[n]) {
		n--
	}
	return text[:n] + "…"
}

// capWriter keeps the first limit bytes written and drops the rest, with no
// error, so that git runs to its end.
type capWriter struct {
	buf   []byte
	limit int
	cut   bool
}

func (w *capWriter) Write(p []byte) (int, error) {
	n := len(p)
	if room := w.limit - len(w.buf); n > room {
		w.cut = true
		p = p[:room]
	}
	w.buf = append(w.buf, p...)
	return n, nil
}
