package core

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// layout is two workspaces, each with two projects: p[i][j] is project j of
// workspace w[i].
type layout struct {
	w [2]uuid.UUID
	p [2][2]uuid.UUID
}

// newLayout makes the workspaces and the projects of a layout through client c.
func newLayout(t *testing.T, c *peer) layout {
	t.Helper()
	var l layout
	for i := range l.w {
		l.w[i] = uuid.NewV7()
		require.Equal(t, "done", show(c.do(protocol.AddWorkspace{ID: l.w[i], Name: "w"})), "workspace %d", i)
		for j := range l.p[i] {
			l.p[i][j] = uuid.NewV7()
			require.Equal(t, "done", show(c.do(protocol.AddProject{ID: l.p[i][j], Workspace: l.w[i], Name: "p"})),
				"project %d.%d", i, j)
		}
	}
	return l
}

func TestWorkspaceCommands(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	l := newLayout(t, c)
	expect := func(m protocol.Message, want string) {
		t.Helper()
		require.Equal(t, want, show(c.do(m)), "%#v", m)
	}

	w := uuid.NewV7()
	add := protocol.AddWorkspace{ID: w, Name: "  Work  "}
	expect(add, "done")
	expect(add, "alreadyDone")
	expect(protocol.AddWorkspace{ID: uuid.NewV7(), Name: "   "}, "refused: the name is empty")
	expect(protocol.AddWorkspace{ID: uuid.NewV7(), Name: strings.Repeat("я", 100)}, "done")
	expect(protocol.AddWorkspace{ID: uuid.NewV7(), Name: strings.Repeat("я", 101)},
		"refused: the name is longer than 100 characters")

	expect(protocol.AddProject{ID: uuid.NewV7(), Workspace: uuid.NewV7(), Name: "p"},
		"refused: the workspace does not exist")
	expect(protocol.AddProject{ID: uuid.NewV7(), Workspace: l.w[0], Name: "   "}, "refused: the name is empty")
	expect(protocol.AddProject{ID: uuid.NewV7(), Workspace: l.w[0], Name: strings.Repeat("я", 101)},
		"refused: the name is longer than 100 characters")
	proj := protocol.AddProject{ID: uuid.NewV7(), Workspace: l.w[0], Name: "p"}
	expect(proj, "done")
	expect(proj, "alreadyDone")
	// A main agent has the id of its place, so one id makes one place.
	expect(protocol.AddProject{ID: w, Workspace: l.w[0], Name: "x"}, "refused: the id is in use")
	expect(protocol.AddWorkspace{ID: proj.ID, Name: "x"}, "refused: the id is in use")

	gh := builtIn.list[0].ID
	g := uuid.NewV7()
	grant := protocol.AddGrant{ID: g, Workspace: &l.w[0], Connector: gh, Resource: "Magos-AI"}
	expect(grant, "done")
	expect(grant, "alreadyDone")
	const already = "refused: the workspace or the project has a grant of this resource already"
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Connector: gh, Resource: "magos-ai"}, already)
	expect(protocol.AddGrant{ID: uuid.NewV7(), Project: &l.p[0][0], Connector: gh, Resource: "magos-ai"}, "done")
	expect(protocol.AddGrant{ID: uuid.NewV7(), Project: &l.p[0][0], Connector: gh, Resource: " Magos-AI "}, already)
	for _, r := range []string{strings.Repeat("a", 199) + "/" + strings.Repeat("b", 200), "Octocat_Acme/tools",
		"group/sub/proj", "Kit"} {
		expect(protocol.AddGrant{ID: uuid.NewV7(), Project: &l.p[0][1], Connector: gh, Resource: r}, "done")
	}

	one := "refused: a grant names one workspace or one project"
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Project: &l.p[0][0], Connector: gh, Resource: "a"}, one)
	expect(protocol.AddGrant{ID: uuid.NewV7(), Connector: gh, Resource: "a"}, one)
	unknown := uuid.NewV7()
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &unknown, Connector: gh, Resource: "a"},
		"refused: the workspace does not exist")
	expect(protocol.AddGrant{ID: uuid.NewV7(), Project: &unknown, Connector: gh, Resource: "a"},
		"refused: the project does not exist")
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Connector: "no-such", Resource: "a"},
		"refused: the core does not know the connector")
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Connector: gh, Resource: "a",
		Hint: strings.Repeat("я", 1001)}, "refused: the hint is longer than 1000 characters")
	for r, why := range map[string]string{
		"":                       "it is empty",
		"magos-ai/":              "a part is empty",
		"magos-ai/..":            "a part is . or ..",
		"magos ai":               "it holds a \\, a space or a character that does not print",
		strings.Repeat("a", 401): "it is longer than 400 characters",
	} {
		expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Connector: gh, Resource: r},
			"refused: the resource is not a path: "+why)
	}

	expect(protocol.RemoveGrant{ID: uuid.NewV7(), Grant: g}, "done")
	expect(protocol.RemoveGrant{ID: uuid.NewV7(), Grant: g}, "alreadyDone")
	expect(protocol.RemoveGrant{ID: uuid.NewV7(), Grant: uuid.NewV7()}, "refused: the grant does not exist")
	expect(grant, "alreadyDone")
	g2 := uuid.NewV7()
	expect(protocol.AddGrant{ID: g2, Workspace: &l.w[0], Connector: gh, Resource: "MAGOS-AI", Hint: "  h  "}, "done")
	change := protocol.ChangeGrant{ID: uuid.NewV7(), Grant: g2, Hint: "  the company  "}
	expect(change, "done")
	// A resend after a restart finds the hint changed.
	expect(change, "alreadyDone")
	expect(protocol.ChangeGrant{ID: uuid.NewV7(), Grant: g2, Hint: "the company"}, "alreadyDone")
	expect(protocol.ChangeGrant{ID: uuid.NewV7(), Grant: g, Hint: "x"}, "refused: the grant is removed")
	expect(protocol.ChangeGrant{ID: uuid.NewV7(), Grant: uuid.NewV7(), Hint: "x"},
		"refused: the grant does not exist")
	expect(protocol.ChangeGrant{ID: uuid.NewV7(), Grant: g2, Hint: strings.Repeat("я", 1001)},
		"refused: the hint is longer than 1000 characters")

	stop()
	st, err := openStore(dir)
	require.NoError(t, err)
	list, err := st.workspaces()
	st.Close()
	require.NoError(t, err)
	named := 0
	for _, x := range list {
		if x.ID == w {
			named++
			require.Equal(t, "Work", x.Name, "the name")
			same(t, x.Agent, mainAgent(w, "Work"))
		}
		if x.ID == l.w[0] {
			last := x.Projects[len(x.Projects)-1]
			require.Equal(t, proj.ID, last.ID, "the project of proj")
			same(t, last.Agents, &[]protocol.Agent{*mainAgent(proj.ID, "p")})
			require.Len(t, x.Grants, 1, "grants of the first workspace")
			require.Equal(t, g2, x.Grants[0].ID, "grant of the first workspace")
			require.Equal(t, "magos-ai", x.Grants[0].Resource, "grant of the first workspace")
			require.Equal(t, "the company", x.Grants[0].Hint, "grant of the first workspace")
		}
	}
	require.Equal(t, 1, named, "times the workspace is listed")

	sock, _ = runCore(t, Config{Dir: dir})
	c, _ = client(t, sock, nil)
	expect(add, "alreadyDone")
	expect(proj, "alreadyDone")
	expect(grant, "alreadyDone")
}

