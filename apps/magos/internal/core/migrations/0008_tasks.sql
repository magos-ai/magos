-- The read of one task reads the entries of its sessions.
CREATE INDEX log_session ON log (session, seq);

-- The settings of the core: the last row holds them. Each change adds a row with
-- the id of its command, so a command that comes again changes nothing.
-- keep_task_days is how long a Servo keeps the folder of a finished task; 0
-- keeps each folder.
CREATE TABLE settings (
	id INTEGER PRIMARY KEY,
	command TEXT NOT NULL UNIQUE,
	keep_task_days INTEGER NOT NULL CHECK (keep_task_days BETWEEN 0 AND 365)
);
INSERT INTO settings (command, keep_task_days) VALUES ('', 7);
