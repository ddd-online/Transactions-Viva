package notes

import (
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/window"

	"transactions/internal/domain"
)

// document owns one note's editor text, its block list and the line index that
// maps text lines to blocks. The page reads them and uses the editor handle for
// input; structural changes (load, text events, split/merge, insert/remove,
// reorder, undo, save) go through the methods here, which keep the three in
// step.
type document struct {
	editor *text.Editor
	blocks []domain.NoteBlock
	lines  []string
	// starts caches the byte offset of every line's first character.
	starts []int
}

func newDocument() document {
	return document{editor: text.NewEditor("")}
}

// load installs a note's blocks: the editor text is their lines, an image or a
// divider owns an empty line, and the caret starts at the first line.
func (d *document) load(blocks []domain.NoteBlock) {
	if len(blocks) == 0 {
		blocks = []domain.NoteBlock{{Kind: domain.NoteBlockText}}
	}
	d.blocks = make([]domain.NoteBlock, len(blocks))
	copy(d.blocks, blocks)
	d.lines = make([]string, len(d.blocks))
	for index := range d.blocks {
		if d.blocks[index].Kind == domain.NoteBlockImage {
			d.blocks[index].Text = ""
			d.lines[index] = ""
			continue
		}
		d.lines[index] = d.blocks[index].Text
	}
	d.editor = text.NewEditor(strings.Join(d.lines, "\n"))
	d.editor.MoveTo(0, false)
	d.starts = d.starts[:0]
}

// restore replaces the whole document, as undo does.
func (d *document) restore(value string, blocks []domain.NoteBlock, selection text.Range) {
	d.editor = text.NewEditor(value)
	d.editor.SetSelection(selection)
	d.blocks = make([]domain.NoteBlock, len(blocks))
	copy(d.blocks, blocks)
	d.lines = strings.Split(value, "\n")
	d.starts = d.starts[:0]
}

// relabel takes the blocks a save returned, keeping the editor text as it is.
func (d *document) relabel(blocks []domain.NoteBlock) {
	d.blocks = make([]domain.NoteBlock, len(blocks))
	copy(d.blocks, blocks)
	d.lines = make([]string, len(d.blocks))
	for index := range d.blocks {
		if d.blocks[index].Kind == domain.NoteBlockImage {
			d.blocks[index].Text = ""
			d.lines[index] = ""
			continue
		}
		d.lines[index] = d.blocks[index].Text
	}
	d.starts = d.starts[:0]
}

// sync splits the editor's text into lines. It never pads or truncates: the
// caller that changes the text keeps the block list in step.
func (d *document) sync() {
	d.lines = strings.Split(d.editor.String(), "\n")
	d.starts = d.starts[:0]
}

// insert adds a block at index; the line it owns is already in the text.
func (d *document) insert(index int, block domain.NoteBlock) {
	index = max(0, min(index, len(d.blocks)))
	blocks := make([]domain.NoteBlock, 0, len(d.blocks)+1)
	blocks = append(blocks, d.blocks[:index]...)
	blocks = append(blocks, block)
	blocks = append(blocks, d.blocks[index:]...)
	d.blocks = blocks
}

// remove drops one block. Its line was already joined away by the event.
func (d *document) remove(index int) {
	if index < 0 || index >= len(d.blocks) {
		return
	}
	d.blocks = append(d.blocks[:index], d.blocks[index+1:]...)
}

// replace changes one block in place.
func (d *document) replace(index int, block domain.NoteBlock) {
	if index < 0 || index >= len(d.blocks) {
		return
	}
	d.blocks[index] = block
}

// setKind changes one block's kind and heading level.
func (d *document) setKind(index int, kind string, level int) {
	if index < 0 || index >= len(d.blocks) {
		return
	}
	d.blocks[index].Kind = kind
	d.blocks[index].Level = level
}

// commit copies each block's line into its text, as a save does.
func (d *document) commit() {
	d.sync()
	for index := range d.blocks {
		if d.blocks[index].Kind == domain.NoteBlockImage {
			d.blocks[index].Text = ""
			continue
		}
		if index < len(d.lines) {
			d.blocks[index].Text = d.lines[index]
		}
	}
}

