-- List blocks keep their indent beside the block they belong to. Existing
-- blocks are not lists, so the default depth 0 is the right migration value.
ALTER TABLE note_block ADD COLUMN depth INTEGER NOT NULL DEFAULT 0;
