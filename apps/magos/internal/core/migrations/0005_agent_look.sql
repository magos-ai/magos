-- The look of an agent: a key of the theme for its colour and one for its
-- detail. NULL in an old row and for the main agent of a workspace, which
-- wears the crown in the workspace's colour.
ALTER TABLE agents ADD COLUMN color TEXT;
ALTER TABLE agents ADD COLUMN detail TEXT;
