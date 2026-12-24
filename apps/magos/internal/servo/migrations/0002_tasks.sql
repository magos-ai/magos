-- One row for each task that has a folder in sessions. connector and repository
-- are '' for a task with no repository. ended is when the last session of the
-- task ended, or when its folder was made, in Unix ms. removed is 0 while the
-- folder is there, and else the days of the setting that removed it.
CREATE TABLE tasks (
	task TEXT PRIMARY KEY,
	connector TEXT NOT NULL,
	repository TEXT NOT NULL,
	ended INTEGER NOT NULL,
	removed INTEGER NOT NULL DEFAULT 0
);
