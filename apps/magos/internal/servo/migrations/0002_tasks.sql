-- One row for each task that has a folder in sessions. connector and repository
-- are '' for a task with no repository. ended is when the last session of the
-- task ended, or when its folder was made, in Unix ms. removed is 0 while the
-- folder is there, and else the days of the setting that removed it. paused is 1
-- while the person paused the task: ended moves to the end of the pause.
CREATE TABLE tasks (
	task TEXT PRIMARY KEY,
	connector TEXT NOT NULL,
	repository TEXT NOT NULL CHECK ((repository = '') = (connector = '')),
	ended INTEGER NOT NULL CHECK (ended >= 0),
	removed INTEGER NOT NULL DEFAULT 0 CHECK (removed >= 0),
	paused INTEGER NOT NULL DEFAULT 0 CHECK (paused IN (0, 1))
);
