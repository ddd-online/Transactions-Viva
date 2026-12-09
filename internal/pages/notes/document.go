package notes

import (
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/window"

	"transactions/internal/domain"
)

// document owns one note's editor text, its block list and the byte range each
// block occupies in that text. It is the draft's inner structure: the page reads
// it through draft's accessors, and every write happens inside an edit (see
// note_edit.go), never from a paint. A block's text may contain newlines: code blocks
// are one block spanning several lines, while text and headings still split at
// every newline. The editor remains one buffer, so selection, undo and saving
// stay note-wide.
type document struct {
	editor *text.Editor
	blocks []domain.NoteBlock
	// lines holds one block's own text. It is the source of truth structural
	// edits rebuild the editor from; a code block's entry may contain newlines.
	lines []string
	// starts is the byte offset of each block's first character.
	starts []int
}

func newDocument() document {
	return document{editor: text.NewEditor("")}
}

// load installs a note's blocks. A picture or rule owns no text, a code block
// keeps its newlines, and the caret starts at the first block.
func (d *document) load(blocks []domain.NoteBlock) {
	if len(blocks) == 0 {
		blocks = []domain.NoteBlock{{Kind: domain.NoteBlockText}}
	}
	d.blocks = make([]domain.NoteBlock, len(blocks))
	copy(d.blocks, blocks)
	d.lines = make([]string, len(d.blocks))
	for index := range d.blocks {
		d.blocks[index] = normalizeBlock(d.blocks[index])
		d.lines[index] = d.blocks[index].Text
	}
	d.editor = text.NewEditor(strings.Join(d.lines, "\n"))
	d.editor.MoveTo(0, false)
	d.rebuildStarts()
	d.ensureTrailingCodeText()
}

// normalizeBlock keeps a block's stored shape: pictures and rules carry no text,
// only code blocks carry a language, and an unknown language becomes plain.
func normalizeBlock(block domain.NoteBlock) domain.NoteBlock {
	switch block.Kind {
	case domain.NoteBlockImage, domain.NoteBlockDivider:
		block.Text = ""
		block.Language = ""
		block.Depth = 0
	case domain.NoteBlockCode:
		block.Level = 0
		block.Depth = 0
		block.Language = domain.NoteLanguage(block.Language)
		// The canvas paints a tab as one cell. Code blocks are written with four
		// spaces, so a pasted tab is stored as the same four spaces.
		block.Text = strings.ReplaceAll(block.Text, "\t", "    ")
	case domain.NoteBlockBullet, domain.NoteBlockOrdered:
		block.Level = 0
		block.Language = ""
		block.Depth = domain.NoteListDepth(block.Depth)
	case domain.NoteBlockHeading:
		block.Depth = 0
		block.Language = ""
	case domain.NoteBlockText:
		block.Level = 0
		block.Depth = 0
		block.Language = ""
	default:
		block.Language = ""
	}
	// Links and bold runs live on a block's words: code, pictures and rules hold
	// neither, and on the others the ranges are fitted back to the text they
	// point at.
	if takesMarks(block.Kind) {
		block.Links = domain.NoteLinks(block.Text, block.Links)
		block.Strong = domain.NoteStrong(block.Text, block.Strong)
	} else {
		block.Links = nil
		block.Strong = nil
	}
	return block
}

// takesMarks reports whether a block kind carries words a mark can sit on — prose,
// a heading and a list item. A code block's words are code, and pictures and rules
// have no words at all, so both kinds carry links and bold runs nowhere else.
func takesMarks(kind string) bool {
	return kind == domain.NoteBlockText || kind == domain.NoteBlockHeading ||
		kind == domain.NoteBlockBullet || kind == domain.NoteBlockOrdered
}

// restore replaces the whole document, as undo does.
func (d *document) restore(_ string, blocks []domain.NoteBlock, selection text.Range) {
	d.blocks = make([]domain.NoteBlock, len(blocks))
	d.lines = make([]string, len(blocks))
	for index := range blocks {
		d.blocks[index] = normalizeBlock(blocks[index])
		d.lines[index] = d.blocks[index].Text
	}
	d.editor = text.NewEditor(strings.Join(d.lines, "\n"))
	d.editor.SetSelection(selection)
	d.rebuildStarts()
	d.ensureTrailingCodeText()
}

// relabel takes the blocks a save returned, keeping the editor text and
// selection as they are. A save that returns the text the editor already holds
// must not touch it at all: the editor may hold a live composition whose
// preedit the input method still owns, and moving it would end that composition
// and leave its letters in the note.
func (d *document) relabel(blocks []domain.NoteBlock) {
	value := strings.Join(d.lines, "\n")
	d.blocks = make([]domain.NoteBlock, len(blocks))
	d.lines = make([]string, len(blocks))
	for index := range blocks {
		d.blocks[index] = normalizeBlock(blocks[index])
		d.lines[index] = d.blocks[index].Text
	}
	if built := strings.Join(d.lines, "\n"); built != value {
		caret := d.editor.ByteOffset(d.editor.Caret())
		selection := d.editor.Selection()
		d.editor = text.NewEditor(built)
		d.editor.SetSelection(selection)
		d.editor.MoveTo(d.bytesToRune(caret), false)
	}
	d.rebuildStarts()
	d.ensureTrailingCodeText()
}

