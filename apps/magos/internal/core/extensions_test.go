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
		"-oProxyCommand=x", "https://example.com/a b", "https://", "ssh://",
		"ssh://-oProxyCommand=x/a", "a@-oProxy:x"} {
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
	for _, p := range []string{"../x", "/x", "x/", "x//y", ".", "a\x00b", ".git", "a/.GIT/b", ".Git", "a/.g\u200cit"} {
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

func TestExtensionRefAndKind(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	l := newLayout(t, c)
	a := protocol.AddExtension{ID: uuid.NewV7(), Workspace: &l.w[0], Source: "https://example.com/a.git",
		Commit: strings.Repeat("a", 40), Name: "a", Ref: new("refs/tags/v2.14.0"), Kind: new("plugin")}
	b := a
	b.ID, b.Commit, b.Ref = uuid.NewV7(), strings.Repeat("b", 40), new("refs/tags/v2.15.0")
	plain := protocol.AddExtension{ID: uuid.NewV7(), Workspace: &l.w[1], Source: "https://example.com/c.git",
		Commit: strings.Repeat("c", 40), Name: "c", Kind: new("")}
	for _, m := range []protocol.AddExtension{a, b, plain} {
		require.Equal(t, "done", show(c.do(m)))
	}
	_, w := overviewClient(t, sock, nil)
	same(t, (*w.Workspaces)[0].Extensions, &[]protocol.Extension{
		{ID: b.ID, Source: b.Source, Commit: b.Commit, Name: "a", Ref: b.Ref, Kind: b.Kind},
	})
	same(t, (*w.Workspaces)[1].Extensions, &[]protocol.Extension{
		{ID: plain.ID, Source: plain.Source, Commit: plain.Commit, Name: "c"},
	})
}

func TestExtensionRefAndKindChecks(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	l := newLayout(t, c)
	sha := strings.Repeat("a", 40)
	try := func(ref, kind *string) string {
		return show(c.do(protocol.AddExtension{ID: uuid.NewV7(), Workspace: &l.w[0], Source: "https://example.com/a.git",
			Commit: sha, Name: "x", Ref: ref, Kind: kind}))
	}
	for _, r := range []string{"main", "v1.0.0", "refs/pull/1/head", sha} {
		require.Equal(t, "refused: the ref is not the full name of a branch or a tag", try(&r, nil), r)
	}
	require.Equal(t, "refused: the ref is not a branch, a tag or a commit", try(new("-x"), nil))
	for _, k := range []string{"Plugin", "plugins", strings.Repeat("k", 33)} {
		require.Equal(t, "refused: the kind is not plugin or skill", try(nil, &k), k)
	}
	for _, r := range []string{"refs/heads/main", "refs/tags/v1.0.0"} {
		require.Equal(t, "done", try(&r, new("skill")), r)
	}
}

// A place takes no two items of one kind and one name: the Servo refuses
// each session that gets them.
func TestExtensionNameClash(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	work := uuid.NewV7()
	require.Equal(t, "done", show(c.do(protocol.AddWorkspace{ID: work, Name: "Work"})))
	mk := func(source, kind string) protocol.AddExtension {
		m := protocol.AddExtension{ID: uuid.NewV7(), Workspace: &work, Source: source,
			Commit: strings.Repeat("a", 40), Name: "craft"}
		if kind != "" {
			m.Kind = &kind
		}
		return m
	}
	const first, fork = "https://h.example/a/craft.git", "git@h.example:b/craft.git"
	require.Equal(t, "done", show(c.do(mk(first, "plugin"))))
	require.Equal(t, "refused: Work has a plugin named craft from h.example/a/craft: remove it first.",
		show(c.do(mk(fork, "plugin"))))
	require.Equal(t, "done", show(c.do(mk(fork, "skill"))))
	require.Equal(t, "refused: Work has a skill named craft from h.example:b/craft: remove it first.",
		show(c.do(mk("ssh://git@h.example:2222/c/craft.git", "skill"))))
	update := mk(first, "plugin")
	require.Equal(t, "done", show(c.do(update)), "an update of the same source and folder")
	require.Equal(t, "done", show(c.do(mk("https://h.example/d/craft.git", ""))), "an item of no kind")
	other := mk(first, "plugin")
	other.Path = new("plugins/craft")
	require.Equal(t, "refused: Work has a plugin named craft from h.example/a/craft: remove it first.",
		show(c.do(other)), "another folder of the same source")
	home := uuid.NewV7()
	require.Equal(t, "done", show(c.do(protocol.AddWorkspace{ID: home, Name: "Home"})))
	elsewhere := mk(fork, "plugin")
	elsewhere.Workspace = &home
	require.Equal(t, "done", show(c.do(elsewhere)), "another place")
	require.Equal(t, "done", show(c.do(protocol.RemoveExtension{ID: uuid.NewV7(), Extension: update.ID})))
	require.Equal(t, "done", show(c.do(mk(fork, "plugin"))), "a removed item")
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

// The project's own item wins over one of its workspace of the same kind
// and name; an item of no kind takes no part in the rule.
func TestPlaceExtensionsByKindAndName(t *testing.T) {
	st, err := openStore(shortDir(t))
	require.NoError(t, err)
	defer st.Close()
	w, p := uuid.NewV7(), uuid.NewV7()
	require.NoError(t, st.insertWorkspace(protocol.AddWorkspace{ID: w, Name: "w"}))
	require.NoError(t, st.insertProject(protocol.AddProject{ID: p, Workspace: w, Name: "p"}))
	at := func(source string, kind *string) protocol.Extension {
		return protocol.Extension{ID: uuid.NewV7(), Source: source, Commit: strings.Repeat("a", 40), Name: "craft", Kind: kind}
	}
	wide := at("https://example.com/craft.git", new("plugin"))
	noKind := at("https://example.com/other.git", nil)
	own := at("https://example.com/fork.git", new("plugin"))
	require.NoError(t, st.putExtension(wide, &w, nil))
	require.NoError(t, st.putExtension(noKind, &w, nil))
	require.NoError(t, st.putExtension(own, nil, &p))
	got, err := st.placeExtensions(w, &p)
	require.NoError(t, err)
	require.Equal(t, []protocol.Extension{own, noKind}, got)
}

// placeItems adds P to project l.p[0][0], and W1, its twin, and W2 to its
// workspace l.w[0]. It gives the items that a dispatch in the project takes.
func placeItems(t *testing.T, c *peer, l layout) []protocol.Extension {
	t.Helper()
	sha := strings.Repeat("a", 40)
	const s1, s2 = "https://example.com/a.git", "https://example.com/b.git"
	p := protocol.AddExtension{ID: uuid.NewV7(), Project: &l.p[0][0], Source: s1, Commit: sha, Name: "p"}
	w1 := protocol.AddExtension{ID: uuid.NewV7(), Workspace: &l.w[0], Source: s1, Commit: sha, Name: "w1"}
	w2 := protocol.AddExtension{ID: uuid.NewV7(), Workspace: &l.w[0], Source: s2, Commit: sha, Name: "w2"}
	for _, m := range []protocol.AddExtension{p, w1, w2} {
		require.Equal(t, "done", show(c.do(m)))
	}
	return []protocol.Extension{
		{ID: p.ID, Source: s1, Commit: sha, Name: "p"},
		{ID: w2.ID, Source: s2, Commit: sha, Name: "w2"},
	}
}

func TestDispatchTakesTheItemsOfItsPlace(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	l := newLayout(t, c)
	want := placeItems(t, c, l)
	sv, _ := servo(t, sock, uuid.NewV7(), resume{harnesses: &[]string{"claude"}})

	try := func(harness string, project, workspace *uuid.UUID) protocol.Start {
		t.Helper()
		d := protocol.Dispatch{ID: uuid.NewV7(), Harness: harness, Prompt: "[]", Project: project, Workspace: workspace}
		require.Equal(t, protocol.OutcomeDone, c.do(d).Outcome, harness)
		st, ok := sv.next().(protocol.Start)
		require.True(t, ok, "want a start")
		return st
	}
	same(t, try("claude", &l.p[0][0], nil).Extensions, &want)
	require.Nil(t, try("claude", nil, &l.w[1]).Extensions)
	require.Nil(t, try("codex", &l.p[0][0], nil).Extensions)

	var got []*[]protocol.Extension
	for _, e := range finalLog(t, dir, stop) {
		if d, ok := e.Body.(protocol.Dispatched); ok {
			got = append(got, d.Extensions)
		}
	}
	require.Len(t, got, 3)
	same(t, got[0], &want)
	require.Nil(t, got[1])
	require.Nil(t, got[2])
}

func TestDispatchWithItemsToAnOlderServo(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	l := newLayout(t, c)
	placeItems(t, c, l)
	servo(t, sock, uuid.NewV7(), resume{})
	d := protocol.Dispatch{ID: uuid.NewV7(), Harness: "claude", Prompt: "[]", Project: &l.p[0][0]}
	require.Equal(t, "refused: the Servo cannot give the skills and plugins of this place: update it", show(c.do(d)))
	d = protocol.Dispatch{ID: uuid.NewV7(), Harness: "claude", Prompt: "[]", Workspace: &l.w[1]}
	require.Equal(t, protocol.OutcomeDone, c.do(d).Outcome)
}

func TestForwardOfCarriesExtensions(t *testing.T) {
	dir := shortDir(t)
	v, s := uuid.NewV7(), uuid.NewV7()
	e := dispatched(v, s)
	b := e.Body.(protocol.Dispatched)
	b.Extensions = &[]protocol.Extension{
		{ID: uuid.NewV7(), Source: "https://example.com/a.git", Commit: strings.Repeat("a", 40), Name: "a"},
		{ID: uuid.NewV7(), Source: "https://example.com/b.git", Path: new("p"), Commit: strings.Repeat("b", 40), Name: "b",
			Ref: new("refs/tags/v1.0.0"), Kind: new("plugin")},
	}
	e.Body = b
	seed(t, dir, e)
	st, err := openStore(dir)
	require.NoError(t, err)
	defer st.Close()
	es, err := st.after(0, pageSize)
	require.NoError(t, err)
	require.Len(t, es, 1)
	start, ok := forwardOf(es[0]).(protocol.Start)
	require.True(t, ok)
	same(t, start.Extensions, b.Extensions)
}
