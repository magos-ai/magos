package servo

import (
	"strings"
	"testing"

	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// tag marks the head of the repository with name.
func (r *testRepo) tag(name string) {
	r.t.Helper()
	r.git("tag", name)
}

const (
	demoPlugin = `{"name":"demo","version":"1.0.0"}`
	demoSkill  = "---\nname: one\ndescription: first\n---\n"
)

// inspectOn sends m to a Servo on repo and gives its answer.
func inspectOn(t *testing.T, repo *testRepo, m protocol.Inspect) (protocol.Inspected, *servo) {
	t.Helper()
	s, _, p := connected(t, Config{Dir: t.TempDir()}, loginOn(t, "/usr/bin:/bin"), repo.allowFile)
	m.ID = uuid.NewV7()
	m.Source = repo.url
	p.send(m)
	got, ok := p.next().(protocol.Inspected)
	require.True(t, ok, "want an inspected")
	require.Equal(t, m.ID, got.ID)
	return got, s
}

func TestInspectHead(t *testing.T) {
	repo := gitRepo(t)
	repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin, "skills/one/SKILL.md": demoSkill})
	head := repo.commit(map[string]string{"skills/one/SKILL.md": demoSkill + "changed\n"})
	got, s := inspectOn(t, repo, protocol.Inspect{})
	require.Nil(t, got.Error)
	assert.Equal(t, &head, got.Commit)
	assert.Equal(t, "plugin", *got.Kind)
	assert.Equal(t, "demo", *got.Name)
	require.Len(t, *got.Skills, 1)
	assert.Equal(t, "one", (*got.Skills)[0].Name)
	paths := make([]string, 0, len(*got.Files))
	for _, f := range *got.Files {
		paths = append(paths, f.Path)
	}
	assert.Contains(t, paths, ".claude-plugin/plugin.json")
	assert.NoDirExists(t, s.extensionsPath("inspect", got.ID.String()))
}

func TestInspectRefAndDiff(t *testing.T) {
	repo := gitRepo(t)
	a := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin, "skills/one/SKILL.md": demoSkill})
	repo.tag("v1")
	b := repo.commit(map[string]string{"skills/one/SKILL.md": demoSkill + "a changed line\n"})
	c := repo.commit(map[string]string{"big.txt": strings.Repeat("x", 5<<20) + "\n"})

	got, _ := inspectOn(t, repo, protocol.Inspect{Ref: new("v1")})
	require.Nil(t, got.Error)
	assert.Equal(t, a, *got.Commit)

	got, _ = inspectOn(t, repo, protocol.Inspect{Ref: new(b), From: &a})
	require.Nil(t, got.Error)
	assert.Contains(t, *got.Diff, "+a changed line")
	assert.Nil(t, got.DiffCut)

	got, _ = inspectOn(t, repo, protocol.Inspect{Ref: new(c), From: &b})
	if got.Error != nil {
		t.Fatal(*got.Error)
	}
	assert.Len(t, *got.Diff, maxDiff)
	assert.True(t, *got.DiffCut)
}

func TestInspectNotUTF8(t *testing.T) {
	repo := gitRepo(t)
	a := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin, "n.txt": "a \xff\xfe b\n"})
	repo.commit(map[string]string{"n.txt": "a \xff\xfe c\n"})
	got, _ := inspectOn(t, repo, protocol.Inspect{From: &a})
	require.Nil(t, got.Error)
	assert.Contains(t, *got.Diff, "\uFFFD")
}

func TestInspectErrors(t *testing.T) {
	repo := gitRepo(t)
	good := repo.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin})
	out := gitRepo(t)
	out.commit(map[string]string{".claude-plugin/plugin.json": demoPlugin, "out": "link:../../x"})
	for _, tc := range []struct {
		name string
		m    protocol.Inspect
		want string
	}{
		{"a ref of an option", protocol.Inspect{Ref: new("-x")}, "the ref is not a branch, a tag or a commit"},
		{"an unknown ref", protocol.Inspect{Ref: new("nope")}, "the ref is not a branch, a tag or a commit"},
		{"a from the source lacks", protocol.Inspect{From: new(strings.Repeat("a", 40))}, "the source has no commit"},
		{"a tree of neither kind", protocol.Inspect{Ref: new(good), Path: new("nothing")}, "the commit has no folder nothing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := inspectOn(t, repo, tc.m)
			require.NotNil(t, got.Error)
			assert.Contains(t, *got.Error, tc.want)
			want := protocol.Inspected{ID: got.ID, Error: got.Error}
			same(t, got, want)
		})
	}
	t.Run("a link out of the tree", func(t *testing.T) {
		got, _ := inspectOn(t, out, protocol.Inspect{})
		require.NotNil(t, got.Error)
		assert.Contains(t, *got.Error, "leaves the tree")
	})
	t.Run("neither kind", func(t *testing.T) {
		r := gitRepo(t)
		r.commit(map[string]string{"x": "y"})
		got, _ := inspectOn(t, r, protocol.Inspect{})
		require.NotNil(t, got.Error)
		assert.Contains(t, *got.Error, "neither")
	})
}

func TestHelloNamesItsHarnesses(t *testing.T) {
	f := listen(t)
	startServo(t, Config{Core: f.sock})
	_, h := f.accept()
	require.NotNil(t, h.Extensions)
	assert.Equal(t, []string{"claude"}, *h.Extensions)
}
