package core

import (
	"strings"
	"testing"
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

	one := "refused: a grant names one workspace or one project"
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Project: &l.p[0][0], Connector: "github", Resource: "a"}, one)
	expect(protocol.AddGrant{ID: uuid.NewV7(), Connector: "github", Resource: "a"}, one)
	unknown := uuid.NewV7()
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &unknown, Connector: "github", Resource: "a"},
		"refused: the workspace does not exist")
	expect(protocol.AddGrant{ID: uuid.NewV7(), Project: &unknown, Connector: "github", Resource: "a"},
		"refused: the project does not exist")
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Connector: "gitlab", Resource: "a"},
		`refused: the core does not know the connector "gitlab"`)
	expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Connector: "github", Resource: "a",
		Hint: strings.Repeat("я", 1001)}, "refused: the hint is longer than 1000 characters")
	for _, r := range []string{"", "magos-ai/", "/magos", "a/b/c", "magos ai", "magos-ai/..", strings.Repeat("a", 40)} {
		expect(protocol.AddGrant{ID: uuid.NewV7(), Workspace: &l.w[0], Connector: "github", Resource: r},
			"refused: the resource is not a GitHub owner or owner/name")
	}

	expect(protocol.RemoveGrant{ID: uuid.NewV7(), Grant: g}, "done")
	expect(protocol.RemoveGrant{ID: uuid.NewV7(), Grant: g}, "alreadyDone")
	expect(protocol.RemoveGrant{ID: uuid.NewV7(), Grant: uuid.NewV7()}, "refused: the grant does not exist")
	expect(grant, "alreadyDone")
	g2 := uuid.NewV7()
	expect(protocol.AddGrant{ID: g2, Workspace: &l.w[0], Connector: "github", Resource: "MAGOS-AI"}, "done")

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
			if len(x.Grants) != 1 || x.Grants[0].ID != g2 || x.Grants[0].Resource != "magos-ai" {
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
