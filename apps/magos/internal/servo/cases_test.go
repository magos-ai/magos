package servo

import (
	"bufio"
	"bytes"
	"cmp"
	json "encoding/json/v2"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"unicode"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// A line of a recording has one prefix: "in: " for a line of stdout of the
// harness, "out: " for a line to its stdin, "err: " for a line of its stderr,
// "exit: " for its exit code in a case by hand, and "event: " for an event
// body that the Servo emitted, with no Taken, and a question with the nil id.

// recordedCase is a recorded session: the prompt of its start, and the
// forwards that its drive sends on its events. A case with no prompt is
// written by hand.
type recordedCase struct {
	name, prompt string
	drive        func(d *driver)
}

// harnessCases are the recorded sessions of one harness. recordCase runs
// "<harness> --version" for the version in the name of a recording.
type harnessCases struct {
	harness string // the name in a start, and the binary
	dir     string // the folder of the recordings
	cases   []recordedCase
	args    func(sid uuid.UUID) []string // the arguments that the adapter gives
	model   []string                     // the arguments that a recording adds
	filter  func() lineFilter            // nil: a recording keeps each line
}

// lineFilter gives the line to keep for a whole line with its prefix, and
// false for a line that a recording drops.
type lineFilter func(line string) (string, bool)

// testCases plays each case of h again through the adapter: what the Servo
// writes to the harness, and the events that it emits, are as recorded. With
// record, it records each case again with the real harness.
func testCases(t *testing.T, h harnessCases, record bool) {
	t.Helper()
	for _, c := range h.cases {
		t.Run(c.name, func(t *testing.T) {
			if record {
				recordCase(t, h, c)
				return
			}
			replayCase(t, h, c)
		})
	}
}

// driver drives a case: it reads the events of its session in order, and
// keeps each body that is not a Taken.
type driver struct {
	t    *testing.T
	p    *peer
	sid  uuid.UUID
	next int64
	kept []protocol.EventBody
}

// until reads the events of the session up to the first body of kind, and
// gives it. An end of the session before it fails the test.
func (d *driver) until(kind string) protocol.EventBody {
	d.t.Helper()
	for {
		ev := d.p.event(d.next)
		d.next++
		require.Equal(d.t, d.sid, ev.Session, "the session of event %d", ev.Seq)
		if _, ok := ev.Body.(protocol.Taken); ok {
			continue
		}
		d.kept = append(d.kept, ev.Body)
		got := kindOf(d.t, ev.Body)
		if got == kind {
			return ev.Body
		}
		require.NotEqual(d.t, "ended", got, "the session ended before a %s: %#v", kind, ev.Body)
	}
}

func (d *driver) send(text string) {
	d.t.Helper()
	d.p.send(protocol.Send{ID: uuid.NewV7(), Session: d.sid, Text: text})
}

func (d *driver) reply(q protocol.Question, options []int64, text string) {
	d.t.Helper()
	r := protocol.Reply{ID: uuid.NewV7(), Session: d.sid, Question: q.ID, Options: options}
	if text != "" {
		r.Text = &text
	}
	d.p.send(r)
}

// stop stops the session, and reads its events up to its end.
func (d *driver) stop() {
	d.t.Helper()
	d.p.send(protocol.Stop{ID: uuid.NewV7(), Session: d.sid})
	d.until("ended")
}

// kindOf gives the tag of an event body.
func kindOf(t *testing.T, b protocol.EventBody) string {
	t.Helper()
	raw, err := protocol.Marshal(b)
	require.NoError(t, err)
	var tag struct {
		Kind string `json:"kind"`
	}
	require.NoError(t, json.Unmarshal(raw, &tag))
	return tag.Kind
}

// eventLine gives the JSON of b for a recording: a question has the nil id.
func eventLine(t *testing.T, b protocol.EventBody) string {
	t.Helper()
	if q, ok := b.(protocol.Question); ok {
		q.ID = uuid.Nil()
		b = q
	}
	raw, err := protocol.Marshal(b)
	require.NoError(t, err)
	return string(raw)
}

// runCase runs c of h on a new Servo, changed by set, and gives the session and
// the bodies that its drive kept.
func runCase(t *testing.T, h harnessCases, c recordedCase, set func(*servo)) (uuid.UUID, []protocol.EventBody) {
	t.Helper()
	_, _, p := connected(t, Config{}, set)
	m := p.startHarness(h.harness, c.prompt, nil)
	d := &driver{t: t, p: p, sid: m.Session, next: 1}
	c.drive(d)
	return m.Session, d.kept
}

// caseFile gives the one recording of the case name in dir: the part of its file
// name after its first "-" is name.jsonl, as a version holds no "-".
func caseFile(t *testing.T, dir, name string) string {
	t.Helper()
	found := caseFiles(t, dir, name)
	require.Len(t, found, 1, "the recordings of the case %s", name)
	return found[0]
}

// caseFiles gives each recording of the case name in dir.
func caseFiles(t *testing.T, dir, name string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var found []string
	for _, e := range entries {
		if _, rest, ok := strings.Cut(e.Name(), "-"); ok && rest == name+".jsonl" {
			found = append(found, filepath.Join(dir, e.Name()))
		}
	}
	return found
}

func replayCase(t *testing.T, h harnessCases, c recordedCase) {
	t.Helper()
	b, err := os.ReadFile(caseFile(t, h.dir, c.name))
	require.NoError(t, err)
	var stream, events []string
	var stdout strings.Builder
	for line := range strings.Lines(string(b)) {
		line = strings.TrimSuffix(line, "\n")
		if ev, ok := strings.CutPrefix(line, "event: "); ok {
			events = append(events, ev)
			continue
		}
		if in, ok := strings.CutPrefix(line, "in: "); ok {
			stdout.WriteString(in + "\n")
		}
		stream = append(stream, line)
	}
	mock := &starterMock{startFunc: func(_ string, argv []string, sid uuid.UUID) (harnessProc, error) {
		assert.Equal(t, append([]string{h.harness}, h.args(sid)...), argv)
		return play(t, stream), nil
	}}
	var srv *servo
	sid, kept := runCase(t, h, c, func(s *servo) { s.start = mock; srv = s })
	got := make([]string, len(kept))
	for i, b := range kept {
		got[i] = eventLine(t, b)
	}
	assert.Equal(t, events, got, "the events of the case")
	log, err := os.ReadFile(srv.logPath(sid))
	require.NoError(t, err)
	assert.Equal(t, stdout.String(), string(log), "the harness log holds the stdout of the harness")
}

// play gives a process that plays stream. It writes each in line to stdout
// and each err line to stderr. At each out line it reads a line of stdin,
// which must equal it as JSON, with the request_id of a control_request
// that the Servo makes. With an exit line, it ends after the stream; else it
// reads stdin to its end first, as a harness ends at the end of its input.
func play(t *testing.T, stream []string) harnessProc {
	t.Helper()
	inR, inW, err := os.Pipe()
	require.NoError(t, err)
	outR, outW, err := os.Pipe()
	require.NoError(t, err)
	errR, errW, err := os.Pipe()
	require.NoError(t, err)
	// The exit code is read here: a require ends only the goroutine of the
	// test.
	var exit error
	for _, line := range stream {
		if body, ok := strings.CutPrefix(line, "exit: "); ok {
			n, err := strconv.Atoi(body)
			require.NoError(t, err)
			exit = exitError(n)
		}
	}
	done := make(chan error, 1)
	ended := make(chan struct{})
	var once sync.Once
	end := func() {
		once.Do(func() {
			close(ended)
			outW.Close()
			errW.Close()
			inR.Close()
		})
	}
	go func() {
		defer end()
		in := bufio.NewReader(inR)
		for _, line := range stream {
			prefix, body, _ := strings.Cut(line, ": ")
			switch prefix {
			case "in":
				_, _ = outW.WriteString(body + "\n")
			case "err":
				_, _ = errW.WriteString(body + "\n")
			case "out":
				got, err := in.ReadString('\n')
				if !assert.NoError(t, err, "want the line %s", body) {
					done <- nil
					return
				}
				sameLine(t, body, got)
			}
		}
		if exit == nil {
			rest, err := io.ReadAll(in)
			assert.NoError(t, err)
			assert.Empty(t, string(rest), "lines to the harness past the recording")
		}
		done <- exit
	}()
	return harnessProc{
		stdin: inW, stdout: outR, stderr: errR,
		wait: func() error { return <-done },
		// The group of each harness gets its signals at its end: only a
		// signal before the end of the replay is wrong.
		kill: func(syscall.Signal) error {
			select {
			case <-ended:
			default:
				assert.Fail(t, "the replay got a signal before its end")
				end()
			}
			return nil
		},
	}
}

// exitError is the error of a process that ended with a code other than 0.
type exitError int

func (c exitError) Error() string { return "exit status " + strconv.Itoa(int(c)) }
func (c exitError) ExitCode() int { return int(c) }

// sameLine checks that got equals the recorded line want as JSON. The
// request_id of a control_request is the Servo's own, so it counts as equal.
func sameLine(t *testing.T, want, got string) {
	t.Helper()
	var w, g map[string]any
	if !assert.NoError(t, json.Unmarshal([]byte(want), &w), want) || !assert.NoError(t, json.Unmarshal([]byte(got), &g), got) {
		return
	}
	if w["type"] == "control_request" {
		g["request_id"] = w["request_id"]
	}
	assert.Equal(t, w, g, "a line to the harness")
}

// recordCase runs c with the real harness of h, on the model of h, and writes
// its recording, scrubbed, in place of the recordings of the case.
func recordCase(t *testing.T, h harnessCases, c recordedCase) {
	t.Helper()
	if c.prompt == "" {
		t.Skip("a case by hand")
	}
	t.Setenv("PATH", os.Getenv("PATH"))
	out, err := exec.Command(h.harness, "--version").Output()
	require.NoError(t, err)
	version := versionOf(string(out))
	require.NotEmpty(t, version, "the version in %q", out)
	rec := &recorder{real: &execStarter{login: &loginEnv{shell: cmp.Or(os.Getenv("SHELL"), "/bin/zsh")}}, model: h.model}
	if h.filter != nil {
		rec.keep = h.filter()
	}
	sid, kept := runCase(t, h, c, func(s *servo) { s.start = rec })
	lines := rec.lines
	for _, b := range kept {
		lines = append(lines, "event: "+eventLine(t, b))
	}
	text := scrub(t, strings.Join(lines, "\n")+"\n", sid)
	require.NoError(t, os.MkdirAll(h.dir, 0o700))
	for _, f := range caseFiles(t, h.dir, c.name) {
		require.NoError(t, os.Remove(f))
	}
	require.NoError(t, os.WriteFile(filepath.Join(h.dir, version+"-"+c.name+".jsonl"), []byte(text), 0o600))
}

// scrub replaces the home folder with ~, the temp folder with <tmp>, and the
// session sid with a fixed id. Claude Code names a folder of its own after
// the path of its folder, with "-" for "/", so each path goes in that form
// too.
func scrub(t *testing.T, text string, sid uuid.UUID) string {
	t.Helper()
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	tmp := filepath.Clean(os.TempDir())
	resolved, err := filepath.EvalSymlinks(tmp)
	require.NoError(t, err)
	var pairs []string
	for _, p := range [][2]string{{resolved, "<tmp>"}, {tmp, "<tmp>"}, {home, "~"}} {
		pairs = append(pairs, p[0], p[1], strings.ReplaceAll(p[0], "/", "-"), p[1])
	}
	return strings.NewReplacer(append(pairs, sid.String(), "00000000-0000-7000-8000-000000000000")...).Replace(text)
}

// recorder starts the real harness with the arguments model added, and keeps
// each line of its stdout, stdin and stderr, with its prefix, in order, as
// keep gives it.
type recorder struct {
	real  starter
	model []string
	keep  lineFilter // nil keeps each line as it is
	mu    sync.Mutex
	lines []string
}

func (r *recorder) start(dir string, argv []string, sid uuid.UUID) (harnessProc, error) {
	p, err := r.real.start(dir, append(slices.Clone(argv), r.model...), sid)
	if err != nil {
		return p, err
	}
	p.stdout = io.TeeReader(p.stdout, &lineWriter{r: r, prefix: "in: "})
	p.stderr = io.TeeReader(p.stderr, &lineWriter{r: r, prefix: "err: "})
	p.stdin = struct {
		io.Writer
		io.Closer
	}{io.MultiWriter(&lineWriter{r: r, prefix: "out: "}, p.stdin), p.stdin}
	return p, nil
}

// lineWriter keeps each whole line written to it in its recorder.
type lineWriter struct {
	r      *recorder
	prefix string
	buf    []byte
}

func (w *lineWriter) Write(b []byte) (int, error) {
	w.buf = append(w.buf, b...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			return len(b), nil
		}
		line, ok := w.prefix+string(w.buf[:i]), true
		w.r.mu.Lock()
		if w.r.keep != nil {
			line, ok = w.r.keep(line)
		}
		if ok {
			w.r.lines = append(w.r.lines, line)
		}
		w.r.mu.Unlock()
		w.buf = w.buf[i+1:]
	}
}

