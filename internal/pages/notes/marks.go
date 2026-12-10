package notes

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/state"
	"transactions/internal/domain"
	"transactions/internal/icons"
)

// 行内格式在页面上的唯一落点。块上的标记（domain.NoteMark）在这里被切成行里的
// 片段：每一片按覆盖它的种类取样式、被量宽，链接还被画成带下划线的命中区。加一种
// 格式是 domain 一个种类常量 + 这里一行 markFormats + 一个键。
//
// A mark is a range of a block's words (domain.NoteMark). The domain owns what a kind
// does to a range; this file owns what it looks like: the style it paints in, the
// pointer it answers to, and the keys that toggle it.

// markFormat is what one kind of mark paints: the weight it lays on the words, the
// accent colour, the underline or the strike, and whether its words are a press
// target of their own.
type markFormat struct {
	// weight replaces the words' weight while the mark covers them.
	weight float32
	// accent paints the words in the accent colour.
	accent bool
	// underline draws the hairline under them.
	underline bool
	// strike draws a line through them, above the baseline.
	strike bool
	// open makes the words a press target of their own, as a link's are.
	open bool
}

// markFormats is every kind the page paints. A kind the domain knows and the page
// does not is painted plain rather than hidden: the words are still the words.
var markFormats = map[string]markFormat{
	domain.MarkBold:   {weight: gfx.WeightBold},
	domain.MarkStrike: {strike: true},
	domain.MarkLink:   {accent: true, underline: true, open: true},
}

// rowRun is one stretch of a painted row: where it starts in the row's bytes, the
// style it paints in, the open mark covering it (its index in the block's marks, -1
// when none), its decorations, and its box from the row's own left edge.
type rowRun struct {
	start, end int
	style      gfx.TextStyle
	mark       int // index in block.Marks of the link covering the stretch, -1 otherwise
	underline  bool
	strike     bool
	x, width   float32
}

// markCuts is where a range of a block's line changes style: its marks' edges,
// clamped to the range, plus the range's own ends. The cuts tile the range, so a
// stretch between two of them is covered by a mark whole or not at all.
func markCuts(marks []domain.NoteMark, from, to int) []int {
	cuts := make([]int, 0, 2+2*len(marks))
	cuts = append(cuts, 0, max(to-from, 0))
	for _, mark := range marks {
		start, end := max(mark.Start, from), min(mark.End, to)
		if end <= start {
			continue
		}
		cuts = append(cuts, start-from, end-from)
	}
	slices.Sort(cuts)
	return slices.Compact(cuts)
}

// rowRuns is a painted row's stretches, laid end to end: the row is cut where its
// marks start and stop, and each stretch paints with every format that covers it,
// measured in that style — a bold word is as wide as it paints.
func rowRuns(canvas *gfx.Canvas, theme *ui.Theme, block domain.NoteBlock, row bodyRow,
	rowText string, base gfx.TextStyle) []rowRun {
	runs := make([]rowRun, 0, 4)
	x := float32(0)
	cuts := markCuts(block.Marks, row.start, row.end)
	for index := 0; index+1 < len(cuts); index++ {
		from, to := cuts[index], min(cuts[index+1], len(rowText))
		if to <= from {
			continue
		}
		style, mark, underline, strike := base, -1, false, false
		for markIndex, one := range block.Marks {
			if one.Start > row.start+from || row.start+to > one.End {
				continue
			}
			format := markFormats[one.Kind]
			if format.weight != 0 {
				style.Weight = format.weight
			}
			if format.accent {
				style.Color = theme.Primary
			}
			if format.underline {
				underline = true
			}
			if format.strike {
				strike = true
			}
			if format.open {
				mark = markIndex
			}
		}
		width := canvas.TextWidthStyle(rowText[from:to], style)
		runs = append(runs, rowRun{start: from, end: to, style: style, mark: mark,
			underline: underline, strike: strike, x: x, width: width})
		x += width
	}
	return runs
}