func TestStoreErrorClosesTheConnection(t *testing.T) {
	dir := shortDir(t)
	st, err := openStore(dir)
	require.NoError(t, err)
	_, err = st.db.Exec(`CREATE TRIGGER fail BEFORE INSERT ON workspaces BEGIN SELECT RAISE(ABORT, 'x'); END`)
	st.Close()
	require.NoError(t, err)
	c, _ := client(t, startCore(t, Config{Dir: dir}), nil)
	c.send(protocol.AddWorkspace{ID: uuid.NewV7(), Name: "Work"})
	require.NoError(t, c.conn.SetReadDeadline(time.Now().Add(waitLimit)))
	for {
		m, err := c.r.Read()
		if errors.Is(err, os.ErrDeadlineExceeded) {
			require.Fail(t, "the connection stays open")
		}
		if err != nil {
			return
		}
		if r, ok := m.(protocol.CommandResult); ok {
			require.Fail(t, fmt.Sprintf("the add got the result %s, want none", show(r)))
		}
	}
}

// ref gives the workspace or the project that a name of a layout stands for:
// "W0" is l.w[0], and "P01" is l.p[0][1].
func (l layout) ref(name string) *uuid.UUID {
	i := int(name[1] - '0')
	if name[0] == 'W' {
		return &l.w[i]
	}
	return &l.p[i][int(name[2]-'0')]
}