// sync recomputes block starts after the block list or its texts changed. The
// block list itself is kept in step by the caller.
func (d *document) sync() { d.rebuildStarts() }

// rebuildStarts computes each block's byte offset from the block texts.
func (d *document) rebuildStarts() {
	d.starts = d.starts[:0]
	offset := 0
	for index, line := range d.lines {
		d.starts = append(d.starts, offset)
		offset += len(line)
		if index < len(d.lines)-1 {
			offset++
		}
	}
}

// insert adds a block at index and rebuilds the editor around it.
func (d *document) insert(index int, block domain.NoteBlock) {
	index = max(0, min(index, len(d.blocks)))
	block = normalizeBlock(block)
	caret := blockOffset(d.lines, index)
	d.blocks = append(d.blocks, domain.NoteBlock{})
	copy(d.blocks[index+1:], d.blocks[index:])
	d.blocks[index] = block
	d.lines = append(d.lines, "")
	copy(d.lines[index+1:], d.lines[index:])
	d.lines[index] = block.Text
	d.rebuildEditor(caret)
	d.ensureTrailingCodeText()
}

// remove drops one block and rebuilds the editor without its text.
func (d *document) remove(index int) {
	if index < 0 || index >= len(d.blocks) {
		return
	}
	caret := d.blockStart(index)
	d.blocks = append(d.blocks[:index], d.blocks[index+1:]...)
	d.lines = append(d.lines[:index], d.lines[index+1:]...)
	d.rebuildEditor(caret)
	d.ensureTrailingCodeText()
}

// replace changes one block and its text in place.
func (d *document) replace(index int, block domain.NoteBlock) {
	if index < 0 || index >= len(d.blocks) {
		return
	}
	block = normalizeBlock(block)
	caret := d.editor.ByteOffset(d.editor.Caret())
	before := d.blockStart(index)
	d.blocks[index] = block
	d.lines[index] = block.Text
	d.rebuildEditor(before + min(caret-before, len(block.Text)))
	d.ensureTrailingCodeText()
}

// setKind changes one block's kind and heading level. Text stays where it is.
// The indent stays only when one list kind becomes the other; every other
// conversion starts at depth 0, because prose and headings have no depth.
func (d *document) setKind(index int, kind string, level int) {
	if index < 0 || index >= len(d.blocks) {
		return
	}
	current := d.blocks[index]
	depth := 0
	if isListKind(kind) && isListKind(current.Kind) {
		depth = current.Depth
	}
	d.blocks[index].Kind = kind
	d.blocks[index].Level = level
	d.blocks[index].Depth = depth
	d.blocks[index].Language = ""
	if kind == domain.NoteBlockCode {
		d.blocks[index].Language = domain.NoteLanguage(current.Language)
	}
	if !takesMarks(kind) {
		// Code keeps no marks, and a picture or a rule has no words to hold them:
		// both the links and the bold runs go with the words.
		d.blocks[index].Links = nil
		d.blocks[index].Strong = nil
	}
	d.ensureTrailingCodeText()
}

// isListKind reports whether a block kind is a list item.
func isListKind(kind string) bool {
	return kind == domain.NoteBlockBullet || kind == domain.NoteBlockOrdered
}

// setBlockDepth moves a list block to another indent without touching its text.
func (d *document) setBlockDepth(index, depth int) {
	if index < 0 || index >= len(d.blocks) || !isListKind(d.blocks[index].Kind) {
		return
	}
	d.blocks[index].Depth = domain.NoteListDepth(depth)
}

// commit copies each block's text into its stored row, as a save does.
func (d *document) commit() {
	for index := range d.blocks {
		if index < len(d.lines) {
			d.blocks[index].Text = d.lines[index]
		}
	}
	d.rebuildStarts()
}

