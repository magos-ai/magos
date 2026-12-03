CREATE TABLE workspaces (id TEXT PRIMARY KEY, name TEXT NOT NULL);

CREATE TABLE projects (
	id TEXT PRIMARY KEY,
	workspace TEXT NOT NULL REFERENCES workspaces (id),
	name TEXT NOT NULL
);

-- A grant gives one resource of one connector to a workspace or to one
-- of its projects: exactly one of the two is set. A removed grant stays
-- as a row, so a late resend of its add finds it and does not give the
-- access back.
CREATE TABLE grants (
	id TEXT PRIMARY KEY,
	workspace TEXT REFERENCES workspaces (id),
	project TEXT REFERENCES projects (id),
	connector TEXT NOT NULL,
	resource TEXT NOT NULL,
	hint TEXT NOT NULL,
	removed INTEGER NOT NULL DEFAULT 0,
	CHECK ((workspace IS NULL) <> (project IS NULL))
);

-- One live grant of a resource for each workspace and each project.
CREATE UNIQUE INDEX grants_workspace ON grants (workspace, connector, resource)
	WHERE workspace IS NOT NULL AND NOT removed;
CREATE UNIQUE INDEX grants_project ON grants (project, connector, resource)
	WHERE project IS NOT NULL AND NOT removed;