// placeGrant is a grant that a row of TestDispatchScope adds to name, and
// removes again when removed is true.
type placeGrant struct {
	name, resource string
	removed        bool
}

func (g placeGrant) add(l layout, id uuid.UUID) protocol.AddGrant {
	a := protocol.AddGrant{ID: id, Connector: builtIn.list[0].ID, Resource: g.resource}
	if g.name[0] == 'W' {
		a.Workspace = l.ref(g.name)
	} else {
		a.Project = l.ref(g.name)
	}
	return a
}

func TestDispatchScope(t *testing.T) {
	const (
		repo    = "magos-ai/magos"
		noGrant = "refused: no grant of the project or of its workspace covers "
		notPath = "refused: the repository is not a path: "
	)
	gh := builtIn.list[0].ID
	// of gives the connector of a dispatch of the repository r.
	of := func(r *string) *string {
		if r == nil {
			return nil
		}
		return &gh
	}
	p00 := func(r *string) func(layout) protocol.Dispatch {
		return func(l layout) protocol.Dispatch {
			return protocol.Dispatch{Project: l.ref("P00"), Repository: r, Connector: of(r)}
		}
	}
	w0 := func(r *string) func(layout) protocol.Dispatch {
		return func(l layout) protocol.Dispatch {
			return protocol.Dispatch{Workspace: l.ref("W0"), Repository: r, Connector: of(r)}
		}
	}
	for _, row := range []struct {
		name     string
		grants   []placeGrant
		dispatch func(layout) protocol.Dispatch
		wantW    string // the workspace in Dispatched, for a done row
		refused  string // the result of a refused row
	}{
		{"repository on the workspace", []placeGrant{{"W0", repo, false}}, p00(new(repo)), "W0", ""},
		{"owner on the workspace", []placeGrant{{"W0", "magos-ai", false}}, p00(new(repo)), "W0", ""},
		{"repository on the project", []placeGrant{{"P00", repo, false}}, p00(new(repo)), "W0", ""},
		{"owner on the project", []placeGrant{{"P00", "magos-ai", false}}, p00(new(repo)), "W0", ""},
		{"other case", []placeGrant{{"W0", "magos-ai", false}}, p00(new("Magos-AI/Magos")), "W0", ""},
		{"workspace only", []placeGrant{{"W0", "magos-ai", false}}, w0(new(repo)), "W0", ""},
		{"workspace and project", []placeGrant{{"W0", "magos-ai", false}}, func(l layout) protocol.Dispatch {
			return protocol.Dispatch{Workspace: l.ref("W0"), Project: l.ref("P00"), Repository: new(repo), Connector: &gh}
		}, "W0", ""},
		{"deep path", []placeGrant{{"W0", "acme", false}}, p00(new("acme/group/proj")), "W0", ""},
		{"workspace, no repository", nil, w0(nil), "W0", ""},
		{"no repository", nil, p00(nil), "W0", ""},
		{"nothing", nil, func(layout) protocol.Dispatch { return protocol.Dispatch{} }, "", ""},
		{"sibling project", []placeGrant{{"P01", "magos-ai", false}}, p00(new(repo)), "", noGrant + repo},
		{"project grant, workspace dispatch", []placeGrant{{"P00", "magos-ai", false}}, w0(new(repo)), "", noGrant + repo},
		{"other workspace", []placeGrant{{"W1", "magos-ai", false}}, p00(new(repo)), "", noGrant + repo},
		{"removed grant", []placeGrant{{"W0", "magos-ai", true}}, p00(new(repo)), "", noGrant + repo},
		{"no grant", nil, p00(new(repo)), "", noGrant + repo},
		{"other owner", []placeGrant{{"W0", "magos-ai", false}}, p00(new("other/magos")), "", noGrant + "other/magos"},
		{"sibling name", []placeGrant{{"W0", "acme/b", false}}, p00(new("acme/bc")), "", noGrant + "acme/bc"},
		{"no workspace", []placeGrant{{"W0", "magos-ai", false}}, func(layout) protocol.Dispatch {
			return protocol.Dispatch{Repository: new(repo), Connector: &gh}
		}, "", noGrant + repo},
		{"empty repository", []placeGrant{{"W0", "magos-ai", false}}, p00(new("")), "", notPath + "it is empty"},
		{"dot name", []placeGrant{{"W0", "magos-ai", false}}, p00(new("magos-ai/..")), "", notPath + "a part is . or .."},
		{"no connector", []placeGrant{{"W0", "magos-ai", false}}, func(l layout) protocol.Dispatch {
			return protocol.Dispatch{Project: l.ref("P00"), Repository: new(repo)}
		}, "", "refused: a repository needs its connector"},
		{"unknown connector", []placeGrant{{"W0", "magos-ai", false}}, func(l layout) protocol.Dispatch {
			return protocol.Dispatch{Project: l.ref("P00"), Repository: new(repo), Connector: new("no-such")}
		}, "", "refused: the core does not know the connector"},
		{"project of the other workspace", nil, func(l layout) protocol.Dispatch {
			return protocol.Dispatch{Workspace: l.ref("W0"), Project: &l.p[1][0]}
		}, "", "refused: the project is in another workspace"},
		{"unknown project", nil, func(layout) protocol.Dispatch {
			u := uuid.NewV7()
			return protocol.Dispatch{Project: &u}
		}, "", "refused: the project does not exist"},
		{"unknown workspace", nil, func(layout) protocol.Dispatch {
			u := uuid.NewV7()
			return protocol.Dispatch{Workspace: &u}
		}, "", "refused: the workspace does not exist"},
	} {
		t.Run(row.name, func(t *testing.T) {
			dir := shortDir(t)
			sock, stop := runCore(t, Config{Dir: dir})
			c, _ := client(t, sock, nil)
			l := newLayout(t, c)
			v := uuid.NewV7()
			sv, _ := servo(t, sock, v, resume{})
			for _, g := range row.grants {
				a := g.add(l, uuid.NewV7())
				require.Equal(t, "done", show(c.do(a)), "grant %+v", g)
				if g.removed {
					require.Equal(t, "done", show(c.do(protocol.RemoveGrant{ID: uuid.NewV7(), Grant: a.ID})), "remove")
					require.Equal(t, "alreadyDone", show(c.do(a)), "add again")
				}
			}

			d := row.dispatch(l)
			d.ID, d.Harness, d.Prompt = uuid.NewV7(), "script", "[]"
			r := c.do(d)
			if row.refused != "" {
				require.Equal(t, row.refused, show(r))
				// The probe starts next, so the refused dispatch started nothing.
				d = protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]"}
				r = c.do(d)
			}
			require.Equal(t, protocol.OutcomeDone, r.Outcome, "the outcome of the result")
			require.NotNil(t, r.Session, "the session of the result")
			// The core keeps the name of a repository in lower case, and sends
			// the Servo its clone address.
			var wantRepo, clone *string
			if d.Repository != nil {
				wantRepo = new(strings.ToLower(*d.Repository))
				address, _ := builtIn.cloneAddress(gh, *wantRepo)
				clone = &address
			}
			same(t, sv.next(), protocol.Start{ID: d.ID, Session: *r.Session, Harness: "script", Prompt: "[]",
				Repository: wantRepo, Connector: d.Connector, Clone: clone, Task: r.Session})

			es := finalLog(t, dir, stop)
			require.Equal(t, "ServoConnected Dispatched", kinds(es), "log, want one dispatched")
			want := protocol.Dispatched{Command: d.ID, Servo: v, Harness: "script", Prompt: "[]",
				Project: d.Project, Workspace: d.Workspace, Repository: wantRepo, Connector: d.Connector, Task: r.Session}
			if row.wantW != "" {
				want.Workspace = l.ref(row.wantW)
			}
			// The core records the main agent of the project, or of the
			// workspace when the dispatch has no project.
			want.Agent = d.Project
			if want.Agent == nil {
				want.Agent = want.Workspace
			}
			same(t, es[1].Body, want)
		})
	}
}

