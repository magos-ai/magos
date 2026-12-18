package core

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	_ "modernc.org/sqlite"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
	"github.com/magos-ai/magos/apps/magos/internal/sqlite"
)

func newStore(t *testing.T) *store {
	t.Helper()
	s, err := openStore(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { s.Close() })
	return s
}

func entry(servo *uuid.UUID, body protocol.EventBody) protocol.LogEntry {
	return protocol.LogEntry{At: 1, Servo: servo, Body: body}
}

func TestMigrationsAreNumbered(t *testing.T) {
	names, err := migrationNames()
	require.NoError(t, err)
	require.NoError(t, sqlite.CheckNumbers(names))
	err = sqlite.CheckNumbers([]string{"0001_a.sql", "0003_b.sql"})
	require.ErrorContains(t, err, "0002", "a gap must fail and name 0002")
	require.Error(t, sqlite.CheckNumbers([]string{"0001_a.sql", "0001_b.sql"}), "a copy must fail")
}

func TestNewerDatabaseStops(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "core.db"))
	require.NoError(t, err)
	_, err = db.Exec("PRAGMA user_version = 99")
	require.NoError(t, err)
	db.Close()
	_, err = openStore(dir)
	require.ErrorContains(t, err, "version 99")
}

// core.db and its -wal and -shm files are private, also when an older magos
// left them with the mode 0644: SQLite gives the -wal and -shm files the mode
// of core.db.
func TestCoreDBIsPrivate(t *testing.T) {
	dir := t.TempDir()
	files := []string{"core.db", "core.db-wal", "core.db-shm"}
	checkModes := func(when string) {
		t.Helper()
		for _, name := range files {
			st, err := os.Stat(filepath.Join(dir, name))
			require.NoError(t, err, "%s: %s", when, name)
			assert.Equal(t, os.FileMode(0o600), st.Mode().Perm(), "%s: the mode of %s", when, name)
		}
	}
	// The open store keeps its -wal and -shm files.
	a, err := openStore(dir)
	require.NoError(t, err)
	defer a.Close()
	checkModes("a new core.db")
	for _, name := range files {
		require.NoError(t, os.Chmod(filepath.Join(dir, name), 0o644))
	}
	b, err := openStore(dir)
	require.NoError(t, err)
	defer b.Close()
	checkModes("a core.db of an older magos")
}

func TestCoreIDStays(t *testing.T) {
	dir := t.TempDir()
	a, err := openStore(dir)
	require.NoError(t, err)
	id := a.coreID()
	require.NoError(t, a.Close())
	b, err := openStore(dir)
	require.NoError(t, err)
	defer b.Close()
	require.NotEqual(t, uuid.Nil(), id, "the core id is set")
	require.Equal(t, id, b.coreID(), "the core id changed")
}

func TestEventCopyIsDropped(t *testing.T) {
	s := newStore(t)
	v := uuid.NewV7()
	e := entry(&v, protocol.AgentText{Text: "a"})
	_, ok, err := s.add(e, 4)
	require.NoError(t, err)
	require.True(t, ok, "first add")
	_, ok, err = s.add(e, 4)
	require.NoError(t, err)
	require.False(t, ok, "copy must be dropped")
	got, err := s.after(0, 10)
	require.NoError(t, err)
	require.Len(t, got, 1, "entries")
}

func TestKindIsTheTagOfTheBody(t *testing.T) {
	s := newStore(t)
	v := uuid.NewV7()
	_, ok, err := s.add(entry(&v, protocol.AgentText{Text: "a"}), 0)
	require.NoError(t, err)
	require.True(t, ok, "add")
	var kind string
	require.NoError(t, s.db.QueryRow(`SELECT kind FROM log`).Scan(&kind))
	require.Equal(t, "text", kind)
}

// The kind is the value of the first member, when its name is kind. A body in
// another form is unreadable, and gives no kind.
func TestKindIsTheFirstMember(t *testing.T) {
	kind, err := kindOf([]byte(`{"kind":"text","text":"a"}`))
	require.NoError(t, err)
	require.Equal(t, "text", kind)
	for _, body := range []string{`{"text":"a","kind":"text"}`, `["kind","text"]`, `{"kind":7}`, `{}`} {
		kind, err = kindOf([]byte(body))
		assert.ErrorIs(t, err, errUnreadable, "%s: kind %q", body, kind)
	}
}

