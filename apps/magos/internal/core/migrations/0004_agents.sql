-- An agent is in a workspace or in one of its projects: exactly one of the
-- two is set. An agent of a workspace is its main agent.
CREATE TABLE agents (
	id TEXT PRIMARY KEY,
	workspace TEXT REFERENCES workspaces (id),
	project TEXT REFERENCES projects (id),
	name TEXT NOT NULL,
	main INTEGER NOT NULL DEFAULT 0,
	CHECK ((workspace IS NULL) <> (project IS NULL)),
	CHECK (project IS NOT NULL OR main = 1)
);

-- A workspace holds only its main agent; a project holds one main agent.
CREATE UNIQUE INDEX agents_of_workspace ON agents (workspace)
	WHERE workspace IS NOT NULL;
CREATE UNIQUE INDEX agents_main_of_project ON agents (project)
	WHERE project IS NOT NULL AND main = 1;

-- The main agent that the add of a place makes has the id of the add.
INSERT INTO agents (id, workspace, name, main)
	SELECT id, id, name, 1 FROM workspaces ORDER BY rowid;
INSERT INTO agents (id, project, name, main)
	SELECT id, id, name, 1 FROM projects ORDER BY rowid;
