-- The ref that the commit of an item came from, as refs/tags/v2.14.0, and
-- the kind of the item, as plugin or skill: '' for none, as path. An item
-- of no kind takes no part in the rule of one name in a place.
ALTER TABLE extensions ADD COLUMN ref TEXT NOT NULL DEFAULT '';
ALTER TABLE extensions ADD COLUMN kind TEXT NOT NULL DEFAULT '';