func TestDispatchAfterTheGrant(t *testing.T) {
	dir := shortDir(t)
	sock, stop := runCore(t, Config{Dir: dir})
	c, _ := client(t, sock, nil)
	l := newLayout(t, c)
	v := uuid.NewV7()
	sv, _ := servo(t, sock, v, resume{})

	repo := "magos-ai/magos"
	gh := builtIn.list[0].ID
	d := protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]", Project: &l.p[0][0], Repository: &repo,
		Connector: &gh}
	require.Equal(t, "refused: no grant of the project or of its workspace covers "+repo, show(c.do(d)), "with no grant")
	grant := protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Connector: gh, Resource: "magos-ai"}
	require.Equal(t, "done", show(c.do(grant)), "grant")
	r := c.do(d)
	require.Equal(t, protocol.OutcomeDone, r.Outcome, "the outcome after the grant")
	require.NotNil(t, r.Session, "the session after the grant")
	clone, _ := builtIn.cloneAddress(gh, repo)
	same(t, sv.next(), protocol.Start{ID: d.ID, Session: *r.Session, Harness: "script", Prompt: "[]", Repository: &repo,
		Connector: &gh, Clone: &clone, Task: r.Session})
	require.Equal(t, "ServoConnected Dispatched", kinds(finalLog(t, dir, stop)), "log, want one dispatched")
}

