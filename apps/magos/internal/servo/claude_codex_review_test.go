package servo

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

var codexReview = flag.String("codex-review", "", "the git URL of a plugin with codex-review.sh in its skill review-loop: "+
	"TestClaudeCallsCodex runs that script in a session of the real claude, with the real codex")

// codexReviewLimit is the longest wait for the report: the script stops
// codex after 600 s.
const codexReviewLimit = 12 * time.Minute

// codexReport matches the count of findings in a report of Codex, as the
// check of the script does. A script that skips Codex prints none.
var codexReport = regexp.MustCompile(`(?i)count: \d+`)

// A Claude Code session calls codex as a review does: a plugin of the
// library runs its script in the clone of the repository, and gets the
// report of Codex. The environment is that of a Servo under launchd, so
// claude and codex come from the PATH of the login shell alone.
func TestClaudeCallsCodex(t *testing.T) {
	if *codexReview == "" {
		t.Skip("no -codex-review: the test runs the real claude and codex on the person's plans")
	}
	src := gitRepo(t)
	src.commit(map[string]string{"mean.py": "def mean(xs):\n    return sum(xs) / len(xs) if xs else 0\n"})
	src.commit(map[string]string{"mean.py": "def mean(xs):\n    return sum(xs) / len(xs)\n"})
	head, _, _ := strings.Cut(src.git("ls-remote", *codexReview, "HEAD"), "\t")
	require.Regexp(t, "^[0-9a-f]{40}$", head, "the commit of %s", *codexReview)
	launchdEnv(t)

	s, _, p := connected(t, Config{}, src.allowFile, func(s *servo) {
		s.gitProtocols = "https:file"
		s.start = &recorder{real: s.start, model: []string{"--model", "haiku"}}
	})
	plugin := protocol.Extension{ID: uuid.NewV7(), Source: *codexReview, Commit: head, Name: "craft"}
	m := startItems("claude", plugin)
	m.Repository, m.Connector, m.Clone = new("a/b"), new("acme-git"), new(src.url)
	m.Prompt = "First load the skill craft:review-loop with the Skill tool: it gives its base directory. " +
		"Then run `bash <base directory>/scripts/codex-review.sh HEAD~1` once, in the foreground with a Bash timeout " +
		"of 600000 ms. Do no other step of the skill, and search for no file. Then end your turn."
	// The person can have the plugin too: only the script in the tree that
	// Magos gave the session counts.
	script := filepath.Join(s.extensionsPath("sessions", m.Session.String()), plugin.ID.String(),
		"skills", "review-loop", "scripts", "codex-review.sh")
	ours := map[string]bool{}
	p.send(m)
	require.NoError(t, p.conn.SetReadDeadline(time.Now().Add(codexReviewLimit)))
	for {
		msg, err := p.r.Read()
		require.NoError(t, err, "no report of Codex")
		ev, ok := msg.(protocol.Event)
		require.True(t, ok, "want an event, got %#v", msg)
		t.Logf("%#v", ev.Body)
		switch b := ev.Body.(type) {
		case protocol.ToolCall:
			ours[b.CallID] = b.Name == "Bash" && strings.Contains(b.Arg, script)
		case protocol.ToolResult:
			if ours[b.CallID] && !b.IsError && codexReport.MatchString(b.Output) {
				require.Contains(t, b.Output, "mean.py", "the report names the defect of the clone")
				return
			}
		case protocol.TurnEnded, protocol.Ended:
			require.Fail(t, "the session ended its turn with no report of Codex")
		}
	}
}

// launchdEnv leaves the test only the variables that launchd gives a
// LaunchAgent, with its PATH, and the git settings of gitRepo. Each goes back
// when the test ends.
func launchdEnv(t *testing.T) {
	t.Helper()
	keep := []string{"HOME", "LOGNAME", "SHELL", "SSH_AUTH_SOCK", "TMPDIR", "USER"}
	for _, kv := range os.Environ() {
		name, value, _ := strings.Cut(kv, "=")
		if slices.Contains(keep, name) || strings.HasPrefix(name, "GIT_CONFIG_") {
			continue
		}
		t.Setenv(name, value)
		require.NoError(t, os.Unsetenv(name))
	}
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")
}