// A body of protocol.MaxBodyBytes as JSON is stored, and a body of one byte
// more gives errTooLong.
func TestLongestBodyIsStored(t *testing.T) {
	s := newStore(t)
	empty, err := protocol.Marshal(protocol.AgentText{})
	require.NoError(t, err)
	longest := protocol.AgentText{Text: strings.Repeat("a", protocol.MaxBodyBytes-len(empty))}
	b, err := protocol.Marshal(longest)
	require.NoError(t, err)
	require.Len(t, b, protocol.MaxBodyBytes, "the longest body")
	_, ok, err := s.add(entry(nil, longest), 0)
	require.NoError(t, err, "a body of MaxBodyBytes")
	require.True(t, ok, "a body of MaxBodyBytes must be stored")
	longest.Text += "a"
	_, ok, err = s.add(entry(nil, longest), 0)
	require.ErrorIs(t, err, errTooLong, "a body of one byte more")
	require.False(t, ok, "a body of one byte more")
}

func TestCoreEntriesOfOneServoDoNotCollide(t *testing.T) {
	s := newStore(t)
	v := uuid.NewV7()
	for range 2 {
		_, ok, err := s.add(entry(&v, protocol.ServoLost{}), 0)
		require.NoError(t, err)
		require.True(t, ok, "add")
	}
}

func TestAckedCountsRefused(t *testing.T) {
	s := newStore(t)
	v := uuid.NewV7()
	acked := func(servo uuid.UUID) int64 {
		t.Helper()
		n, err := s.servoAcked(servo)
		require.NoError(t, err)
		return n
	}
	require.NoError(t, s.markAcked(v, 7))
	assert.Equal(t, int64(7), acked(v), "acked")
	l, err := s.last()
	require.NoError(t, err)
	assert.Zero(t, l, "a refused event stored an entry, last")
	_, _, err = s.add(entry(&v, protocol.AgentText{Text: "a"}), 9)
	require.NoError(t, err)
	assert.Equal(t, int64(9), acked(v), "acked")
	require.NoError(t, s.markAcked(v, 8))
	assert.Equal(t, int64(9), acked(v), "acked")
	// A copy of an old event leaves acked at the highest number.
	_, ok, err := s.add(entry(&v, protocol.AgentText{Text: "a"}), 5)
	require.NoError(t, err)
	assert.True(t, ok, "event 5 is new")
	assert.Equal(t, int64(9), acked(v), "acked")
	assert.Zero(t, acked(uuid.NewV7()), "unknown servo acked")
}

func TestCommandAndAnswerAreUnique(t *testing.T) {
	s := newStore(t)
	v, c, q := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	d := protocol.Dispatched{Command: c, Servo: v, Harness: "h", Prompt: "p"}
	add := func(b protocol.EventBody) bool {
		t.Helper()
		_, ok, err := s.add(entry(nil, b), 0)
		require.NoError(t, err)
		return ok
	}
	answered := func() bool {
		t.Helper()
		a, err := s.answered(q)
		require.NoError(t, err)
		return a
	}
	require.True(t, add(d), "dispatched")
	assert.False(t, add(d), "a second dispatched with the same command must drop")
	got, ok, err := s.byCommand(c)
	require.NoError(t, err)
	require.True(t, ok, "byCommand")
	assert.Equal(t, int64(1), got.Seq, "byCommand")
	_, ok, err = s.byCommand(uuid.NewV7())
	require.NoError(t, err)
	assert.False(t, ok, "unknown command found")
	assert.False(t, answered(), "not answered yet")
	assert.True(t, add(protocol.Answered{Command: uuid.NewV7(), Question: q}), "first answered must store")
	assert.False(t, add(protocol.Answered{Command: uuid.NewV7(), Question: q}), "a second answered for a question must drop")
	assert.True(t, answered(), "answered must be true")
}

func TestAfterReadsInOrder(t *testing.T) {
	s := newStore(t)
	for i := range 1200 {
		e, ok, err := s.add(entry(nil, protocol.Sent{Command: uuid.NewV7(), Text: string(rune('a' + i%26))}), 0)
		require.NoError(t, err, "add %d", i)
		require.True(t, ok, "add %d", i)
		require.Equal(t, int64(i+1), e.Seq, "add %d", i)
	}
	l, err := s.last()
	require.NoError(t, err)
	require.Equal(t, int64(1200), l, "last")
	check := func(after int64, first, n int) {
		t.Helper()
		got, err := s.after(after, 500)
		require.NoError(t, err, "after(%d)", after)
		require.Len(t, got, n, "after(%d): entries", after)
		for i, e := range got {
			require.Equal(t, int64(first+i), e.Seq, "entry %d", i)
			b, ok := e.Body.(protocol.Sent)
			require.True(t, ok, "body of %d = %#v", e.Seq, e.Body)
			require.Equal(t, string(rune('a'+(int(e.Seq)-1)%26)), b.Text, "body of %d", e.Seq)
		}
	}
	check(0, 1, 500)
	check(1000, 1001, 200)
}