// noteBlocks returns the blocks to save for noteID.
func (d *document) noteBlocks(noteID string) []domain.NoteBlock {
	blocks := make([]domain.NoteBlock, len(d.blocks))
	for index, block := range d.blocks {
		block.NoteID = noteID
		if index < len(d.lines) {
			block.Text = d.lines[index]
		}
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

// deleteBlock removes one block and rebuilds the editor without it. The note
// always keeps one empty text block.
func (d *document) deleteBlock(index int) {
	if index < 0 || index >= len(d.blocks) {
		return
	}
	caret := d.blockStart(index)
	d.blocks = append(d.blocks[:index], d.blocks[index+1:]...)
	d.lines = append(d.lines[:index], d.lines[index+1:]...)
	if len(d.blocks) == 0 {
		d.blocks = []domain.NoteBlock{{Kind: domain.NoteBlockText}}
		d.lines = []string{""}
	}
	d.rebuildEditor(min(caret, len(strings.Join(d.lines, "\n"))))
	d.ensureTrailingCodeText()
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
	caret := d.editor.ByteOffset(d.editor.Caret())
	d.blocks, d.lines = blocks, lines
	d.rebuildEditor(min(caret, len(strings.Join(d.lines, "\n"))))
	d.ensureTrailingCodeText()
}

// applyText applies one text event and reconciles the block list with the text
// it replaced. A code block keeps every newline the edit puts inside it; a text
// or heading block splits at each newline, and an edit across blocks merges them
// at the block where it began.
func (d *document) applyText(event window.TextEvent) {
	before := d.editor.String()
	beforeSelection := d.editor.Selection()
	if event.HasReplacement {
		// Apply selects the replacement range before the event. An input method's
		// replacement can start away from the current caret, so the caret's own
		// selection is not where the edit happens.
		beforeSelection = text.Range{Start: event.Replacement.Start, End: event.Replacement.End}
	}
	d.rebuildStarts()
	oldBlocks, oldLines, oldStarts := d.blocks, d.lines, append([]int(nil), d.starts...)
	event.Apply(d.editor)
	after := d.editor.String()
	if before == after {
		d.sync()
		return
	}
	start, oldEnd, newEnd := eventSpan(before, after, beforeSelection, event)
	if start > len(after) {
		start = len(after)
	}
	if newEnd > len(after) {
		newEnd = len(after)
	}
	if newEnd < start {
		newEnd = start
	}
	if oldEnd > len(before) {
		oldEnd = len(before)
	}
	startBlock := blockAt(oldStarts, start)
	endBlock := blockAt(oldStarts, oldEnd)
	prefix := oldLines[startBlock][:min(max(start-oldStarts[startBlock], 0), len(oldLines[startBlock]))]
	suffixAt := min(max(oldEnd-oldStarts[endBlock], 0), len(oldLines[endBlock]))
	combined := prefix + after[start:newEnd] + oldLines[endBlock][suffixAt:]

	blocks := append([]domain.NoteBlock(nil), oldBlocks[:startBlock]...)
	base := oldBlocks[startBlock]
	if base.Kind == domain.NoteBlockCode {
		base.Text = combined
		blocks = append(blocks, base)
	} else {
		if base.Kind != domain.NoteBlockText && base.Kind != domain.NoteBlockHeading &&
			!isListKind(base.Kind) {
			base = domain.NoteBlock{Kind: domain.NoteBlockText}
		}
		for index, line := range strings.Split(combined, "\n") {
			block := base
			block.Text = line
			if index > 0 {
				if isListKind(base.Kind) {
					// A newline inside a list item is the next item at the
					// same indent, not a paragraph.
					block = domain.NoteBlock{Kind: base.Kind, Depth: base.Depth, Text: line}
				} else {
					block = domain.NoteBlock{Kind: domain.NoteBlockText, Text: line}
				}
			}
			blocks = append(blocks, block)
		}
	}
	rangeEnd := len(blocks)
	blocks = append(blocks, oldBlocks[endBlock+1:]...)
	lines := make([]string, len(blocks))
	for index := range blocks {
		blocks[index] = normalizeBlock(blocks[index])
		lines[index] = blocks[index].Text
	}
	// The blocks the edit replaced give their links and their bold runs to the
	// blocks that took their place: an edit before or after a mark moves it, and
	// one through it keeps whatever text survived.
	oldSpan := oldBlocks[startBlock : endBlock+1]
	oldLineStarts := lineOffsets(oldLines[startBlock : endBlock+1])
	newSpan := blocks[startBlock:rangeEnd]
	newLineStarts := lineOffsets(lines[startBlock:rangeEnd])
	from, to := start-oldStarts[startBlock], oldEnd-oldStarts[startBlock]
	remapLinks(oldSpan, oldLineStarts, newSpan, newLineStarts, from, to)
	remapStrong(oldSpan, oldLineStarts, newSpan, newLineStarts, from, to)
	for index := startBlock; index < rangeEnd; index++ {
		blocks[index].Links = domain.NoteLinks(lines[index], blocks[index].Links)
		blocks[index].Strong = domain.NoteStrong(lines[index], blocks[index].Strong)
	}
	d.blocks, d.lines = blocks, lines
	d.rebuildStarts()
	d.ensureTrailingCodeText()
	// The editor already holds the event's text. Rebuilding it only happens if
	// the block walk could not account for the same value, which a bug in that
	// walk would cause; keeping the guard makes such a bug a no-op instead of a
	// corrupt save.
	if d.editor.String() != strings.Join(d.lines, "\n") {
		caret := d.editor.ByteOffset(d.editor.Caret())
		d.rebuildEditor(min(caret, newEnd))
	}
}

// eventSpan is the byte range one event replaced. The event's selection names
// the insertion point or the replaced selection; the diff is only the fallback
// for composition events, where a repeated character (a newline, say) would make
// a pure prefix/suffix match point at the wrong block boundary.
func eventSpan(before, after string, selection text.Range, event window.TextEvent) (start, oldEnd, newEnd int) {
	start = byteAtRune(before, selection.Start)
	oldEnd = byteAtRune(before, selection.End)
	switch event.Kind {
	case window.TextInsert, window.TextPaste:
		newEnd = start + len(event.Text)
		if newEnd > len(after) || start > len(after) || after[start:newEnd] != event.Text {
			return changedSpan(before, after)
		}
	case window.TextCommandEvent:
		switch event.Command {
		case window.TextInsertNewline, window.TextInsertLineBreak:
			newEnd = start + 1
			if newEnd > len(after) || start > len(after) || after[start:newEnd] != "\n" {
				return changedSpan(before, after)
			}
		case window.TextDeleteBackward:
			if start == oldEnd {
				start = prevRuneStart(before, start)
				oldEnd = start + runeLenAt(before, start)
			}
			newEnd = start
		case window.TextDeleteForward:
			if start == oldEnd {
				oldEnd = start + runeLenAt(before, start)
			}
			newEnd = start
		default:
			return changedSpan(before, after)
		}
	default:
		return changedSpan(before, after)
	}
	return start, oldEnd, newEnd
}

// byteAtRune is the byte offset of a rune offset in value.
func byteAtRune(value string, offset int) int {
	if offset <= 0 {
		return 0
	}
	seen := 0
	for index := range value {
		if seen == offset {
			return index
		}
		seen++
	}
	return len(value)
}

// prevRuneStart is the byte offset of the rune before offset.
func prevRuneStart(value string, offset int) int {
	if offset <= 0 {
		return 0
	}
	_, size := utf8.DecodeLastRuneInString(value[:offset])
	return offset - size
}

// runeLenAt is the byte length of the rune at offset.
func runeLenAt(value string, offset int) int {
	if offset < 0 || offset >= len(value) {
		return 0
	}
	_, size := utf8.DecodeRuneInString(value[offset:])
	return size
}

// changedSpan is the byte range an edit replaced: the common prefix and suffix
// of before and after name the changed start, its old end and its new end.
func changedSpan(before, after string) (start, oldEnd, newEnd int) {
	limit := min(len(before), len(after))
	for start < limit && before[start] == after[start] {
		start++
	}
	suffix := 0
	for suffix < len(before)-start && suffix < len(after)-start &&
		before[len(before)-1-suffix] == after[len(after)-1-suffix] {
		suffix++
	}
	return start, len(before) - suffix, len(after) - suffix
}

// deleteDivider removes the rule at index and its separator, putting the caret
// at the start of the line that was under it.
func (d *document) deleteDivider(index int) bool {
	if index < 0 || index >= len(d.blocks) || d.blocks[index].Kind != domain.NoteBlockDivider {
		return false
	}
	caret := d.blockStart(index)
	d.blocks = append(d.blocks[:index], d.blocks[index+1:]...)
	d.lines = append(d.lines[:index], d.lines[index+1:]...)
	if len(d.blocks) == 0 {
		d.blocks = []domain.NoteBlock{{Kind: domain.NoteBlockText}}
		d.lines = []string{""}
	}
	d.rebuildEditor(min(caret, len(strings.Join(d.lines, "\n"))))
	d.ensureTrailingCodeText()
	return true
}

// insertCold puts a picture or a rule at the caret: it takes an empty text
// block's place, or goes after the block the caret is in. A picture always gets
// a text line under it; a rule uses the text line already under it, or opens one
// when it ends the note.
func (d *document) insertCold(block domain.NoteBlock, trail bool) {
	d.rebuildStarts()
	current, inBlock := d.position(d.editor.ByteOffset(d.editor.Caret()))
	if current < 0 || current >= len(d.blocks) {
		return
	}
	block = normalizeBlock(block)
	empty := inBlock == 0 && strings.TrimSpace(d.lines[current]) == "" && takesText(d.blocks[current].Kind)
	blocks := append([]domain.NoteBlock(nil), d.blocks...)
	lines := append([]string(nil), d.lines...)
	at := current
	if empty {
		blocks[current] = block
		lines[current] = ""
	} else {
		at = current + 1
		blocks = append(blocks, domain.NoteBlock{})
		copy(blocks[at+1:], blocks[at:])
		blocks[at] = block
		lines = append(lines, "")
		copy(lines[at+1:], lines[at:])
		lines[at] = ""
	}
	follow := at + 1
	if trail {
		// A picture always gets its own empty text line under it.
		blocks = append(blocks, domain.NoteBlock{})
		copy(blocks[follow+1:], blocks[follow:])
		blocks[follow] = domain.NoteBlock{Kind: domain.NoteBlockText}
		lines = append(lines, "")
		copy(lines[follow+1:], lines[follow:])
		lines[follow] = ""
	} else if follow >= len(blocks) {
		// A rule at the end of the note opens the line the caret goes to.
		blocks = append(blocks, domain.NoteBlock{Kind: domain.NoteBlockText})
		lines = append(lines, "")
	}
	d.blocks, d.lines = blocks, lines
	d.rebuildEditor(blockOffset(lines, follow))
	d.ensureTrailingCodeText()
}

// insertCode puts a code block at the caret. An empty text block is replaced;
// otherwise the code block goes after the block the caret is in. When the code
// block ends the note, an empty text block follows it so writing can continue.
func (d *document) insertCode(language string) int {
	d.rebuildStarts()
	current, inBlock := d.position(d.editor.ByteOffset(d.editor.Caret()))
	if current < 0 || current >= len(d.blocks) {
		return -1
	}
	block := domain.NoteBlock{Kind: domain.NoteBlockCode, Language: domain.NoteLanguage(language)}
	kind := d.blocks[current].Kind
	empty := inBlock == 0 && strings.TrimSpace(d.lines[current]) == "" &&
		(kind == domain.NoteBlockText || isListKind(kind))
	at := current
	if empty {
		d.blocks[current] = block
		d.lines[current] = ""
	} else {
		at = current + 1
		d.blocks = append(d.blocks, domain.NoteBlock{})
		copy(d.blocks[at+1:], d.blocks[at:])
		d.blocks[at] = block
		d.lines = append(d.lines, "")
		copy(d.lines[at+1:], d.lines[at:])
		d.lines[at] = ""
	}
	if at+1 >= len(d.blocks) {
		d.blocks = append(d.blocks, domain.NoteBlock{Kind: domain.NoteBlockText})
		d.lines = append(d.lines, "")
	}
	d.rebuildEditor(blockOffset(d.lines, at))
	d.ensureTrailingCodeText()
	return at
}

// setBlockLanguage changes a code block's language without touching its text.
func (d *document) setBlockLanguage(index int, language string) {
	if index < 0 || index >= len(d.blocks) || d.blocks[index].Kind != domain.NoteBlockCode {
		return
	}
	d.blocks[index].Language = domain.NoteLanguage(language)
}

// ensureTrailingCodeText keeps the editor's one visible invariant: a code block
// at the end of the note always has an empty text block under it, so Down can
// leave the code and writing can continue. Existing notes and undo snapshots may
// predate that rule, so every structural path calls this before it returns.
func (d *document) ensureTrailingCodeText() {
	if len(d.blocks) == 0 || d.blocks[len(d.blocks)-1].Kind != domain.NoteBlockCode {
		return
	}
	d.blocks = append(d.blocks, domain.NoteBlock{Kind: domain.NoteBlockText})
	d.lines = append(d.lines, "")
	value := strings.Join(d.lines, "\n")
	if d.editor.String() != value {
		selection := d.editor.Selection()
		caret := d.editor.Caret()
		d.editor = text.NewEditor(value)
		if selection.Start != selection.End {
			d.editor.SetSelection(selection)
		} else {
			d.editor.MoveTo(min(caret, utf8.RuneCountInString(value)), false)
		}
	}
	d.rebuildStarts()
}

// appendBlockAtEnd adds or focuses the empty text block under the last block.
func (d *document) appendBlockAtEnd() {
	last := len(d.blocks) - 1
	if last >= 0 && d.blocks[last].Kind == domain.NoteBlockText && strings.TrimSpace(d.lines[last]) == "" {
		d.editor.MoveTo(d.bytesToRune(d.blockStart(last)), false)
		return
	}
	d.appendText()
}

// appendText adds an empty text block under the last one and puts the caret in
// it.
func (d *document) appendText() {
	d.blocks = append(d.blocks, domain.NoteBlock{Kind: domain.NoteBlockText})
	d.lines = append(d.lines, "")
	d.rebuildEditor(blockOffset(d.lines, len(d.blocks)-1))
}

// openLine opens an empty text block under the cold block at index at.
func (d *document) openLine(at int) {
	follow := at + 1
	d.blocks = append(d.blocks, domain.NoteBlock{})
	copy(d.blocks[follow+1:], d.blocks[follow:])
	d.blocks[follow] = domain.NoteBlock{Kind: domain.NoteBlockText}
	d.lines = append(d.lines, "")
	copy(d.lines[follow+1:], d.lines[follow:])
	d.lines[follow] = ""
	d.rebuildEditor(blockOffset(d.lines, follow))
}

// moveTo places the caret at a byte offset.
func (d *document) moveTo(offset int, extend bool) { d.editor.MoveTo(d.bytesToRune(offset), extend) }

// insertText inserts at the caret.
func (d *document) insertText(value string) { d.editor.Insert(value) }

// replaceRange replaces a byte range.
func (d *document) replaceRange(start, end int, value string) {
	d.editor.ReplaceRange(text.Range{Start: d.bytesToRune(start), End: d.bytesToRune(end)}, value)
}

// setBlockText replaces one block's text and keeps the editor, the block and its
// range in step. It is for a structural gesture that rewrites a block in place,
// such as the dashes that become a rule.
func (d *document) setBlockText(index int, value string) {
	if index < 0 || index >= len(d.blocks) {
		return
	}
	start := d.blockStart(index)
	d.replaceRange(start, start+len(d.lines[index]), value)
	d.blocks[index].Text = value
	if takesMarks(d.blocks[index].Kind) {
		d.blocks[index].Links = domain.NoteLinks(value, d.blocks[index].Links)
		d.blocks[index].Strong = domain.NoteStrong(value, d.blocks[index].Strong)
	}
	d.lines[index] = value
	d.rebuildStarts()
	d.moveTo(start, false)
}

// position turns a byte offset into a block and an offset inside its text.
func (d *document) position(offset int) (int, int) {
	if len(d.blocks) == 0 {
		return 0, 0
	}
	block := blockAt(d.starts, offset)
	inBlock := offset - d.starts[block]
	return block, max(0, min(inBlock, len(d.lines[block])))
}

// blockAt finds the block whose range contains offset. A separator belongs to
// the block above it; the next block starts after the separator.
func blockAt(starts []int, offset int) int {
	block := 0
	for index := range starts {
		if offset >= starts[index] {
			block = index
		}
	}
	return block
}

// blockStart is the byte offset of a block's first character.
func (d *document) blockStart(block int) int {
	if block <= 0 || len(d.starts) == 0 {
		return 0
	}
	if block < len(d.starts) {
		return d.starts[block]
	}
	return len(d.editor.String())
}

// blockOffset is the byte offset where a block begins in lines.
func blockOffset(lines []string, block int) int {
	offset := 0
	for index := 0; index < block && index < len(lines); index++ {
		offset += len(lines[index]) + 1
	}
	return offset
}

// selectCodeBlock selects the code body only, not the note or the block head.
// Ctrl+A inside a code block is a copy of that snippet, not a copy of the whole
// document.
func (d *document) selectCodeBlock(index int) {
	if index < 0 || index >= len(d.blocks) || d.blocks[index].Kind != domain.NoteBlockCode {
		return
	}
	start := d.blockStart(index)
	end := start + len(d.lines[index])
	d.editor.SetSelection(text.Range{Start: d.bytesToRune(start), End: d.bytesToRune(end)})
}

// blockText is one block's source text, without the separator after it.
func (d *document) blockText(block int) string {
	if block < 0 || block >= len(d.lines) {
		return ""
	}
	return d.lines[block]
}

// rebuildEditor replaces the editor from the block texts and puts the caret at
// byte offset caret.
func (d *document) rebuildEditor(caret int) {
	value := strings.Join(d.lines, "\n")
	d.editor = text.NewEditor(value)
	d.editor.MoveTo(utf8.RuneCountInString(value[:max(0, min(caret, len(value)))]), false)
	d.rebuildStarts()
}

// bytesToRune converts a byte offset to the editor's rune offset.
func (d *document) bytesToRune(offset int) int {
	value := d.editor.String()
	return utf8.RuneCountInString(value[:max(0, min(offset, len(value)))])
}

// lineOffsets gives each block's byte offset inside a group of block texts
// joined by the newlines between them, which is how they sit in the editor.
func lineOffsets(lines []string) []int {
	offsets := make([]int, len(lines))
	offset := 0
	for index, line := range lines {
		offsets[index] = offset
		offset += len(line)
		if index < len(lines)-1 {
			offset++
		}
	}
	return offsets
}

// groupLength is the byte length of a group of blocks joined by newlines.
func groupLength(blocks []domain.NoteBlock, offsets []int) int {
	if len(blocks) == 0 {
		return 0
	}
	return offsets[len(blocks)-1] + len(blocks[len(blocks)-1].Text)
}

// remapLinks moves the links of the blocks an edit replaced onto the blocks that
// replaced them. oldStarts and newStarts are each group's byte offsets inside the
// replaced region, and start / oldEnd are the edit's span inside the old region.
// A link the edit did not touch keeps its text; one the edit cut keeps what
// survived on either side; one the edit took whole goes away with its text; a
// survivor that lands in another block becomes a link there.
func remapLinks(oldBlocks []domain.NoteBlock, oldStarts []int, newBlocks []domain.NoteBlock, newStarts []int, start, oldEnd int) {
	if len(newBlocks) == 0 {
		return
	}
	delta := groupLength(newBlocks, newStarts) - groupLength(oldBlocks, oldStarts)
	newEnd := oldEnd + delta
	for index := range newBlocks {
		newBlocks[index].Links = nil
	}
	for index, block := range oldBlocks {
		for _, link := range block.Links {
			a, b := oldStarts[index]+link.Start, oldStarts[index]+link.End
			switch {
			case a >= start && b <= oldEnd:
				// The edit took the anchor text itself.
				continue
			case b <= start:
			case a >= oldEnd:
				a, b = a+delta, b+delta
			default:
				a = max(0, min(a, start))
				b = max(newEnd, b+delta)
			}
			if b <= a {
				continue
			}
			for target := range newBlocks {
				from := newStarts[target]
				to := from + len(newBlocks[target].Text)
				left, right := max(a, from), min(b, to)
				if right <= left {
					continue
				}
				newBlocks[target].Links = append(newBlocks[target].Links,
					domain.NoteLink{Start: left - from, End: right - from, Target: link.Target})
			}
		}
	}
}

// remapStrong moves the bold runs of the blocks an edit replaced onto the blocks
// that replaced them, by the same rule as remapLinks: a run the edit did not touch
// keeps its text, one the edit cut keeps what survived on either side, one the
// edit took whole goes away with its text, and a survivor that lands in another
// block becomes that block's run. Typing inside a bold run keeps the new text
// bold; typing at a run's edge stays outside it, as it does with a link.
func remapStrong(oldBlocks []domain.NoteBlock, oldStarts []int, newBlocks []domain.NoteBlock, newStarts []int, start, oldEnd int) {
	if len(newBlocks) == 0 {
		return
	}
	delta := groupLength(newBlocks, newStarts) - groupLength(oldBlocks, oldStarts)
	newEnd := oldEnd + delta
	for index := range newBlocks {
		newBlocks[index].Strong = nil
	}
	for index, block := range oldBlocks {
		for _, span := range block.Strong {
			a, b := oldStarts[index]+span.Start, oldStarts[index]+span.End
			switch {
			case a >= start && b <= oldEnd:
				continue
			case b <= start:
			case a >= oldEnd:
				a, b = a+delta, b+delta
			default:
				a = max(0, min(a, start))
				b = max(newEnd, b+delta)
			}
			if b <= a {
				continue
			}
			for target := range newBlocks {
				from := newStarts[target]
				to := from + len(newBlocks[target].Text)
				left, right := max(a, from), min(b, to)
				if right <= left {
					continue
				}
				newBlocks[target].Strong = append(newBlocks[target].Strong,
					domain.NoteSpan{Start: left - from, End: right - from})
			}
		}
	}
}

// linkAt locates the link whose text contains the character at a document byte
// offset.
func (d *document) linkAt(offset int) (int, int, bool) {
	block, inBlock := d.position(offset)
	if block < 0 || block >= len(d.blocks) {
		return 0, 0, false
	}
	for index, link := range d.blocks[block].Links {
		if link.Start <= inBlock && inBlock < link.End {
			return block, index, true
		}
	}
	return 0, 0, false
}

// linkBetween locates the link that holds a selection whole, if there is one.
func (d *document) linkBetween(start, end int) (int, int, bool) {
	first, inStart := d.position(start)
	last, inEnd := d.position(end)
	if first < 0 || first != last || first >= len(d.blocks) {
		return 0, 0, false
	}
	for index, link := range d.blocks[first].Links {
		if link.Start <= inStart && inEnd <= link.End {
			return first, index, true
		}
	}
	return 0, 0, false
}

// setLink makes one block's [start, end) a link to target. A link the new text
// runs into gives up all of its text: the new link replaces it whole, and links
// that only touch it stay separate unless they name the same address, in which
// case the model joins them.
func (d *document) setLink(block, start, end int, target string) bool {
	if block < 0 || block >= len(d.blocks) || !takesMarks(d.blocks[block].Kind) {
		return false
	}
	one := d.blocks[block]
	start = max(0, min(start, len(one.Text)))
	end = max(start, min(end, len(one.Text)))
	if end <= start || strings.TrimSpace(one.Text[start:end]) == "" {
		return false
	}
	links := make([]domain.NoteLink, 0, len(one.Links)+1)
	for _, link := range one.Links {
		if link.End <= start || link.Start >= end {
			links = append(links, link)
		}
	}
	links = append(links, domain.NoteLink{Start: start, End: end, Target: target})
	one.Links = domain.NoteLinks(one.Text, links)
	d.blocks[block] = one
	return true
}

// toggleStrong turns bold on or off over one block's [start, end). A selection that
// is bold whole loses it; anything else gains it whole, so one press answers the
// question the key asks. The runs stay normalized: joined where they touch, and cut
// where the selection ends.
func (d *document) toggleStrong(block, start, end int) bool {
	if block < 0 || block >= len(d.blocks) || !takesMarks(d.blocks[block].Kind) {
		return false
	}
	one := d.blocks[block]
	start = max(0, min(start, len(one.Text)))
	end = max(start, min(end, len(one.Text)))
	if end <= start || strings.TrimSpace(one.Text[start:end]) == "" {
		return false
	}
	var spans []domain.NoteSpan
	if domain.NoteStrongBetween(one.Strong, start, end) {
		spans = cutStrong(one.Strong, start, end)
	} else {
		spans = append(append([]domain.NoteSpan(nil), one.Strong...), domain.NoteSpan{Start: start, End: end})
	}
	one.Strong = domain.NoteStrong(one.Text, spans)
	d.blocks[block] = one
	return true
}

// cutStrong removes [start, end) from a block's bold runs, keeping the parts of a
// run that reach past either end.
func cutStrong(spans []domain.NoteSpan, start, end int) []domain.NoteSpan {
	kept := make([]domain.NoteSpan, 0, len(spans)+1)
	for _, span := range spans {
		if span.End <= start || end <= span.Start {
			kept = append(kept, span)
			continue
		}
		if span.Start < start {
			kept = append(kept, domain.NoteSpan{Start: span.Start, End: start})
		}
		if end < span.End {
			kept = append(kept, domain.NoteSpan{Start: end, End: span.End})
		}
	}
	return kept
}

// setLinkTarget changes one link's address and leaves its text alone.
func (d *document) setLinkTarget(block, link int, target string) bool {
	if block < 0 || block >= len(d.blocks) || link < 0 || link >= len(d.blocks[block].Links) {
		return false
	}
	one := d.blocks[block]
	one.Links[link].Target = target
	one.Links = domain.NoteLinks(one.Text, one.Links)
	d.blocks[block] = one
	return true
}

// setLinkAnchor replaces one link's anchor text, keeping its address. A new
// anchor lets the links after it shift, and the selection lands on the whole
// link afterwards so the popup can show it again. An empty value removes the
// link with its text.
func (d *document) setLinkAnchor(block, link int, value string) bool {
	if block < 0 || block >= len(d.blocks) || link < 0 || link >= len(d.blocks[block].Links) {
		return false
	}
	one := d.blocks[block]
	old := one.Links[link]
	delta := len(value) - (old.End - old.Start)
	next := one.Text[:old.Start] + value + one.Text[old.End:]
	links := make([]domain.NoteLink, 0, len(one.Links))
	for index, current := range one.Links {
		switch {
		case index == link:
			if len(value) > 0 {
				current.Start, current.End = old.Start, old.Start+len(value)
				links = append(links, current)
			}
		case current.End <= old.Start:
			links = append(links, current)
		case current.Start >= old.End:
			current.Start += delta
			current.End += delta
			links = append(links, current)
		}
	}
	one.Text = next
	one.Links = domain.NoteLinks(next, links)
	d.blocks[block] = one
	d.lines[block] = next
	d.rebuildStarts()
	linkStart := d.blockStart(block) + old.Start
	d.rebuildEditor(linkStart)
	if len(value) > 0 {
		d.editor.SetSelection(text.Range{
			Start: d.bytesToRune(linkStart),
			End:   d.bytesToRune(linkStart + len(value)),
		})
	}
	return true
}

// deleteLink removes one link and the anchor text it held (剪切 and 删除).
func (d *document) deleteLink(block, link int) bool {
	return d.setLinkAnchor(block, link, "")
}

// removeLink removes one link and keeps its text (转换为文本).
func (d *document) removeLink(block, link int) bool {
	if block < 0 || block >= len(d.blocks) || link < 0 || link >= len(d.blocks[block].Links) {
		return false
	}
	one := d.blocks[block]
	links := make([]domain.NoteLink, 0, len(one.Links)-1)
	links = append(links, one.Links[:link]...)
	links = append(links, one.Links[link+1:]...)
	one.Links = links
	d.blocks[block] = one
	return true
}

// snapOutOfLinks moves a document byte offset out of a link's interior, to the
// end of the link it is nearer to: a link is one object to the caret, so the
// caret never rests inside one.
func (d *document) snapOutOfLinks(offset int) int {
	block, inBlock := d.position(offset)
	if block < 0 || block >= len(d.blocks) {
		return offset
	}
	for _, link := range d.blocks[block].Links {
		if link.Start < inBlock && inBlock < link.End {
			if inBlock-link.Start > link.End-inBlock {
				return d.blockStart(block) + link.End
			}
			return d.blockStart(block) + link.Start
		}
	}
	return offset
}

// selectRange selects a byte range of the document, as a link does after it is
// made or edited.
func (d *document) selectRange(start, end int) {
	if start > end {
		start, end = end, start
	}
	d.editor.SetSelection(text.Range{Start: d.bytesToRune(start), End: d.bytesToRune(end)})
}