// rowCaretX is where an offset inside a row paints its caret, in the row's own
// coordinates. An offset past the last stretch (an empty row) is the row's end.
func rowCaretX(canvas *gfx.Canvas, rowText string, runs []rowRun, offset int) float32 {
	for _, run := range runs {
		if offset > run.end {
			continue
		}
		inside := max(offset, run.start) - run.start
		return run.x + canvas.TextCaretStyle(rowText[run.start:run.end], run.style, inside)
	}
	if len(runs) == 0 {
		return 0
	}
	last := runs[len(runs)-1]
	return last.x + last.width
}

// rowOffsetAt turns a column inside a row into a byte offset in the row, measuring
// each stretch with its own style so a caret lands where the words paint.
func rowOffsetAt(canvas *gfx.Canvas, rowText string, runs []rowRun, x float32) int {
	if len(runs) == 0 {
		return 0
	}
	for _, run := range runs {
		if x >= run.x+run.width && run.end < len(rowText) {
			continue
		}
		inside := canvas.TextOffsetAtStyle(rowText[run.start:run.end], run.style, x-run.x)
		return run.start + inside
	}
	return len(rowText)
}

// rowSelection is the painted boxes of one selection inside a row, each measured
// for the stretch it covers, in the row's own coordinates.
func rowSelection(canvas *gfx.Canvas, rowText string, runs []rowRun, start, end int) []gfx.TextSpan {
	spans := make([]gfx.TextSpan, 0, len(runs))
	for _, run := range runs {
		from := max(start, run.start)
		to := min(end, run.end)
		if to <= from {
			continue
		}
		for _, span := range canvas.TextSelectionStyle(nil, rowText[run.start:run.end], run.style,
			from-run.start, to-run.start) {
			spans = append(spans, gfx.TextSpan{X: run.x + span.X, Width: span.Width})
		}
	}
	return spans
}

// wrapRuns breaks a line into rows across its marks: the framework's own WrapRow
// does the breaking, one stretch at a time and in the width that is left on the
// row, so a bold word that does not fit breaks where a plain one would. A line with
// no marks is one WrapRow walk, exactly as before marks existed.
func wrapRuns(canvas *gfx.Canvas, line string, block domain.NoteBlock, base gfx.TextStyle, width float32) [][2]int {
	if line == "" {
		return [][2]int{{0, 0}}
	}
	cuts := markCuts(block.Marks, 0, len(line))
	rows := make([][2]int, 0, 4)
	for from := 0; from < len(line); {
		to := from
		left := width
		for index := 0; index+1 < len(cuts); index++ {
			if cuts[index+1] <= to {
				continue
			}
			start := max(to, cuts[index])
			if start >= len(line) {
				break
			}
			style := base
			for _, mark := range block.Marks {
				if mark.Start > cuts[index] || cuts[index+1] > mark.End {
					continue
				}
				if weight := markFormats[mark.Kind].weight; weight != 0 {
					style.Weight = weight
				}
			}
			segment := line[start:min(cuts[index+1], len(line))]
			row, next := canvas.WrapRow(segment, 0, style.Size, style.Weight, left)
			if next < 0 {
				// The stretch fits on this row; the next one starts where it ends.
				left -= canvas.TextWidthStyle(segment, style)
				to = start + len(segment)
				if left <= 0 {
					break
				}
				continue
			}
			to = start + row.End
			break
		}
		if to <= from {
			// A column narrower than one character: take one rune so the walk ends.
			_, size := utf8.DecodeRuneInString(line[from:])
			to = from + max(size, 1)
		}
		rows = append(rows, [2]int{from, to})
		from = to
	}
	return rows
}

// marksKey is a block's marks that change the words' width, as a comparable
// signature: a new run can move where the rows break, so a cached wrapping is only
// good while they match.
func marksKey(block domain.NoteBlock) string {
	var key strings.Builder
	for _, mark := range block.Marks {
		if markFormats[mark.Kind].weight == 0 {
			continue
		}
		key.WriteString(strconv.Itoa(mark.Start))
		key.WriteByte('-')
		key.WriteString(strconv.Itoa(mark.End))
		key.WriteByte(',')
	}
	return key.String()
}

