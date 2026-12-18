package servo

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

const sketchSkill = "---\nname: sketch\ndescription: draws\n---\n"

// item gives an item of r: the folder path of commit, named name.
func (r *testRepo) item(commit, path, name string) protocol.Extension {
	return protocol.Extension{ID: uuid.NewV7(), Source: r.url, Path: new(path), Commit: commit, Name: name}
}

// itemsRepo gives a repository whose one commit holds the plugin demo in
// plugin, the skill sketch in sketch and a folder docs of neither kind, and
// the id of that commit.
func itemsRepo(t *testing.T) (*testRepo, string) {
	t.Helper()
	repo := gitRepo(t)
	commit := repo.commit(map[string]string{
		"plugin/.claude-plugin/plugin.json": demoPlugin,
		"sketch/SKILL.md":                   sketchSkill,
		"docs/README.md":                    "# demo\n",
	})
	return repo, commit
}

// startItems gives the start of a new session of harness with items, for
// the test to send.
func startItems(harness string, items ...protocol.Extension) protocol.Start {
	return protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: harness, Prompt: "Hello.", Extensions: &items}
}

// A session gets the tree of its plugin by --plugin-dir, and its skill by a
// link in the folder of --add-dir. Each tree is new: what the session wrote
// into its trees goes at its end.
func TestClaudeGetsItsExtensions(t *testing.T) {
	plugins, skills := gitRepo(t), gitRepo(t)
	plugin := plugins.item(plugins.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin}), "", "demo")
	skill := skills.item(skills.commit(map[string]string{"sketch/SKILL.md": sketchSkill}), "sketch", "sketch")
	s, _, p := connected(t, Config{}, fakeHarness(t, "claude", "chat"), plugins.allowFile)
	m := startItems("claude", plugin, skill)
	p.send(m)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, claudeStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{})
	ext := s.extensionsPath("sessions", m.Session.String())
	pluginDir := filepath.Join(ext, plugin.ID.String())
	want := append(slices.Clone(claudeArgs), "--settings", claudeSettings(nil), "--plugin-dir", pluginDir,
		"--add-dir", filepath.Join(ext, "skills"), "--session-id", m.Session.String())
	assert.Equal(t, want, fakeInfoOf(t, s, m.Session).Args)
	target, err := os.Readlink(filepath.Join(ext, "skills", ".claude", "skills", "sketch"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(ext, skill.ID.String()), target)

	require.NoError(t, os.WriteFile(filepath.Join(pluginDir, "extra"), nil, 0o600))
	readOnlyFolder(t, filepath.Join(pluginDir, "cache"))
	p.stopSession(5, m.Session)
	p.bodies(6, m.Session, protocol.Ended{Outcome: protocol.EndingDone})
	require.Eventually(t, func() bool { _, err := os.Lstat(ext); return errors.Is(err, fs.ErrNotExist) },
		waitLimit, 10*time.Millisecond, "the trees of the session")

	next := startItems("claude", plugin, skill)
	left := filepath.Join(s.extensionsPath("sessions", next.Session.String()), plugin.ID.String())
	p.send(next)
	p.bodies(7, next.Session, protocol.Taken{Command: next.ID}, claudeStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{})
	assert.NoFileExists(t, filepath.Join(left, "extra"))
	assert.FileExists(t, filepath.Join(left, ".claude-plugin", "plugin.json"))
}

// The plugins that the settings of the checkout turn on come from the
// person's install, so the session turns them off.
func TestClaudeTurnsOffTheCheckoutPlugins(t *testing.T) {
	dir := t.TempDir()
	// The clone is there already, so the start runs no git.
	checkout := filepath.Join(dir, "repos", "acme-git", "a", "b")
	require.NoError(t, os.MkdirAll(filepath.Join(checkout, ".git"), 0o700))
	require.NoError(t, os.Mkdir(filepath.Join(checkout, ".claude"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(checkout, ".claude", "settings.json"),
		[]byte(`{"enabledPlugins":{"b@m":true,"a@m":true,"c@m":false}}`), 0o600))
	_, _, p := connected(t, Config{Dir: dir}, fakeHarness(t, "claude", "chat"))
	m := protocol.Start{ID: uuid.NewV7(), Session: uuid.NewV7(), Harness: "claude", Prompt: "Hello.",
		Repository: new("a/b"), Connector: new("acme-git"), Clone: new("https://example.com/a/b.git")}
	p.send(m)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, claudeStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{})
	args := fakeInfoIn(t, checkout).Args
	i := slices.Index(args, "--settings")
	require.GreaterOrEqual(t, i, 0, "--settings in %v", args)
	assert.Equal(t, `{"autoMemoryEnabled":false,"disableClaudeAiConnectors":true,"enabledPlugins":{"a@m":false,"b@m":false}}`, args[i+1])
}

