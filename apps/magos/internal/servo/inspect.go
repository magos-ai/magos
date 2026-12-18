package servo

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

const (
	maxDiff  = 4 << 20 // the longest diff that an answer holds, in bytes
	maxFiles = 10000   // the most files that an answer lists
	maxRef   = 256     // the longest ref that the Servo takes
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
		msg := err.Error()
		got = protocol.Inspected{ID: m.ID, Error: &msg}
	}
	c.write(got)
}

// inspection reads the skill or the plugin at the link of m, and the diff
// from m.From when it is set.
func (s *servo) inspection(ctx context.Context, m protocol.Inspect) (protocol.Inspected, error) {
	ref := "HEAD"
	if m.Ref != nil {
		ref = *m.Ref
		if strings.HasPrefix(ref, "-") || len(ref) > maxRef || strings.ContainsFunc(ref, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
			return protocol.Inspected{}, errors.New("the ref is not a branch, a tag or a commit")
		}
	}
	if m.From != nil && !commitPattern.MatchString(*m.From) {
		return protocol.Inspected{}, fmt.Errorf("the source has no commit %s", *m.From)
	}
	defer s.lockSource(m.Source)()
	mirror, err := s.mirror(ctx, m.Source, true)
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
	defer func() { _ = removeTree(dir) }()
	item := protocol.Extension{Source: m.Source, Path: m.Path, Commit: commit}
	err = s.writeTree(ctx, mirror, item, dir)
	if err != nil {
		return protocol.Inspected{}, err
	}
	got, err := readTree(dir)
	if err != nil {
		return protocol.Inspected{}, err
	}
	files, cut, err := listFiles(dir, maxFiles)
	if err != nil {
		return protocol.Inspected{}, err
	}
	got.ID, got.Commit, got.Files = m.ID, &commit, &files
	if cut {
		got.FilesCut = &cut
	}
	if m.From != nil {
		diff, cut, err := s.diff(ctx, mirror, m, commit)
		if err != nil {
			return protocol.Inspected{}, err
		}
		got.Diff = &diff
		if cut {
			got.DiffCut = &cut
		}
	}
	return got, nil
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
	err = s.git.run(ctx, mirror, w, "diff", "--no-color", "--end-of-options", *m.From, commit, "--", path)
	if err != nil {
		return "", false, err
	}
	return strings.ToValidUTF8(string(w.buf), "\uFFFD"), w.cut, nil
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
