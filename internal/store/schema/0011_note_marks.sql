-- Inline formats are one ordered list per block, held in one JSON column instead
-- of a table per format: a mark is {kind, start, end, target}, its offsets are
-- bytes into note_block.text, and an empty string means the block has none.
ALTER TABLE note_block ADD COLUMN marks TEXT NOT NULL DEFAULT '';

-- Move what the two format tables held into the block's column: a bold run is the
-- switch kind, a link the address kind. Order inside the array does not matter —
-- the list is normalized (sorted, clamped, merged by its rules) when it is read.
UPDATE note_block SET marks = (
  SELECT json_group_array(json_object(
    'kind', kind, 'start', start_offset, 'end', end_offset, 'target', target
  ))
  FROM (
    SELECT 'bold' AS kind, start_offset, end_offset, '' AS target, 0 AS ord
      FROM note_block_strong WHERE block_id = note_block.id
    UNION ALL
    SELECT 'link' AS kind, start_offset, end_offset, target, 1 AS ord
      FROM note_block_link WHERE block_id = note_block.id
    ORDER BY ord, start_offset
  )
) WHERE id IN (SELECT block_id FROM note_block_strong UNION SELECT block_id FROM note_block_link);

-- The column is the only place a mark lives now.
DROP TABLE note_block_strong;
DROP TABLE note_block_link;
