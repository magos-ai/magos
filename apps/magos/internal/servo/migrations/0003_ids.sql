-- SQLite takes a NULL in a PRIMARY KEY that is not an INTEGER, so each id is
-- NOT NULL too.
ALTER TABLE runs ALTER COLUMN session SET NOT NULL;
ALTER TABLE tasks ALTER COLUMN task SET NOT NULL;