// emailText matches an e-mail address.
var emailText = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+\.[A-Za-z.]+`)

// A recording holds no path of a person, no e-mail address, and no field of
// an account.
func TestRecordingsHoldNoPrivateText(t *testing.T) {
	files, err := filepath.Glob("testdata/*/*.jsonl")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		require.NoError(t, err)
		assert.Empty(t, privateText(string(b)), f)
	}
}

// A line that Claude Code writes with half of a UTF-16 pair is checked too.
func TestPrivateTextOnALoneSurrogate(t *testing.T) {
	assert.NotEmpty(t, privateText(`in: {"text":"abc\ud83d","account_uuid":"x"}`+"\n"))
}

// privateText gives each part of text that a recording must not hold: a
// path of a person, an e-mail address, the host name, and the key of a field
// of an account or of the computer.
func privateText(text string) []string {
	var found []string
	if host, err := os.Hostname(); err == nil {
		short, _, _ := strings.Cut(host, ".")
		for _, h := range []string{host, short} {
			// A name of 3 letters or fewer, and localhost, are words of any
			// text.
			if len(h) > 3 && h != "localhost" && strings.Contains(text, h) {
				found = append(found, h)
			}
		}
	}
	for _, s := range []string{"/Users/", "/home/", "/var/folders/", "/private/var/", "-Users-", "-home-", "-var-folders-"} {
		if strings.Contains(text, s) {
			found = append(found, s)
		}
	}
	found = append(found, emailText.FindAllString(text, -1)...)
	for line := range strings.Lines(text) {
		_, body, _ := strings.Cut(line, ": ")
		var v any
		if json.Unmarshal([]byte(body), &v, lenient) == nil {
			found = append(found, accountKeys(v)...)
		}
	}
	return found
}

// accountKeys gives each key in v that names a part of an account or of the
// computer.
func accountKeys(v any) []string {
	var found []string
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			lk := strings.ToLower(k)
			for _, s := range []string{"account", "organization", "email", "user_id", "codexhome", "installationid", "hostname", "plantype"} {
				if strings.Contains(lk, s) {
					found = append(found, k)
				}
			}
			found = append(found, accountKeys(x)...)
		}
	case []any:
		for _, x := range v {
			found = append(found, accountKeys(x)...)
		}
	}
	return found
}

// versionOf gives the first field of out that starts with a digit: the
// version that "<harness> --version" prints.
func versionOf(out string) string {
	for f := range strings.FieldsSeq(out) {
		if unicode.IsDigit(rune(f[0])) {
			return f
		}
	}
	return ""
}

func TestVersionOf(t *testing.T) {
	assert.Equal(t, "2.1.2", versionOf("2.1.2 (Claude Code)\n"))
	assert.Equal(t, "0.178.0", versionOf("codex-cli 0.178.0\n"))
}