// A start whose items the Servo cannot give ends the session as failed, with
// a reason of at most 4096 bytes, starts no claude, and leaves no tree. Two
// items of one source take its lock in turn.
func TestClaudeExtensionFailures(t *testing.T) {
	repo, commit := itemsRepo(t)
	long := repo.commit(map[string]string{"long/.claude-plugin/plugin.json": longPlugin})
	missing := protocol.Extension{ID: uuid.NewV7(), Source: "file://" + filepath.Join(t.TempDir(), "missing"), Commit: commit, Name: "demo"}
	for _, tc := range []struct {
		name  string
		items []protocol.Extension
		want  string
	}{
		{"a commit that the source lacks", []protocol.Extension{repo.item(strings.Repeat("ab", 20), "plugin", "demo")},
			"the extension demo: the source has no commit"},
		{"a source that git cannot read", []protocol.Extension{missing}, "the extension demo: "},
		{"a tree of neither kind", []protocol.Extension{repo.item(commit, "docs", "docs")}, "neither"},
		{"two plugins of one name", []protocol.Extension{repo.item(commit, "plugin", "demo"), repo.item(commit, "plugin", "demo")},
			"two plugins are named demo"},
		{"two skills of one name", []protocol.Extension{repo.item(commit, "sketch", "sketch"), repo.item(commit, "sketch", "sketch")},
			"two skills are named sketch"},
		{"a missing path", []protocol.Extension{repo.item(commit, "missing", "missing")}, "the commit has no folder"},
		{"an error past 4096 bytes", []protocol.Extension{repo.item(long, "long", "long")}, "…"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _, p := connected(t, Config{}, fakeHarness(t, "claude", "chat"), repo.allowFile)
			m := startItems("claude", tc.items...)
			p.send(m)
			p.bodies(1, m.Session, protocol.Taken{Command: m.ID})
			e := body[protocol.Ended](p, 2, m.Session)
			assert.Equal(t, protocol.EndingFailed, e.Outcome)
			assert.Contains(t, e.Text, tc.want)
			assert.LessOrEqual(t, len(e.Text), 4096)
			assert.NoFileExists(t, filepath.Join(s.cfg.Dir, "sessions", m.Session.String(), "fake.json"), "claude started")
			assert.NoDirExists(t, s.extensionsPath("sessions", m.Session.String()))
		})
	}
}

// The init line proves the setup of the session: a plugin that did not load,
// a plugin of the computer, or a connector of the claude.ai account, ends the
// session as failed. A plugin of Claude Code itself stops nothing: the init
// line of the fake always has one.
func TestClaudeInitChecks(t *testing.T) {
	repo, commit := itemsRepo(t)
	for _, tc := range []struct {
		name, env string
		items     []protocol.Extension
		want      string
	}{
		{"a plugin that did not load", "MAGOS_FAKE_DROP_PLUGINS", []protocol.Extension{repo.item(commit, "plugin", "demo")},
			"Claude Code did not load the plugin demo"},
		{"a plugin of the computer", "MAGOS_FAKE_SYNCED", nil,
			"Claude Code gave the session the plugin x of this computer: update Claude Code"},
		{"a connector of the account", "MAGOS_FAKE_CONNECTOR", nil,
			"Claude Code gave the session the connector claude.ai Mail of the claude.ai account: update Claude Code"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(tc.env, "1")
			s, _, p := connected(t, Config{}, fakeHarness(t, "claude", "chat"), repo.allowFile)
			m := startItems("claude", tc.items...)
			p.send(m)
			p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, failed(tc.want))
			ended(t, fakeInfoOf(t, s, m.Session).Pid)
		})
	}
}

// A harness that takes no skill or plugin starts as it would with none, and
// the log names what it skipped.
func TestCodexSkipsExtensions(t *testing.T) {
	logs := captureLog(t)
	s, _, p := connected(t, Config{}, fakeHarness(t, "codex", "chat"))
	item := func(name string) protocol.Extension {
		return protocol.Extension{ID: uuid.NewV7(), Source: "https://example.com/" + name + ".git", Commit: strings.Repeat("ab", 20), Name: name}
	}
	m := startItems("codex", item("demo"), item("sketch"))
	p.send(m)
	p.bodies(1, m.Session, protocol.Taken{Command: m.ID}, codexStarted, protocol.AgentText{Text: "echo: Hello."}, protocol.TurnEnded{})
	assert.Equal(t, codexArgs, fakeInfoOf(t, s, m.Session).Args)
	assert.NoDirExists(t, s.extensionsPath("sessions", m.Session.String()))
	assert.Equal(t, 1, logs.count("[WARN]"), "warnings in the log")
	assert.Equal(t, 1, logs.count("[WARN] session "+m.Session.String()+": codex skips the 2 skills and plugins of its place: demo, sketch"))
}
