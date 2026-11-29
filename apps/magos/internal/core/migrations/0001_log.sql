CREATE TABLE core (id TEXT NOT NULL);

CREATE TABLE servos (id TEXT PRIMARY KEY, acked INTEGER NOT NULL);

CREATE TABLE log (
	seq INTEGER PRIMARY KEY,
	at INTEGER NOT NULL,
	servo TEXT,
	session TEXT,
	kind TEXT NOT NULL,
	body TEXT NOT NULL,
	servo_seq INTEGER,
	command TEXT,
	question TEXT
);

-- NULL values never collide in a unique index: the entries of the core
-- (servo_seq NULL), and the entries with no command or question, may repeat.
CREATE UNIQUE INDEX log_servo_seq ON log (servo, servo_seq);
CREATE UNIQUE INDEX log_command ON log (command);
CREATE UNIQUE INDEX log_question ON log (question);
