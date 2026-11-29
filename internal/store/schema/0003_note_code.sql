-- Code blocks keep their language beside the block they belong to. Existing
-- blocks are plain text, so the empty default is the right migration value.
ALTER TABLE note_block ADD COLUMN language TEXT NOT NULL DEFAULT '';