func TestVersionOneKeepsItsLog(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "core.db"))
	require.NoError(t, err)
	text, err := migrationFiles.ReadFile("migrations/0001_log.sql")
	require.NoError(t, err)
	cmd := uuid.NewV7()
	for _, q := range []string{
		string(text),
		`INSERT INTO core (id) VALUES ('` + uuid.NewV7().String() + `')`,
		`INSERT INTO log (at, kind, body) VALUES (1, 'servoLost', '{"kind":"servoLost"}')`,
		`INSERT INTO log (at, kind, body, command) VALUES (2, ` +
			`'dispatched', '{"kind":"dispatched","command":"` + cmd.String() + `","servo":"` + uuid.NewV7().String() +
			`","harness":"claude","prompt":"p"}', '` + cmd.String() + `')`,
		`PRAGMA user_version = 1`,
	} {
		_, err = db.Exec(q)
		require.NoError(t, err, q)
	}
	db.Close()

	s, err := openStore(dir)
	require.NoError(t, err)
	defer s.Close()
	names, err := migrationNames()
	require.NoError(t, err)
	var v int
	require.NoError(t, s.db.QueryRow(`PRAGMA user_version`).Scan(&v))
	require.Equal(t, len(names), v, "user_version")
	got, err := s.after(0, 10)
	require.NoError(t, err)
	require.Len(t, got, 2, "entries after 0")
	require.Equal(t, int64(1), got[0].Seq)
	require.Equal(t, int64(2), got[1].Seq)
	e, found, err := s.byCommand(cmd)
	require.NoError(t, err)
	require.True(t, found, "byCommand")
	require.Equal(t, int64(2), e.Seq, "byCommand")
	ws, err := s.workspaces()
	require.NoError(t, err)
	require.NotNil(t, ws, "workspaces are empty and non-nil")
	require.Empty(t, ws, "workspaces")
}

func TestForeignKeysHold(t *testing.T) {
	s := newStore(t)
	require.Error(t, s.insertProject(protocol.AddProject{ID: uuid.NewV7(), Workspace: uuid.NewV7(), Name: "p"}),
		"a project of a missing workspace must fail")
}

func TestWorkspacesInOrder(t *testing.T) {
	s := newStore(t)
	// The ids increase, and each kind is added out of their order, so the list
	// follows the adds and not the ids.
	w1, w2 := uuid.NewV7(), uuid.NewV7()
	p1, p2 := uuid.NewV7(), uuid.NewV7()
	g0, g1, g2, g3 := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	for _, err := range []error{
		s.insertWorkspace(protocol.AddWorkspace{ID: w2, Name: "W2"}),
		s.insertWorkspace(protocol.AddWorkspace{ID: w1, Name: "W1"}),
		s.insertProject(protocol.AddProject{ID: p2, Workspace: w1, Name: "P2"}),
		s.insertProject(protocol.AddProject{ID: p1, Workspace: w1, Name: "P1"}),
		s.insertGrant(protocol.Grant{ID: g1, Connector: "acme-git", Resource: "a/b", Hint: "h1"}, &w1, nil),
		s.insertGrant(protocol.Grant{ID: g2, Connector: "acme-git", Resource: "c", Hint: "h2"}, nil, &p2),
		s.insertGrant(protocol.Grant{ID: g3, Connector: "acme-git", Resource: "gone", Hint: "h3"}, &w1, nil),
		s.insertGrant(protocol.Grant{ID: g0, Connector: "acme-git", Resource: "e", Hint: "h0"}, &w1, nil),
		s.removeGrant(g3),
	} {
		require.NoError(t, err)
	}
	got, err := s.workspaces()
	require.NoError(t, err)
	same(t, got, []protocol.Workspace{
		{ID: w2, Name: "W2", Grants: []protocol.Grant{}, Projects: []protocol.Project{}, Agent: mainAgent(w2, "W2"),
			Extensions: &[]protocol.Extension{}},
		{ID: w1, Name: "W1",
			Grants: []protocol.Grant{
				{ID: g1, Connector: "acme-git", Resource: "a/b", Hint: "h1"},
				{ID: g0, Connector: "acme-git", Resource: "e", Hint: "h0"},
			},
			Projects: []protocol.Project{
				{ID: p2, Name: "P2", Grants: []protocol.Grant{{ID: g2, Connector: "acme-git", Resource: "c", Hint: "h2"}},
					Agents: &[]protocol.Agent{*mainAgent(p2, "P2")}, Extensions: &[]protocol.Extension{}},
				{ID: p1, Name: "P1", Grants: []protocol.Grant{}, Agents: &[]protocol.Agent{*mainAgent(p1, "P1")},
					Extensions: &[]protocol.Extension{}},
			},
			Agent: mainAgent(w1, "W1"), Extensions: &[]protocol.Extension{}},
	})
}

