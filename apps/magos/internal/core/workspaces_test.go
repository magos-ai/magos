package core

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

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
		if got := show(c.do(protocol.AddWorkspace{ID: l.w[i], Name: "w"})); got != "done" {
			t.Fatalf("workspace %d: %s", i, got)
		}
		for j := range l.p[i] {
			l.p[i][j] = uuid.NewV7()
			if got := show(c.do(protocol.AddProject{ID: l.p[i][j], Workspace: l.w[i], Name: "p"})); got != "done" {
				t.Fatalf("project %d.%d: %s", i, j, got)
			}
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
		if got := show(c.do(m)); got != want {
			t.Fatalf("%#v: got %q, want %q", m, got, want)
		}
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

	g := uuid.NewV7()
	grant := protocol.AddGrant{ID: g, Workspace: &l.w[0], Connector: "github", Resource: "Magos-AI"}
	expect(grant, "done")
	expect(grant, "alreadyDone")
	const already = "refused: the workspace or the project has a grant of this resource already"
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Connector: "github", Resource: "magos-ai"}, already)
	expect(protocol.AddGrant{ID: uuid.NewV7(), Project: &l.p[0][0], Connector: "github", Resource: "magos-ai"}, "done")
	expect(protocol.AddGrant{ID: uuid.NewV7(), Project: &l.p[0][0], Connector: "github", Resource: "Magos-AI"}, already)
	expect(protocol.AddGrant{ID: uuid.NewV7(), Project: &l.p[0][1], Connector: "github",
		Resource: strings.Repeat("a", 39) + "/" + strings.Repeat("b", 100)}, "done")
	// A managed user of GitHub Enterprise has an underscore in its name.
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[1], Connector: "github", Resource: "Octocat_Acme/tools"}, "done")

	one := "refused: a grant names one workspace or one project"
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Project: &l.p[0][0], Connector: "github", Resource: "a"}, one)
	expect(protocol.AddGrant{ID: uuid.NewV7(), Connector: "github", Resource: "a"}, one)
	unknown := uuid.NewV7()
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &unknown, Connector: "github", Resource: "a"},
		"refused: the workspace does not exist")
	expect(protocol.AddGrant{ID: uuid.NewV7(), Project: &unknown, Connector: "github", Resource: "a"},
		"refused: the project does not exist")
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Connector: "gitlab", Resource: "a"},
		"refused: the core does not know the connector")
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Connector: "github", Resource: "a",
		Hint: strings.Repeat("я", 1001)}, "refused: the hint is longer than 1000 characters")
	// "Kit" is "Kit" with the Kelvin sign, which ToLower makes the ASCII k.
	for _, r := range []string{"", "magos-ai/", "/magos", "a/b/c", "magos ai", "magos-ai/..", "a/.",
		strings.Repeat("a", 40), "a/" + strings.Repeat("b", 101), "Kit"} {
		expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Connector: "github", Resource: r},
			"refused: the resource is not a GitHub owner or owner/name")
	}

	expect(protocol.RemoveGrant{ID: uuid.NewV7(), Grant: g}, "done")
	expect(protocol.RemoveGrant{ID: uuid.NewV7(), Grant: g}, "alreadyDone")
	expect(protocol.RemoveGrant{ID: uuid.NewV7(), Grant: uuid.NewV7()}, "refused: the grant does not exist")
	expect(grant, "alreadyDone")
	g2 := uuid.NewV7()
	expect(protocol.AddGrant{ID: g2, Workspace: &l.w[0], Connector: "github", Resource: "MAGOS-AI", Hint: "  h  "}, "done")

	stop()
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	list, err := st.workspaces()
	st.close()
	if err != nil {
		t.Fatal(err)
	}
	named := 0
	for _, x := range list {
		if x.ID == w {
			named++
			if x.Name != "Work" {
				t.Fatalf("the name is %q, want Work", x.Name)
			}
		}
		if x.ID == l.w[0] {
			if len(x.Grants) != 1 || x.Grants[0].ID != g2 || x.Grants[0].Resource != "magos-ai" || x.Grants[0].Hint != "h" {
				t.Fatalf("grants of the first workspace: %+v", x.Grants)
			}
		}
	}
	if named != 1 {
		t.Fatalf("the workspace is listed %d times", named)
	}

	sock, _ = runCore(t, Config{Dir: dir})
	c, _ = client(t, sock, nil)
	expect(add, "alreadyDone")
	expect(proj, "alreadyDone")
	expect(grant, "alreadyDone")
}

