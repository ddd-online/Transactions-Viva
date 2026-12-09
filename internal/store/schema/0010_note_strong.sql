-- Bold runs: one row per run of a block's text, held as the byte offsets it
-- already points at. A run has no style column — the row is the bold. Offsets are
-- bytes into note_block.text.
CREATE TABLE note_block_strong (
  block_id TEXT NOT NULL,
  start_offset INTEGER NOT NULL,
  end_offset INTEGER NOT NULL,
  sort_order INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (block_id, sort_order)
);

-- index idx_note_block_strong_block
CREATE INDEX idx_note_block_strong_block ON note_block_strong(block_id);