// mainAgent is the main agent that the add of a place makes: it has the id
// and the name of the place.
func mainAgent(id uuid.UUID, name string) *protocol.Agent {
	return &protocol.Agent{ID: id, Name: name, Main: true}
}

func TestOneMainAgent(t *testing.T) {
	s := newStore(t)
	w, p := uuid.NewV7(), uuid.NewV7()
	require.NoError(t, s.insertWorkspace(protocol.AddWorkspace{ID: w, Name: "W"}))
	require.NoError(t, s.insertProject(protocol.AddProject{ID: p, Workspace: w, Name: "P"}))
	added := func(id uuid.UUID, workspace, project any, main int) bool {
		_, err := s.db.Exec(`INSERT INTO agents (id, workspace, project, name, main) VALUES (?, ?, ?, 'a', ?)`,
			id.String(), workspace, project, main)
		return err == nil
	}
	assert.False(t, added(uuid.NewV7(), w.String(), nil, 1), "a second agent of a workspace")
	assert.False(t, added(uuid.NewV7(), nil, p.String(), 1), "a second main agent of a project")
	second := uuid.NewV7()
	require.True(t, added(second, nil, p.String(), 0), "a second agent of a project that is not main")
	assert.False(t, added(uuid.NewV7(), uuid.NewV7().String(), nil, 1), "an agent of a missing workspace")
	assert.False(t, added(uuid.NewV7(), nil, uuid.NewV7().String(), 0), "an agent of a missing project")

	ws, err := s.workspaces()
	require.NoError(t, err)
	same(t, ws[0].Projects[0].Agents, &[]protocol.Agent{*mainAgent(p, "P"), {ID: second, Name: "a"}})
}

// A place and its main agent are added together or not at all: an agent id in
// use fails the add, and leaves no place behind.
func TestAPlaceAndItsAgentAddTogether(t *testing.T) {
	s := newStore(t)
	w, p := uuid.NewV7(), uuid.NewV7()
	require.NoError(t, s.insertWorkspace(protocol.AddWorkspace{ID: w, Name: "W"}))
	require.NoError(t, s.insertProject(protocol.AddProject{ID: p, Workspace: w, Name: "P"}))
	require.Error(t, s.insertWorkspace(protocol.AddWorkspace{ID: p, Name: "X"}), "a workspace with the id of an agent")
	found, err := s.workspaceExists(p)
	require.NoError(t, err)
	assert.False(t, found, "the workspace of a failed add")
	require.Error(t, s.insertProject(protocol.AddProject{ID: w, Workspace: w, Name: "Y"}), "a project with the id of an agent")
	_, found, err = s.projectWorkspace(w)
	require.NoError(t, err)
	assert.False(t, found, "the project of a failed add")
}

func TestMainAgentOfAPlace(t *testing.T) {
	s := newStore(t)
	w, p := uuid.NewV7(), uuid.NewV7()
	require.NoError(t, s.insertWorkspace(protocol.AddWorkspace{ID: w, Name: "W"}))
	require.NoError(t, s.insertProject(protocol.AddProject{ID: p, Workspace: w, Name: "P"}))
	got, err := s.mainAgent(w, &p)
	require.NoError(t, err)
	assert.Equal(t, p, got, "the main agent of the project")
	got, err = s.mainAgent(w, nil)
	require.NoError(t, err)
	assert.Equal(t, w, got, "the main agent of the workspace")
	_, err = s.mainAgent(uuid.NewV7(), nil)
	require.Error(t, err, "a workspace that does not exist")
	found, err := s.agentExists(p)
	require.NoError(t, err)
	assert.True(t, found, "the agent of the project")
	found, err = s.agentExists(uuid.NewV7())
	require.NoError(t, err)
	assert.False(t, found, "an id of no agent")
}

func TestLiveGrantIsUnique(t *testing.T) {
	s := newStore(t)
	w := uuid.NewV7()
	require.NoError(t, s.insertWorkspace(protocol.AddWorkspace{ID: w, Name: "W"}))
	first := uuid.NewV7()
	require.NoError(t, s.insertGrant(protocol.Grant{ID: first, Connector: "acme-git", Resource: "a", Hint: ""}, &w, nil))
	require.Error(t, s.insertGrant(protocol.Grant{ID: uuid.NewV7(), Connector: "acme-git", Resource: "a", Hint: ""}, &w, nil),
		"a second live grant must fail")
	require.NoError(t, s.removeGrant(first))
	require.NoError(t, s.insertGrant(protocol.Grant{ID: uuid.NewV7(), Connector: "acme-git", Resource: "a", Hint: ""}, &w, nil))
}