func TestStoreErrorClosesTheConnection(t *testing.T) {
	dir := shortDir(t)
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.db.Exec(`CREATE TRIGGER fail BEFORE INSERT ON workspaces BEGIN SELECT RAISE(ABORT, 'x'); END`)
	st.close()
	if err != nil {
		t.Fatal(err)
	}
	c, _ := client(t, startCore(t, Config{Dir: dir}), nil)
	c.send(protocol.AddWorkspace{ID: uuid.NewV7(), Name: "Work"})
	c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		m, err := c.r.Read()
		if errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatal("the connection stays open")
		}
		if err != nil {
			return
		}
		if r, ok := m.(protocol.CommandResult); ok {
			t.Fatalf("the add got the result %s, want none", show(r))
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

// grantRow is a grant that a row of TestDispatchScope adds to name, and
// removes again when removed is true.
type grantRow struct {
	name, resource string
	removed        bool
}

func (g grantRow) add(l layout, id uuid.UUID) protocol.AddGrant {
	a := protocol.AddGrant{ID: id, Connector: "github", Resource: g.resource}
	if g.name[0] == 'W' {
		a.Workspace = l.ref(g.name)
	} else {
		a.Project = l.ref(g.name)
	}
	return a
}

func TestDispatchScope(t *testing.T) {
	const (
		repo     = "magos-ai/magos"
		noGrant  = "refused: no grant of the project or of its workspace covers "
		notOwner = "refused: the repository is not owner/name"
	)
	p00 := func(r *string) func(layout) protocol.Dispatch {
		return func(l layout) protocol.Dispatch { return protocol.Dispatch{Project: l.ref("P00"), Repository: r} }
	}
	w0 := func(r *string) func(layout) protocol.Dispatch {
		return func(l layout) protocol.Dispatch { return protocol.Dispatch{Workspace: l.ref("W0"), Repository: r} }
	}
	for _, row := range []struct {
		name     string
		grants   []grantRow
		dispatch func(layout) protocol.Dispatch
		wantW    string // the workspace in Dispatched, for a done row
		refused  string // the result of a refused row
	}{
		{"repository on the workspace", []grantRow{{"W0", repo, false}}, p00(new(repo)), "W0", ""},
		{"owner on the workspace", []grantRow{{"W0", "magos-ai", false}}, p00(new(repo)), "W0", ""},
		{"repository on the project", []grantRow{{"P00", repo, false}}, p00(new(repo)), "W0", ""},
		{"owner on the project", []grantRow{{"P00", "magos-ai", false}}, p00(new(repo)), "W0", ""},
		{"other case", []grantRow{{"W0", "magos-ai", false}}, p00(new("Magos-AI/Magos")), "W0", ""},
		{"managed user", []grantRow{{"W0", "octocat_acme", false}}, p00(new("octocat_acme/tools")), "W0", ""},
		{"workspace only", []grantRow{{"W0", "magos-ai", false}}, w0(new(repo)), "W0", ""},
		{"workspace and project", []grantRow{{"W0", "magos-ai", false}}, func(l layout) protocol.Dispatch {
			return protocol.Dispatch{Workspace: l.ref("W0"), Project: l.ref("P00"), Repository: new(repo)}
		}, "W0", ""},
		{"workspace, no repository", nil, w0(nil), "W0", ""},
		{"no repository", nil, p00(nil), "W0", ""},
		{"nothing", nil, func(layout) protocol.Dispatch { return protocol.Dispatch{} }, "", ""},
		{"sibling project", []grantRow{{"P01", "magos-ai", false}}, p00(new(repo)), "", noGrant + repo},
		{"project grant, workspace dispatch", []grantRow{{"P00", "magos-ai", false}}, w0(new(repo)), "", noGrant + repo},
		{"other workspace", []grantRow{{"W1", "magos-ai", false}}, p00(new(repo)), "", noGrant + repo},
		{"removed grant", []grantRow{{"W0", "magos-ai", true}}, p00(new(repo)), "", noGrant + repo},
		{"no grant", nil, p00(new(repo)), "", noGrant + repo},
		{"other owner", []grantRow{{"W0", "magos-ai", false}}, p00(new("other/magos")), "", noGrant + "other/magos"},
		{"no workspace", []grantRow{{"W0", "magos-ai", false}}, func(layout) protocol.Dispatch {
			return protocol.Dispatch{Repository: new(repo)}
		}, "", noGrant + repo},
		{"empty repository", []grantRow{{"W0", "magos-ai", false}}, p00(new("")), "", notOwner},
		{"owner as repository", []grantRow{{"W0", "magos-ai", false}}, p00(new("magos-ai")), "", notOwner},
		{"dot name", []grantRow{{"W0", "magos-ai", false}}, p00(new("magos-ai/..")), "", notOwner},
		{"Kelvin sign", []grantRow{{"W0", "kit", false}}, p00(new("Kit/x")), "", notOwner},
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
			sv, _ := servo(t, sock, v, nil, 0)
			for _, g := range row.grants {
				a := g.add(l, uuid.NewV7())
				if got := show(c.do(a)); got != "done" {
					t.Fatalf("grant %+v: %s", g, got)
				}
				if g.removed {
					if got := show(c.do(protocol.RemoveGrant{ID: uuid.NewV7(), Grant: a.ID})); got != "done" {
						t.Fatalf("remove: %s", got)
					}
					if got := show(c.do(a)); got != "alreadyDone" {
						t.Fatalf("add again: %s", got)
					}
				}
			}

			d := row.dispatch(l)
			d.ID, d.Harness, d.Prompt = uuid.NewV7(), "script", "[]"
			r := c.do(d)
			if row.refused != "" {
				if got := show(r); got != row.refused {
					t.Fatalf("got %q, want %q", got, row.refused)
				}
				// The probe starts next, so the refused dispatch started nothing.
				d = protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]"}
				r = c.do(d)
			}
			if r.Outcome != protocol.OutcomeDone || r.Session == nil {
				t.Fatalf("result %+v, want done with a session", r)
			}
			same(t, sv.next(), protocol.Start{ID: d.ID, Session: *r.Session, Harness: "script", Prompt: "[]"})

			es := finalLog(t, dir, stop)
			if k := kinds(es); k != "ServoConnected Dispatched" {
				t.Fatalf("log %s, want one dispatched", k)
			}
			want := protocol.Dispatched{Command: d.ID, Servo: v, Harness: "script", Prompt: "[]",
				Project: d.Project, Workspace: d.Workspace, Repository: d.Repository}
			if row.wantW != "" {
				want.Workspace = l.ref(row.wantW)
			}
			if d.Repository != nil {
				want.Repository = new(strings.ToLower(*d.Repository))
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
	sv, _ := servo(t, sock, v, nil, 0)

	repo := "magos-ai/magos"
	d := protocol.Dispatch{ID: uuid.NewV7(), Harness: "script", Prompt: "[]", Project: &l.p[0][0], Repository: &repo}
	if got := show(c.do(d)); got != "refused: no grant of the project or of its workspace covers "+repo {
		t.Fatalf("with no grant: %s", got)
	}
	grant := protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Connector: "github", Resource: "magos-ai"}
	if got := show(c.do(grant)); got != "done" {
		t.Fatalf("grant: %s", got)
	}
	r := c.do(d)
	if r.Outcome != protocol.OutcomeDone || r.Session == nil {
		t.Fatalf("after the grant: %+v, want done with a session", r)
	}
	same(t, sv.next(), protocol.Start{ID: d.ID, Session: *r.Session, Harness: "script", Prompt: "[]"})
	if k := kinds(finalLog(t, dir, stop)); k != "ServoConnected Dispatched" {
		t.Fatalf("log %s, want one dispatched", k)
	}
}

func TestWorkspacesInTheWelcome(t *testing.T) {
	dir := shortDir(t)
	sock, _ := runCore(t, Config{Dir: dir})
	_, w := overviewClient(t, sock, nil)
	if w.Workspaces == nil || len(*w.Workspaces) != 0 {
		t.Fatalf("on an empty core: %+v, want an empty list", w.Workspaces)
	}
	c, w := client(t, sock, &protocol.Cursor{Core: w.Core})
	if w.Workspaces != nil {
		t.Fatalf("with a cursor: %+v, want none", w.Workspaces)
	}

	l := newLayout(t, c)
	g0, g1, gx := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	for _, a := range []protocol.AddGrant{
		{ID: g0, Workspace: &l.w[0], Connector: "github", Resource: "magos-ai"},
		{ID: g1, Project: &l.p[0][0], Connector: "github", Resource: "magos-ai/magos"},
		{ID: gx, Workspace: &l.w[1], Connector: "github", Resource: "magos-ai"},
	} {
		if got := show(c.do(a)); got != "done" {
			t.Fatalf("grant: %s", got)
		}
	}
	if got := show(c.do(protocol.RemoveGrant{ID: uuid.NewV7(), Grant: gx})); got != "done" {
		t.Fatalf("remove: %s", got)
	}

	_, w = overviewClient(t, sock, nil)
	none := []protocol.Grant{}
	same(t, w.Workspaces, &[]protocol.Workspace{
		{ID: l.w[0], Name: "w",
			Grants: []protocol.Grant{{ID: g0, Connector: "github", Resource: "magos-ai"}},
			Projects: []protocol.Project{
				{ID: l.p[0][0], Name: "p", Grants: []protocol.Grant{{ID: g1, Connector: "github", Resource: "magos-ai/magos"}}},
				{ID: l.p[0][1], Name: "p", Grants: none},
			}},
		{ID: l.w[1], Name: "w", Grants: none, Projects: []protocol.Project{
			{ID: l.p[1][0], Name: "p", Grants: none},
			{ID: l.p[1][1], Name: "p", Grants: none},
		}},
	})

	b, err := protocol.Marshal(protocol.Workspace{ID: l.w[0], Name: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":"` + l.w[0].String() + `","name":"a","grants":[],"projects":[]}`; string(b) != want {
		t.Fatalf("got %s, want %s", b, want)
	}
	b, err = protocol.Marshal(protocol.Workspace{ID: l.w[0], Name: "a", Color: ptr("indigo"), Glyph: ptr("briefcase")})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":"` + l.w[0].String() + `","name":"a","color":"indigo","glyph":"briefcase","grants":[],"projects":[]}`; string(b) != want {
		t.Fatalf("got %s, want %s", b, want)
	}
}

func ptr[T any](v T) *T { return &v }

func TestWorkspaceLook(t *testing.T) {
	sock := startCore(t, Config{Dir: shortDir(t)})
	c, _ := client(t, sock, nil)
	a, b := uuid.NewV7(), uuid.NewV7()
	if got := show(c.do(protocol.AddWorkspace{ID: a, Name: "w", Color: ptr("  indigo "), Glyph: ptr("briefcase")})); got != "done" {
		t.Fatal(got)
	}
	if got := show(c.do(protocol.AddWorkspace{ID: b, Name: "w", Color: ptr("   ")})); got != "done" {
		t.Fatal(got)
	}
	_, w := overviewClient(t, sock, nil)
	ws := *w.Workspaces
	if len(ws) != 2 || ws[0].Color == nil || *ws[0].Color != "indigo" || ws[0].Glyph == nil || *ws[0].Glyph != "briefcase" || ws[1].Color != nil || ws[1].Glyph != nil {
		t.Fatalf("workspaces %+v", ws)
	}
	if got := show(c.do(protocol.AddWorkspace{ID: uuid.NewV7(), Name: "w", Glyph: ptr(strings.Repeat("я", 33))})); got != "refused: the glyph is longer than 32 characters" {
		t.Fatal(got)
	}
	if got := show(c.do(protocol.AddWorkspace{ID: uuid.NewV7(), Name: "w", Glyph: ptr(strings.Repeat("я", 32))})); got != "done" {
		t.Fatal(got)
	}
}
