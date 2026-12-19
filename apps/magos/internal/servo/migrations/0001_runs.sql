-- Each event that the core has not acked, as one line of the protocol.
CREATE TABLE queue (seq INTEGER PRIMARY KEY, event TEXT NOT NULL);

-- One row for each session that has not ended: run is its JSON.
CREATE TABLE runs (session TEXT PRIMARY KEY, run TEXT NOT NULL);

-- Each fact of a run that a resume needs, in order: fact is its JSON (facts.go).
CREATE TABLE facts (
	seq INTEGER PRIMARY KEY,
	session TEXT NOT NULL REFERENCES runs (session) ON DELETE CASCADE,
	fact TEXT NOT NULL
);

-- One row: last is the highest number that the Servo gave, and 0 while it
-- gave none; core is the id of the core whose welcome it took last, and NULL
-- before the first welcome.
CREATE TABLE numbers (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	last INTEGER NOT NULL CHECK (last >= 0),
	core TEXT
);
INSERT INTO numbers (id, last) VALUES (1, 0);