func TestVersionTwoKeepsItsWorkspaces(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "core.db"))
	require.NoError(t, err)
	qs := make([]string, 0, 5)
	for _, f := range []string{"0001_log.sql", "0002_workspaces.sql"} {
		text, rerr := migrationFiles.ReadFile("migrations/" + f)
		require.NoError(t, rerr)
		qs = append(qs, string(text))
	}
	id := uuid.NewV7()
	qs = append(qs,
		`INSERT INTO core (id) VALUES ('`+uuid.NewV7().String()+`')`,
		`INSERT INTO workspaces (id, name) VALUES ('`+id.String()+`', 'old')`,
		`PRAGMA user_version = 2`)
	for _, q := range qs {
		_, err = db.Exec(q)
		require.NoError(t, err, q)
	}
	db.Close()

	s, err := openStore(dir)
	require.NoError(t, err)
	defer s.Close()
	ws, err := s.workspaces()
	require.NoError(t, err)
	require.Len(t, ws, 1, "workspaces")
	require.Equal(t, id, ws[0].ID)
	require.Equal(t, "old", ws[0].Name)
	require.Nil(t, ws[0].Color)
	require.Nil(t, ws[0].Glyph)
}

func TestVersionThreeGetsMainAgents(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "core.db"))
	require.NoError(t, err)
	qs := make([]string, 0, 7)
	for _, f := range []string{"0001_log.sql", "0002_workspaces.sql", "0003_workspace_look.sql"} {
		text, rerr := migrationFiles.ReadFile("migrations/" + f)
		require.NoError(t, rerr)
		qs = append(qs, string(text))
	}
	w, p := uuid.NewV7(), uuid.NewV7()
	qs = append(qs,
		`INSERT INTO core (id) VALUES ('`+uuid.NewV7().String()+`')`,
		`INSERT INTO workspaces (id, name) VALUES ('`+w.String()+`', 'old')`,
		`INSERT INTO projects (id, workspace, name) VALUES ('`+p.String()+`', '`+w.String()+`', 'proj')`,
		`PRAGMA user_version = 3`)
	for _, q := range qs {
		_, err = db.Exec(q)
		require.NoError(t, err, q)
	}
	db.Close()

	s, err := openStore(dir)
	require.NoError(t, err)
	defer s.Close()
	ws, err := s.workspaces()
	require.NoError(t, err)
	require.Len(t, ws, 1, "workspaces")
	same(t, ws[0].Agent, mainAgent(w, "old"))
	require.Len(t, ws[0].Projects, 1, "projects")
	same(t, ws[0].Projects[0].Agents, &[]protocol.Agent{*mainAgent(p, "proj")})
}

func TestVersionFourKeepsAgentsWithNoLook(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "core.db"))
	require.NoError(t, err)
	qs := make([]string, 0, 8)
	for _, f := range []string{"0001_log.sql", "0002_workspaces.sql", "0003_workspace_look.sql"} {
		text, rerr := migrationFiles.ReadFile("migrations/" + f)
		require.NoError(t, rerr)
		qs = append(qs, string(text))
	}
	w, p := uuid.NewV7(), uuid.NewV7()
	qs = append(qs,
		`INSERT INTO core (id) VALUES ('`+uuid.NewV7().String()+`')`,
		`INSERT INTO workspaces (id, name) VALUES ('`+w.String()+`', 'old')`,
		`INSERT INTO projects (id, workspace, name) VALUES ('`+p.String()+`', '`+w.String()+`', 'proj')`)
	agents, err := migrationFiles.ReadFile("migrations/0004_agents.sql")
	require.NoError(t, err)
	qs = append(qs, string(agents), `PRAGMA user_version = 4`)
	for _, q := range qs {
		_, err = db.Exec(q)
		require.NoError(t, err, q)
	}
	db.Close()

	s, err := openStore(dir)
	require.NoError(t, err)
	defer s.Close()
	ws, err := s.workspaces()
	require.NoError(t, err)
	require.Len(t, ws, 1, "workspaces")
	same(t, ws[0].Agent, mainAgent(w, "old"))
	require.Len(t, ws[0].Projects, 1, "projects")
	same(t, ws[0].Projects[0].Agents, &[]protocol.Agent{*mainAgent(p, "proj")})
}