func TestDispatchOfAConnector(t *testing.T) {
	withConnectors(t, `[{"id":"plain","title":"Plain"},{"id":"git","title":"Git","clone":"https://example.com/{path}.git"}]`)
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	l := newLayout(t, c)
	servo(t, sock, uuid.NewV7(), resume{})
	grant := protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Connector: "plain", Resource: "acme"}
	require.Equal(t, "done", show(c.do(grant)), "grant")
	for _, row := range []struct {
		name, connector string
		repository      *string
		want            string
	}{
		{"no clone address", "plain", new("acme/shop"), "refused: the connector has no clone address"},
		{"other connector", "git", new("acme/shop"), "refused: no grant of the project or of its workspace covers acme/shop"},
		{"an unknown connector with no repository", "no-such", nil, "refused: the core does not know the connector"},
	} {
		t.Run(row.name, func(t *testing.T) {
			d := protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]", Workspace: &l.w[0],
				Repository: row.repository, Connector: &row.connector}
			require.Equal(t, row.want, show(c.do(d)))
		})
	}
}

func TestWorkspacesInTheWelcome(t *testing.T) {
	dir := shortDir(t)
	sock, _ := runCore(t, Config{Dir: dir})
	_, w := overviewClient(t, sock, nil)
	require.NotNil(t, w.Workspaces, "on an empty core")
	require.Empty(t, *w.Workspaces, "on an empty core")
	c, w := client(t, sock, &protocol.Cursor{Core: w.Core})
	require.Nil(t, w.Workspaces, "with a cursor")

	l := newLayout(t, c)
	gh := builtIn.list[0].ID
	g0, g1, gx := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	for _, a := range []protocol.AddGrant{
		{ID: g0, Workspace: &l.w[0], Connector: gh, Resource: "magos-ai"},
		{ID: g1, Project: &l.p[0][0], Connector: gh, Resource: "magos-ai/magos"},
		{ID: gx, Workspace: &l.w[1], Connector: gh, Resource: "magos-ai"},
	} {
		require.Equal(t, "done", show(c.do(a)), "grant")
	}
	require.Equal(t, "done", show(c.do(protocol.RemoveGrant{ID: uuid.NewV7(), Grant: gx})), "remove")

	_, w = overviewClient(t, sock, nil)
	same(t, w.Connectors, &builtIn.list)
	none := []protocol.Grant{}
	noExt := &[]protocol.Extension{}
	// Each place has the main agent that its add made.
	agents := func(p uuid.UUID) *[]protocol.Agent { return &[]protocol.Agent{*mainAgent(p, "p")} }
	same(t, w.Workspaces, &[]protocol.Workspace{
		{ID: l.w[0], Name: "w",
			Grants: []protocol.Grant{{ID: g0, Connector: gh, Resource: "magos-ai"}},
			Projects: []protocol.Project{
				{ID: l.p[0][0], Name: "p", Grants: []protocol.Grant{{ID: g1, Connector: gh, Resource: "magos-ai/magos"}},
					Agents: agents(l.p[0][0]), Extensions: noExt},
				{ID: l.p[0][1], Name: "p", Grants: none, Agents: agents(l.p[0][1]), Extensions: noExt},
			},
			Agent: mainAgent(l.w[0], "w"), Extensions: noExt},
		{ID: l.w[1], Name: "w", Grants: none, Projects: []protocol.Project{
			{ID: l.p[1][0], Name: "p", Grants: none, Agents: agents(l.p[1][0]), Extensions: noExt},
			{ID: l.p[1][1], Name: "p", Grants: none, Agents: agents(l.p[1][1]), Extensions: noExt},
		}, Agent: mainAgent(l.w[1], "w"), Extensions: noExt},
	})

	b, err := protocol.Marshal(protocol.Workspace{ID: l.w[0], Name: "a"})
	require.NoError(t, err)
	require.JSONEq(t, `{"id":"`+l.w[0].String()+`","name":"a","grants":[],"projects":[]}`, string(b))
}