// canMark reports whether the mark keys have work to do: a non-empty selection of
// real words in one block that can carry a mark.
func (m *Model) canMark() bool {
	block, start, end, ok := m.selectionSpan()
	if !ok {
		return false
	}
	return strings.TrimSpace(m.draft.blocks()[block].Text[start:end]) != ""
}

// selectionMarked reports whether the selection carries that kind whole, which is
// what the key wears while it is on: pressing then takes the mark away.
func (m *Model) selectionMarked(kind string) bool {
	block, start, end, ok := m.selectionSpan()
	if !ok {
		return false
	}
	return domain.NoteMarkCovered(m.draft.blocks()[block].Marks, kind, start, end)
}

// toggleMark is the action of every switch kind's keys — the band's B, the title
// bar's copy, the selection bar's: one selection of one block gains the mark whole,
// or loses the one it had whole. It is a meta edit, so the note is saved and the undo
// step is the same one the type keys make — no text moves, so nothing about the caret
// changes.
func (m *Model) toggleMark(kind string) {
	block, start, end, ok := m.selectionSpan()
	if !ok || !m.canMark() {
		return
	}
	m.metaEdit(func() {
		m.draft.document.toggleMark(block, kind, start, end)
	})
}

// keyButton is one 28px icon key of the band: the mark at size, the pointer wash,
// the focus ring, the tooltip, and the chosen fill while it is on. A key with
// nothing to do is disabled: its mark takes the secondary ink, so it reads as
// present but unavailable instead of vanishing into the surface.
func (m *Model) keyButton(c ui.C, label string, icon gfx.Icon, size float32, on, enabled bool, action func()) {
	theme := c.Theme()
	button := ui.ButtonBase(c, label).Size(bandControlHeight, bandControlHeight).
		Radius(theme.Metrics.RadiusControl).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Pressed(ui.Look{}.Background(state.Pressed(*theme))).
		Focus(ui.Look{}.Ring(2, theme.Ring)).
		Tooltip(label).Shrink(0).Disabled(!enabled)
	if on && enabled {
		button = button.Background(theme.Accent).
			Hover(ui.Look{}.Background(theme.Accent.Over(theme.Hover))).
			Pressed(ui.Look{}.Background(theme.Accent.Over(state.Pressed(*theme))))
	}
	button.Children(func() {
		// The recipe dims what it paints itself, not a mark the page hands it, so a
		// key with nothing to do says it with the secondary ink — at full strength,
		// so the glyph reads as unavailable instead of washing out to near-white.
		mark := ui.Icon(c, icon).Size(size, size)
		if !enabled {
			mark = mark.Color(theme.MutedForeground)
		}
	})
	if button.Clicked() {
		action()
	}
}

// boldKey is the 加粗 key: the band keeps it after the heading dropdown, and the
// selection bar carries it over the words. Both are one action on one kind.
func (m *Model) boldKey(c ui.C) {
	m.keyButton(c, "加粗", icons.Bold, bandMarkSize,
		m.selectionMarked(domain.MarkBold), m.canMark(), func() { m.toggleMark(domain.MarkBold) })
}

// strikeKey is the 删除线 key: 加粗's neighbour on both surfaces, the same action on
// the kind that draws a line through the words.
func (m *Model) strikeKey(c ui.C) {
	m.keyButton(c, "删除线", icons.Strikethrough, bandMarkSize,
		m.selectionMarked(domain.MarkStrike), m.canMark(), func() { m.toggleMark(domain.MarkStrike) })
}

// strikeRise is how far above the baseline the strike line crosses the letters: about
// a third of the font size, the middle of a line's body — a little higher than the
// Latin x-height's centre, where CJK words carry their own centre. A whole pixel keeps
// the hairline crisp at every size the body paints.
func strikeRise(size float32) float32 {
	return float32(math.Round(float64(size) * 0.35))
}
