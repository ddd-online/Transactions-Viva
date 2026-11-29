package notes

import (
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/typography"
	"transactions/internal/domain"
)

// The list blocks: one block is one item, and the bullet or number is only its
// picture. A run of same-kind blocks is one list. An ordered item's number is
// not part of the block — domain.NoteListNumbers derives it from the run around
// it — so inserting, deleting or dragging an item renumbers the list.
const (
	// listIndentStep is the room one level takes. The marker of a level sits in
	// its own step, and the item's text starts one step in from the text column,
	// so the first level steps in from prose by the same amount.
	listIndentStep float32 = 24
	// listMarkerGap is the air between a marker's right edge and the text.
	listMarkerGap float32 = 8
	// listDotSize is the diameter of an unordered item's bullet. It is drawn,
	// not typeset: the glyph "•" at body size is a period's worth of ink sitting
	// on the baseline — four pixels that read as a speck rather than a mark — and
	// its weight and bearings change with whichever face the system picked.
	listDotSize float32 = 5
)

// listTextInset is how far an item's text starts from the text column: its
// level's step plus its own text step.
func listTextInset(block domain.NoteBlock) float32 {
	if !isListKind(block.Kind) {
		return 0
	}
	return float32(domain.NoteListDepth(block.Depth)+1) * listIndentStep
}

// listMarkerRight is where a marker's right edge lands, measured from the text
// column: at the end of the level's step, less the gap to the text.
func listMarkerRight(block domain.NoteBlock) float32 {
	return listTextInset(block) - listMarkerGap
}

// listBlockAtCaret reports the list block holding the caret and the caret's
// offset inside its text.
func (m *Model) listBlockAtCaret() (int, int, bool) {
	if m.draft.document.editor == nil {
		return 0, 0, false
	}
	offset := m.draft.document.editor.ByteOffset(m.draft.document.editor.Caret())
	block, inBlock := m.draft.document.position(offset)
	if block < 0 || block >= len(m.draft.document.blocks) || !isListKind(m.draft.document.blocks[block].Kind) {
		return 0, 0, false
	}
	return block, inBlock, true
}

// listMarks turns the marks a person types at the start of a prose line into a
// list: "- " is an unordered item and "1. " an ordered one. The marks leave the
// text and the space is the trigger, so writing 中文 does not need a menu. Only a
// line that is exactly the mark converts; ordinary prose that happens to start
// with a dash or a number is never rewritten.
func (m *Model) listMarks(typed string) bool {
	if typed != " " || m.selected == "" {
		return false
	}
	offset := m.draft.document.editor.ByteOffset(m.draft.document.editor.Caret())
	block, inBlock := m.draft.document.position(offset)
	if block < 0 || block >= len(m.draft.document.blocks) ||
		m.draft.document.blocks[block].Kind != domain.NoteBlockText {
		return false
	}
	line := m.draft.document.blockText(block)
	if inBlock != len(line) {
		return false
	}
	kind := ""
	switch line {
	case "-":
		kind = domain.NoteBlockBullet
	case "1.":
		kind = domain.NoteBlockOrdered
	default:
		return false
	}
	m.draft.step()
	m.draft.document.setBlockText(block, "")
	m.draft.document.setKind(block, kind, 0)
	m.bodyLayout = bodyLayout{}
	m.selectedImage = -1
	m.edited()
	return true
}

// listEnter answers Enter on an empty item: the item steps out one level, and a
// top-level item turns back into prose. An item with words keeps the ordinary
// split (one newline, one new item at the same level), which document.applyText
// handles for every list.
func (m *Model) listEnter() bool {
	block, _, ok := m.listBlockAtCaret()
	if !ok || strings.TrimSpace(m.draft.document.blockText(block)) != "" {
		return false
	}
	selection := m.draft.document.editor.Selection()
	if selection.Start != selection.End {
		return false
	}
	return m.listExit(block)
}

// listBackspace answers Backspace at the start of an item: step out one level,
// and from the top level turn the item back into prose with its words kept. A
// second Backspace then merges into the block above, as prose does.
func (m *Model) listBackspace() bool {
	block, inBlock, ok := m.listBlockAtCaret()
	if !ok || inBlock != 0 {
		return false
	}
	selection := m.draft.document.editor.Selection()
	if selection.Start != selection.End {
		return false
	}
	return m.listExit(block)
}

// listExit moves an item out of the list by one step, or back to prose when it
// is already at the top level. The text stays where it is.
func (m *Model) listExit(block int) bool {
	if block < 0 || block >= len(m.draft.document.blocks) || !isListKind(m.draft.document.blocks[block].Kind) {
		return false
	}
	depth := domain.NoteListDepth(m.draft.document.blocks[block].Depth)
	m.draft.step()
	if depth > domain.NoteListMinDepth {
		m.draft.document.setBlockDepth(block, depth-1)
	} else {
		m.draft.document.setKind(block, domain.NoteBlockText, 0)
	}
	m.bodyLayout = bodyLayout{}
	m.selectedImage = -1
	m.edited()
	return true
}

// listIndent answers Tab and Shift+Tab in a list item: one level deeper or one
// level shallower, within 0–2. The key is consumed even at an end of the ladder
// so it never moves the keyboard out of the note.
func (m *Model) listIndent(block int, outdent bool) {
	if block < 0 || block >= len(m.draft.document.blocks) || !isListKind(m.draft.document.blocks[block].Kind) {
		return
	}
	depth := domain.NoteListDepth(m.draft.document.blocks[block].Depth)
	next := depth + 1
	if outdent {
		next = depth - 1
	}
	if next == depth {
		return
	}
	m.draft.step()
	m.draft.document.setBlockDepth(block, next)
	m.bodyLayout = bodyLayout{}
	m.edited()
}

// paintListMarkers paints the bullet or number of each item on the first row of
// the block, in the step left of the text. A wrapped row keeps no marker: the
// item is one line of prose that hangs under its first one. Both marks end on
// the same right edge, so a bullet and a number at the same level line up.
func (m *Model) paintListMarkers(canvas *gfx.Canvas, theme *ui.Theme, column, offsetY float32) {
	style := gfx.TextStyle{Size: typography.SizeBody, Weight: gfx.WeightRegular, Color: theme.MutedForeground}
	for index := range m.bodyLayout.rows {
		row := m.bodyLayout.rows[index]
		if row.start != 0 || row.block >= len(m.draft.document.blocks) {
			continue
		}
		block := m.draft.document.blocks[row.block]
		if !isListKind(block.Kind) {
			continue
		}
		y := offsetY + row.y
		right := column + listMarkerRight(block)
		if block.Kind == domain.NoteBlockBullet {
			// The disc sits on the first line's optical centre, not on its
			// baseline: body text here is mostly Chinese, whose glyphs are centred
			// in the line box, so a baseline bullet reads low.
			canvas.Rounded(gfx.Rect{
				X: right - listDotSize, Y: y + (row.height-listDotSize)/2,
				Width: listDotSize, Height: listDotSize,
			}, listDotSize/2, theme.MutedForeground)
			continue
		}
		number := 0
		if row.block < len(m.bodyLayout.listNumbers) {
			number = m.bodyLayout.listNumbers[row.block]
		}
		if number <= 0 {
			continue
		}
		label := strconv.Itoa(number) + "."
		width := canvas.TextCaretStyle(label, style, len(label))
		x := right - width
		if x < column-6 {
			x = column - 6
		}
		canvas.Label(label, gfx.Rect{X: x, Y: y, Width: right - x, Height: row.height}, style)
	}
}
