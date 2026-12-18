package core

import (
	"strings"
	"testing"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

func TestExtensionCommands(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	l := newLayout(t, c)
	expect := func(m protocol.Message, want string) {
		t.Helper()
		require.Equal(t, want, show(c.do(m)), "%#v", m)
	}
	sha := strings.Repeat("a", 40)
	add := protocol.AddExtension{ID: uuid.NewV7(), Workspace: &l.w[0], Source: "https://example.com/a.git",
		Path: new("skills/x"), Commit: sha, Name: "x"}
	expect(add, "done")
	expect(add, "alreadyDone")
	expect(protocol.RemoveExtension{ID: uuid.NewV7(), Extension: add.ID}, "done")
	expect(protocol.RemoveExtension{ID: uuid.NewV7(), Extension: add.ID}, "alreadyDone")
	expect(protocol.RemoveExtension{ID: uuid.NewV7(), Extension: uuid.NewV7()}, "refused: the extension does not exist")
	expect(add, "alreadyDone")

	one := "refused: an extension names one workspace or one project"
	both := add
	both.ID, both.Project = uuid.NewV7(), &l.p[0][0]
	expect(both, one)
	neither := add
	neither.ID, neither.Workspace = uuid.NewV7(), nil
	expect(neither, one)
	unknown := uuid.NewV7()
	missing := add
	missing.ID, missing.Workspace = uuid.NewV7(), &unknown
	expect(missing, "refused: the workspace does not exist")
	missing.Workspace, missing.Project = nil, &unknown
	expect(missing, "refused: the project does not exist")
	empty := add
	empty.ID, empty.Name = uuid.NewV7(), "  "
	expect(empty, "refused: the name is empty")
}

func TestExtensionSourceChecks(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	l := newLayout(t, c)
	sha := strings.Repeat("a", 40)
	try := func(source string, path *string, commit string) string {
		return show(c.do(protocol.AddExtension{ID: uuid.NewV7(), Workspace: &l.w[0], Source: source,
			Path: path, Commit: commit, Name: "x"}))
	}
	const good = "https://example.com/a.git"
	notGit := "refused: the source is not a git URL of https or ssh, or user@host:path"
	for _, s := range []string{"http://example.com/a.git", "file:///tmp/a", "/tmp/a", "ext::sh -c x",
		"-oProxyCommand=x", "https://example.com/a b", "https://", "ssh://"} {
		require.Equal(t, notGit, try(s, nil, sha), s)
	}
	login := "refused: the source holds a login"
	for _, s := range []string{"https://user:token@example.com/a.git", "https://token@example.com/a.git",
		"ssh://u:p@example.com/a.git"} {
		require.Equal(t, login, try(s, nil, sha), s)
	}
	require.Equal(t, "refused: the source is longer than 2048 characters",
		try("https://example.com/"+strings.Repeat("a", 2029), nil, sha))
	for _, s := range []string{good, "ssh://git@example.com/a.git", "git@example.com:o/a.git"} {
		require.Equal(t, "done", try(s, nil, sha), s)
	}

	badPath := "refused: the path is not a folder inside the repository"
	for _, p := range []string{"../x", "/x", "x/", "x//y", ".", "a\x00b"} {
		require.Equal(t, badPath, try(good+"/p", &p, sha), p)
	}
	badCommit := "refused: the commit is not a full commit id"
	for _, k := range []string{"abc", strings.Repeat("A", 40), strings.Repeat("a", 41)} {
		require.Equal(t, badCommit, try(good+"/c", nil, k), k)
	}
	require.Equal(t, "done", try(good+"/c", nil, strings.Repeat("a", 64)))
}

func TestExtensionUpdateTakesThePlace(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	l := newLayout(t, c)
	mk := func(w uuid.UUID, commit string) protocol.AddExtension {
		return protocol.AddExtension{ID: uuid.NewV7(), Workspace: &w, Source: "https://example.com/a.git",
			Path: new("skills/x"), Commit: strings.Repeat(commit, 40), Name: "x"}
	}
	a, b, other := mk(l.w[0], "a"), mk(l.w[0], "b"), mk(l.w[1], "a")
	for _, m := range []protocol.AddExtension{a, b, other} {
		require.Equal(t, "done", show(c.do(m)))
	}
	_, w := overviewClient(t, sock, nil)
	require.Equal(t, []protocol.Extension{{ID: b.ID, Source: b.Source, Path: b.Path, Commit: b.Commit, Name: "x"}},
		*(*w.Workspaces)[0].Extensions)
	require.Len(t, *(*w.Workspaces)[1].Extensions, 1)
	require.Equal(t, "alreadyDone", show(c.do(a)))
	_, w = overviewClient(t, sock, nil)
	require.Equal(t, b.ID, (*(*w.Workspaces)[0].Extensions)[0].ID)
}

func TestWelcomeListsExtensions(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	l := newLayout(t, c)
	sha := strings.Repeat("c", 40)
	e0 := protocol.AddExtension{ID: uuid.NewV7(), Workspace: &l.w[0], Source: "https://example.com/a.git", Commit: sha, Name: "a"}
	e1 := protocol.AddExtension{ID: uuid.NewV7(), Project: &l.p[0][0], Source: "https://example.com/b.git",
		Path: new("p/q"), Commit: sha, Name: "b"}
	e2 := protocol.AddExtension{ID: uuid.NewV7(), Workspace: &l.w[0], Source: "https://example.com/c.git", Commit: sha, Name: "c"}
	for _, m := range []protocol.AddExtension{e0, e1, e2} {
		require.Equal(t, "done", show(c.do(m)))
	}
	_, w := overviewClient(t, sock, nil)
	ws := *w.Workspaces
	for _, x := range ws {
		require.NotNil(t, x.Extensions)
		for _, p := range x.Projects {
			require.NotNil(t, p.Extensions)
		}
	}
	same(t, ws[0].Extensions, &[]protocol.Extension{
		{ID: e0.ID, Source: e0.Source, Commit: sha, Name: "a"},
		{ID: e2.ID, Source: e2.Source, Commit: sha, Name: "c"},
	})
	same(t, ws[0].Projects[0].Extensions, &[]protocol.Extension{
		{ID: e1.ID, Source: e1.Source, Path: e1.Path, Commit: sha, Name: "b"},
	})
	same(t, ws[1].Extensions, &[]protocol.Extension{})
	same(t, ws[0].Projects[1].Extensions, &[]protocol.Extension{})
}

func TestPlaceExtensions(t *testing.T) {
	dir := shortDir(t)
	st, err := openStore(dir)
	require.NoError(t, err)
	defer st.Close()
	w, p := uuid.NewV7(), uuid.NewV7()
	require.NoError(t, st.insertWorkspace(protocol.AddWorkspace{ID: w, Name: "w"}))
	require.NoError(t, st.insertProject(protocol.AddProject{ID: p, Workspace: w, Name: "p"}))
	none, err := st.placeExtensions(w, &p)
	require.NoError(t, err)
	require.Nil(t, none)
	sha := strings.Repeat("a", 40)
	at := func(source string, commit string) protocol.Extension {
		return protocol.Extension{ID: uuid.NewV7(), Source: source, Commit: commit, Name: "x"}
	}
	wide, same1 := at("https://example.com/a.git", sha), at("https://example.com/b.git", sha)
	deep := at("https://example.com/a.git", strings.Repeat("b", 40))
	require.NoError(t, st.putExtension(wide, &w, nil))
	require.NoError(t, st.putExtension(same1, &w, nil))
	require.NoError(t, st.putExtension(deep, nil, &p))
	got, err := st.placeExtensions(w, &p)
	require.NoError(t, err)
	require.Equal(t, []protocol.Extension{deep, same1}, got)
	got, err = st.placeExtensions(w, nil)
	require.NoError(t, err)
	require.Equal(t, []protocol.Extension{wide, same1}, got)
}
