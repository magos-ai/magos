-- An extension is a skill or a plugin from a git link, pinned at a commit,
-- for a workspace or for one of its projects: exactly one of the two is
-- set. A removed or a replaced one stays as a row, so a late resend of its
-- add finds it and changes nothing.
CREATE TABLE extensions (
	id TEXT PRIMARY KEY,
	workspace TEXT REFERENCES workspaces (id),
	project TEXT REFERENCES projects (id),
	source TEXT NOT NULL,
	path TEXT NOT NULL,
	sha TEXT NOT NULL, -- the commit: COMMIT is a keyword of SQL
	name TEXT NOT NULL,
	removed INTEGER NOT NULL DEFAULT 0,
	CHECK ((workspace IS NULL) <> (project IS NULL))
);

-- One live item of a source and a path for each workspace and each project.
CREATE UNIQUE INDEX extensions_workspace ON extensions (workspace, source, path)
	WHERE workspace IS NOT NULL AND NOT removed;
CREATE UNIQUE INDEX extensions_project ON extensions (project, source, path)
	WHERE project IS NOT NULL AND NOT removed;