// noteBlocks returns the blocks to save for noteID.
func (d *document) noteBlocks(noteID string) []domain.NoteBlock {
	blocks := make([]domain.NoteBlock, len(d.blocks))
	for index, block := range d.blocks {
		block.NoteID = noteID
		blocks[index] = block
	}
	return blocks
}

// clear empties the document, as leaving a note does.
func (d *document) clear() {
	d.blocks = nil
	d.lines = nil
	d.editor = text.NewEditor("")
	d.starts = d.starts[:0]
}

// deleteBlock removes one block and its line, rebuilding the editor text.
func (d *document) deleteBlock(index int) {
	if index < 0 || index >= len(d.blocks) {
		return
	}
	lines := make([]string, 0, len(d.lines))
	for at, line := range d.lines {
		if at != index {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		lines = append(lines, "")
	}
	blocks := make([]domain.NoteBlock, 0, len(d.blocks))
	for at, block := range d.blocks {
		if at != index {
			blocks = append(blocks, block)
		}
	}
	if len(blocks) == 0 {
		blocks = append(blocks, domain.NoteBlock{Kind: domain.NoteBlockText})
	}
	d.editor = text.NewEditor(strings.Join(lines, "\n"))
	d.blocks = blocks
	d.lines = lines
	d.starts = d.starts[:0]
}

// reorder moves the blocks into the given order and rebuilds the text. An
// order naming a missing block is ignored.
func (d *document) reorder(order []int) {
	seen := make(map[int]bool, len(order))
	for _, index := range order {
		if index < 0 || index >= len(d.blocks) || seen[index] {
			return
		}
		seen[index] = true
	}
	blocks := make([]domain.NoteBlock, 0, len(order))
	lines := make([]string, 0, len(order))
	for _, index := range order {
		blocks = append(blocks, d.blocks[index])
		lines = append(lines, d.lines[index])
	}
	d.blocks, d.lines = blocks, lines
	d.editor = text.NewEditor(strings.Join(lines, "\n"))
	d.starts = d.starts[:0]
}

// applyText applies one text event and reconciles the blocks with the lines it
// produced: extra lines add text blocks after startBlock, and removed lines drop
// the blocks the join swallowed.
func (d *document) applyText(event window.TextEvent, startBlock int) {
	before := d.lineCount()
	event.Apply(d.editor)
	d.sync()
	if delta := len(d.lines) - before; delta > 0 {
		for count := 0; count < delta; count++ {
			d.insert(startBlock+1+count, domain.NoteBlock{Kind: domain.NoteBlockText})
		}
	} else if delta < 0 {
		remove := min(-delta, len(d.blocks)-startBlock-1)
		for count := 0; count < remove; count++ {
			d.remove(startBlock + 1)
		}
	}
}

// lineCount is the number of lines in the editor's text.
func (d *document) lineCount() int { return strings.Count(d.editor.String(), "\n") + 1 }

// lineStarts returns every line's byte offset, cached until the next sync.
func (d *document) lineStarts() []int {
	starts := d.starts[:0]
	offset := 0
	for index, line := range d.lines {
		starts = append(starts, offset)
		offset += len(line)
		if index < len(d.lines)-1 {
			offset++
		}
	}
	d.starts = starts
	return starts
}

// position turns a byte offset into a block and an offset inside its line.
func (d *document) position(offset int) (int, int) {
	lineStarts := d.lineStarts()
	block := 0
	for index := range lineStarts {
		if offset >= lineStarts[index] {
			block = index
		}
	}
	inLine := offset
	if block < len(lineStarts) {
		inLine = offset - lineStarts[block]
	}
	line := ""
	if block < len(d.lines) {
		line = d.lines[block]
	}
	return block, max(0, min(inLine, len(line)))
}

// blockStart is the byte offset of a block's first character.
func (d *document) blockStart(block int) int {
	if block <= 0 {
		return 0
	}
	starts := d.lineStarts()
	if block < len(starts) {
		return starts[block]
	}
	return len(d.editor.String())
}

// bytesToRune converts a byte offset to the editor's rune offset.
func (d *document) bytesToRune(offset int) int {
	value := d.editor.String()
	return utf8.RuneCountInString(value[:max(0, min(offset, len(value)))])
}
