package servo

import (
	"bufio"
	"bytes"
	"cmp"
	json "encoding/json/v2"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

var recordClaude = flag.Bool("record-claude", false, "TestClaudeCases records each case again with the real claude, on Claude Haiku")

// recordings is the folder of the recorded sessions. A line of a recording
// has one prefix: "in: " for a line of stdout of Claude Code, "out: " for a
// line to its stdin, "err: " for a line of its stderr, "exit: " for its exit
// code in a case by hand, and "event: " for an event body that the Servo
// emitted, with no Taken, and a question with the nil id.
const recordings = "testdata/claude"

// claudeCase is a recorded session: the prompt of its start, and the
// forwards that its drive sends on its events. A case with no prompt is
// written by hand.
type claudeCase struct {
	name, prompt string
	drive        func(d *driver)
}

var claudeCases = []claudeCase{
	{"question", `Use the AskUserQuestion tool once: ask which greeting I prefer, with the options hello and hi, ` +
		`and put " (Recommended)" at the end of the label of hello. Then say my answer and follow my note.`,
		func(d *driver) {
			q := d.until("question").(protocol.Question)
			d.reply(q, []int64{0}, "say it twice")
			d.until("turnEnded")
			d.stop()
		}},
	{"two-questions", `Use the AskUserQuestion tool once, with two questions: my color, with the options red and blue, ` +
		`and my fruits, with the options apple, pear and plum, as a multiSelect. Then repeat my answers.`,
		func(d *driver) {
			q1 := d.until("question").(protocol.Question)
			q2 := d.until("question").(protocol.Question)
			d.reply(q1, []int64{1}, "")
			d.reply(q2, []int64{0, 2}, "")
			d.until("turnEnded")
			d.stop()
		}},
	{"send-during-bash", "Run `sleep 3` with the Bash tool, then say done.",
		func(d *driver) {
			d.until("toolCall")
			d.send("Also end your reply with the word banana.")
			d.until("turnEnded")
			d.stop()
		}},
	{"send-during-question", "Use the AskUserQuestion tool once: ask if I want tea or coffee. Then say my answer.",
		func(d *driver) {
			q := d.until("question").(protocol.Question)
			d.send("Hello.")
			d.reply(q, []int64{0}, "")
			d.until("turnEnded")
			d.stop()
		}},
	{"stop-during-bash", "Run `sleep 30` with the Bash tool, then say done.",
		func(d *driver) {
			d.until("toolCall")
			d.stop()
		}},
	{"turn-then-send", "Say hi in one word.",
		func(d *driver) {
			d.until("turnEnded")
			d.send("Now say bye in one word.")
			d.until("turnEnded")
			d.stop()
		}},
	{"sub-agent", "Use the Agent tool with run_in_background set to false: a sub-agent runs `echo hi` with the Bash tool " +
		"and tells you its output. Wait for it, then tell me that output.",
		func(d *driver) {
			d.until("turnEnded")
			d.stop()
		}},
	{"background", "Start `ping -c 4 127.0.0.1` with the Bash tool with run_in_background set to true. " +
		"Do not wait for it: end your turn at once with the word started. When it finishes, say its packet loss.",
		func(d *driver) {
			d.until("turnEnded")
			d.until("turnEnded")
			d.stop()
		}},
	{"exit-by-hand", "",
		func(d *driver) { d.until("ended") }},
	// A reply to a question that Claude Code took back writes nothing, and a
	// stop in a turn that Claude Code starts by itself cancels it.
	{"controls-by-hand", "",
		func(d *driver) {
			q := d.until("question").(protocol.Question)
			d.until("turnEnded")
			d.reply(q, []int64{0}, "")
			d.until("toolCall")
			d.stop()
		}},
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
	d.p.send(protocol.Send{ID: uuid.NewV7(), Session: d.sid, Text: text})
}

func (d *driver) reply(q protocol.Question, options []int64, text string) {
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

// runCase runs c on a new Servo, changed by set, and gives the session and
// the bodies that its drive kept.
func runCase(t *testing.T, c claudeCase, set func(*servo)) (uuid.UUID, []protocol.EventBody) {
	t.Helper()
	_, _, p := connected(t, Config{}, set)
	m := p.startClaude(c.prompt, nil)
	d := &driver{t: t, p: p, sid: m.Session, next: 1}
	c.drive(d)
	return m.Session, d.kept
}

// Each recorded session plays again through the adapter: what the Servo
// writes to Claude Code, and the events that it emits, are as recorded.
func TestClaudeCases(t *testing.T) {
	for _, c := range claudeCases {
		t.Run(c.name, func(t *testing.T) {
			if *recordClaude {
				recordCase(t, c)
				return
			}
			replayCase(t, c)
		})
	}
}

// caseFile gives the one recording of the case name: the part of its file
// name after its first "-" is name.jsonl, as a version holds no "-".
func caseFile(t *testing.T, name string) string {
	t.Helper()
	found := caseFiles(t, name)
	require.Len(t, found, 1, "the recordings of the case %s", name)
	return found[0]
}

// caseFiles gives each recording of the case name.
func caseFiles(t *testing.T, name string) []string {
	t.Helper()
	entries, err := os.ReadDir(recordings)
	require.NoError(t, err)
	var found []string
	for _, e := range entries {
		if _, rest, ok := strings.Cut(e.Name(), "-"); ok && rest == name+".jsonl" {
			found = append(found, filepath.Join(recordings, e.Name()))
		}
	}
	return found
}

func replayCase(t *testing.T, c claudeCase) {
	b, err := os.ReadFile(caseFile(t, c.name))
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
	mock := &starterMock{startFunc: func(bin, _ string, args []string, sid uuid.UUID) (harnessProc, error) {
		assert.Equal(t, "claude", bin)
		assert.Equal(t, append(slices.Clone(claudeArgs), "--session-id", sid.String()), args)
		return play(t, stream), nil
	}}
	var srv *servo
	sid, kept := runCase(t, c, func(s *servo) { s.start = mock; srv = s })
	got := make([]string, len(kept))
	for i, b := range kept {
		got[i] = eventLine(t, b)
	}
	assert.Equal(t, events, got, "the events of the case")
	log, err := os.ReadFile(srv.logPath(sid))
	require.NoError(t, err)
	assert.Equal(t, stdout.String(), string(log), "the harness log holds the stdout of Claude Code")
}

// play gives a process that plays stream. It writes each in line to stdout
// and each err line to stderr. At each out line it reads a line of stdin,
// which must equal it as JSON, with the request_id of a control_request
// that the Servo makes. With an exit line, it ends after the stream; else it
// reads stdin to its end first, as Claude Code ends at the end of its input.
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
	var once sync.Once
	end := func() {
		once.Do(func() {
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
			assert.Empty(t, string(rest), "lines to Claude Code past the recording")
		}
		done <- exit
	}()
	return harnessProc{
		stdin: inW, stdout: outR, stderr: errR,
		wait: func() error { return <-done },
		kill: func() error {
			assert.Fail(t, "the replay killed the process")
			end()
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
	assert.Equal(t, w, g, "a line to Claude Code")
}

// recordCase runs c with the real claude, on Claude Haiku, and writes its
// recording, scrubbed, in place of the recordings of the case.
func recordCase(t *testing.T, c claudeCase) {
	if c.prompt == "" {
		t.Skip("a case by hand")
	}
	t.Setenv("PATH", os.Getenv("PATH"))
	out, err := exec.Command("claude", "--version").Output()
	require.NoError(t, err)
	version := strings.Fields(string(out))[0]
	rec := &recorder{real: &execStarter{shell: cmp.Or(os.Getenv("SHELL"), "/bin/zsh")}}
	sid, kept := runCase(t, c, func(s *servo) { s.start = rec })
	lines := rec.lines
	for _, b := range kept {
		lines = append(lines, "event: "+eventLine(t, b))
	}
	text := scrub(t, strings.Join(lines, "\n")+"\n", sid)
	require.NoError(t, os.MkdirAll(recordings, 0o700))
	for _, f := range caseFiles(t, c.name) {
		require.NoError(t, os.Remove(f))
	}
	require.NoError(t, os.WriteFile(filepath.Join(recordings, version+"-"+c.name+".jsonl"), []byte(text), 0o600))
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

// recorder starts the real claude with --model haiku, and keeps each line of
// its stdout, stdin and stderr, with its prefix, in order.
type recorder struct {
	real  starter
	mu    sync.Mutex
	lines []string
}

func (r *recorder) start(bin, dir string, args []string, sid uuid.UUID) (harnessProc, error) {
	p, err := r.real.start(bin, dir, append(slices.Clone(args), "--model", "haiku"), sid)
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
		w.r.mu.Lock()
		w.r.lines = append(w.r.lines, w.prefix+string(w.buf[:i]))
		w.r.mu.Unlock()
		w.buf = w.buf[i+1:]
	}
}

// emailText matches an e-mail address.
var emailText = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+\.[A-Za-z.]+`)

// A recording holds no path of a person, no e-mail address, and no field of
// an account.
func TestRecordingsHoldNoPrivateText(t *testing.T) {
	entries, err := os.ReadDir(recordings)
	require.NoError(t, err)
	require.NotEmpty(t, entries)
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(recordings, e.Name()))
		require.NoError(t, err)
		assert.Empty(t, privateText(string(b)), e.Name())
	}
}

// A line that Claude Code writes with half of a UTF-16 pair is checked too.
func TestPrivateTextOnALoneSurrogate(t *testing.T) {
	assert.NotEmpty(t, privateText(`in: {"text":"abc\ud83d","account_uuid":"x"}`+"\n"))
}

// privateText gives each part of text that a recording must not hold: a
// path of a person, an e-mail address, and the key of a field of an account.
func privateText(text string) []string {
	var found []string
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

// accountKeys gives each key in v that names a part of an account.
func accountKeys(v any) []string {
	var found []string
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			lk := strings.ToLower(k)
			for _, s := range []string{"account", "organization", "email", "user_id"} {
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
