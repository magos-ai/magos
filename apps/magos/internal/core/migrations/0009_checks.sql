-- The rules of the rows that the code keeps, also for a write that skips it.
-- SQLite takes a NULL in a PRIMARY KEY that is not an INTEGER, so each id is
-- NOT NULL too. length() counts the characters up to a NUL, so a text that must
-- not be empty is compared with ''.

-- One row: the core reads the first one.
DELETE FROM core WHERE rowid > (SELECT MIN(rowid) FROM core);
CREATE UNIQUE INDEX core_one ON core ((1));

ALTER TABLE servos ALTER COLUMN id SET NOT NULL;
-- NULL for an entry of the core.
ALTER TABLE log ADD CHECK (servo_seq > 0);

ALTER TABLE workspaces ALTER COLUMN id SET NOT NULL;
ALTER TABLE workspaces ADD CHECK (name <> '' AND length(name) <= 100);
ALTER TABLE workspaces ADD CHECK (color <> '' AND length(color) <= 32);
ALTER TABLE workspaces ADD CHECK (glyph <> '' AND length(glyph) <= 32);

ALTER TABLE projects ALTER COLUMN id SET NOT NULL;
ALTER TABLE projects ADD CHECK (name <> '' AND length(name) <= 100);

ALTER TABLE grants ALTER COLUMN id SET NOT NULL;
ALTER TABLE grants ADD CHECK (removed IN (0, 1));
ALTER TABLE grants ADD CHECK (resource <> '' AND length(resource) <= 400);
ALTER TABLE grants ADD CHECK (length(hint) <= 1000);

ALTER TABLE agents ALTER COLUMN id SET NOT NULL;
ALTER TABLE agents ADD CHECK (main IN (0, 1));
ALTER TABLE agents ADD CHECK (name <> '' AND length(name) <= 100);
ALTER TABLE agents ADD CHECK (color <> '' AND length(color) <= 32);
ALTER TABLE agents ADD CHECK (detail <> '' AND length(detail) <= 32);

ALTER TABLE extensions ALTER COLUMN id SET NOT NULL;
ALTER TABLE extensions ADD CHECK (removed IN (0, 1));
ALTER TABLE extensions ADD CHECK (source <> '' AND length(source) <= 2048);
ALTER TABLE extensions ADD CHECK (length(sha) IN (40, 64) AND sha NOT GLOB '*[^0-9a-f]*');
ALTER TABLE extensions ADD CHECK (name <> '' AND length(name) <= 100);
ALTER TABLE extensions ADD CHECK (length(ref) <= 256);
ALTER TABLE extensions ADD CHECK (kind IN ('', 'plugin', 'skill'));
