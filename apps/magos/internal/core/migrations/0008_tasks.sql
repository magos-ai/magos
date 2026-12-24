-- The read of one task reads the entries of its sessions.
CREATE INDEX log_session ON log (session, seq);

-- The settings of the core, in one row. keep_task_days is how long a Servo
-- keeps the folder of a finished task; 0 keeps each folder.
CREATE TABLE settings (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	keep_task_days INTEGER NOT NULL DEFAULT 7 CHECK (keep_task_days BETWEEN 0 AND 365)
);
INSERT INTO settings (id) VALUES (1);
