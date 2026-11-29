-- Text links: one row per run of a block's text. The run is the anchor text,
-- held on note_block as the offsets it already points at; target is the address
-- as typed, which may still be empty while the link is only marked. Offsets are
-- bytes into note_block.text.
CREATE TABLE note_block_link (
  block_id TEXT NOT NULL,
  start_offset INTEGER NOT NULL,
  end_offset INTEGER NOT NULL,
  target TEXT NOT NULL DEFAULT '',
  sort_order INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (block_id, sort_order)
);

-- index idx_note_block_link_block
CREATE INDEX idx_note_block_link_block ON note_block_link(block_id);