func TestWorkspaceLook(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	a, b := uuid.NewV7(), uuid.NewV7()
	require.Equal(t, "done", show(c.do(protocol.AddWorkspace{ID: a, Name: "w", Color: new("  indigo "), Glyph: new("briefcase")})))
	require.Equal(t, "done", show(c.do(protocol.AddWorkspace{ID: b, Name: "w", Color: new("   ")})))
	_, w := overviewClient(t, sock, nil)
	ws := *w.Workspaces
	require.Len(t, ws, 2, "workspaces")
	require.NotNil(t, ws[0].Color)
	require.Equal(t, "indigo", *ws[0].Color)
	require.NotNil(t, ws[0].Glyph)
	require.Equal(t, "briefcase", *ws[0].Glyph)
	require.Nil(t, ws[1].Color)
	require.Nil(t, ws[1].Glyph)
	got := show(c.do(protocol.AddWorkspace{ID: uuid.NewV7(), Name: "w", Glyph: new(strings.Repeat("я", 33))}))
	require.Equal(t, "refused: the glyph is longer than 32 characters", got)
	got = show(c.do(protocol.AddWorkspace{ID: uuid.NewV7(), Name: "w", Color: new(strings.Repeat("я", 33))}))
	require.Equal(t, "refused: the color is longer than 32 characters", got)
	require.Equal(t, "done", show(c.do(protocol.AddWorkspace{ID: uuid.NewV7(), Name: "w", Glyph: new(strings.Repeat("я", 32))})))
}

func TestAgentLook(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	w := uuid.NewV7()
	require.Equal(t, "done", show(c.do(protocol.AddWorkspace{ID: w, Name: "w"})))
	a, b, d := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	require.Equal(t, "done", show(c.do(protocol.AddProject{ID: a, Workspace: w, Name: "p", Color: new("  teal "), Detail: new("curl")})))
	require.Equal(t, "done", show(c.do(protocol.AddProject{ID: b, Workspace: w, Name: "p", Color: new("   "), Detail: new("  ")})))
	require.Equal(t, "done", show(c.do(protocol.AddProject{ID: d, Workspace: w, Name: "p"})))

	_, welcome := overviewClient(t, sock, nil)
	ws := *welcome.Workspaces
	require.Len(t, ws, 1, "workspaces")
	same(t, ws[0].Agent, mainAgent(w, "w"))
	agents := map[uuid.UUID][]protocol.Agent{}
	for _, p := range ws[0].Projects {
		require.NotNil(t, p.Agents, "the agents of project %s", p.ID)
		agents[p.ID] = *p.Agents
	}
	same(t, agents[a], []protocol.Agent{{ID: a, Name: "p", Main: true, Color: new("teal"), Detail: new("curl")}})
	same(t, agents[b], []protocol.Agent{*mainAgent(b, "p")})
	same(t, agents[d], []protocol.Agent{*mainAgent(d, "p")})

	long := new(strings.Repeat("я", 33))
	got := show(c.do(protocol.AddProject{ID: uuid.NewV7(), Workspace: w, Name: "p", Color: long}))
	require.Equal(t, "refused: the color is longer than 32 characters", got)
	got = show(c.do(protocol.AddProject{ID: uuid.NewV7(), Workspace: w, Name: "p", Detail: long}))
	require.Equal(t, "refused: the detail is longer than 32 characters", got)
	require.Equal(t, "done", show(c.do(protocol.AddProject{ID: uuid.NewV7(), Workspace: w, Name: "p", Detail: new(strings.Repeat("я", 32))})))
}
