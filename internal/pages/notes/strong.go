package notes

import (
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

// 加粗是块文字上的行内格式。块的字仍是一行文本，加粗是这行上的字节区间
// （domain.NoteSpan），和链接同住在块上；这个文件把那些区间变成排版、绘制与指针
// 都需要的东西：一段文字会被切成几段「同样样式」的片段，宽度按片段自己的字重量，
// 片段之间的边界也就是绘制、选区、光标和命中的边界。
//
// Bold is a run of a block's words, held as byte ranges beside the links. A row is
// painted as stretches that each carry one style, measured with that style's own
// weight: mixing weights on one row is why a row cannot be measured as a whole.

// styleRun is one stretch of a block's line that paints with one style: a bold
// run, a link, a stretch that is neither, and the joins between them. The runs
// tile the whole line in order.
type styleRun struct {
	start, end int
	bold       bool
	link       int // index into the block's Links, -1 when the stretch is no link
}

// inlineRuns cuts a block's line into the stretches its marks make. A block with
// no marks is one run, which is the ordinary paragraph.
func inlineRuns(block domain.NoteBlock) []styleRun {
	line := block.Text
	if len(block.Strong) == 0 && len(block.Links) == 0 {
		return []styleRun{{start: 0, end: len(line), link: -1}}
	}
	cuts := make([]int, 0, 2+2*len(block.Strong)+2*len(block.Links))
	cuts = append(cuts, 0, len(line))
	for _, span := range block.Strong {
		cuts = append(cuts, clampByte(span.Start, line), clampByte(span.End, line))
	}
	for _, link := range block.Links {
		cuts = append(cuts, clampByte(link.Start, line), clampByte(link.End, line))
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)
	runs := make([]styleRun, 0, len(cuts))
	for index := 0; index+1 < len(cuts); index++ {
		start, end := cuts[index], cuts[index+1]
		if end <= start {
			continue
		}
		run := styleRun{start: start, end: end, link: -1}
		for _, span := range block.Strong {
			if span.Start <= start && end <= span.End {
				run.bold = true
				break
			}
		}
		for linkIndex, link := range block.Links {
			if link.Start <= start && end <= link.End {
				run.link = linkIndex
				break
			}
		}
		runs = append(runs, run)
	}
	return runs
}

// rowRun is one stretch of a painted row: where it starts in the row's bytes, the
// style it paints in, and its box from the row's own left edge.
type rowRun struct {
	start, end int
	style      gfx.TextStyle
	link       int // index into the block's Links, -1 when the stretch is no link
	x, width   float32
}

// rowRuns is a painted row's stretches, laid end to end: the inline runs clamped
// to the row, each in the style the row's block calls for, with its width measured
// by that style. A link takes the accent colour; a bold stretch the bold weight.
func rowRuns(canvas *gfx.Canvas, theme *ui.Theme, block domain.NoteBlock, row bodyRow,
	rowText string, base gfx.TextStyle) []rowRun {
	runs := make([]rowRun, 0, 4)
	x := float32(0)
	for _, run := range inlineRuns(block) {
		from := max(run.start, row.start) - row.start
		to := min(run.end, row.end) - row.start
		from = max(from, 0)
		to = min(to, len(rowText))
		if to <= from {
			continue
		}
		style := base
		if run.bold {
			style.Weight = gfx.WeightBold
		}
		if run.link >= 0 {
			style.Color = theme.Primary
		}
		width := canvas.TextWidthStyle(rowText[from:to], style)
		runs = append(runs, rowRun{start: from, end: to, style: style, link: run.link, x: x, width: width})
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
// each stretch with its own weight so a caret lands where the words paint.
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

// wrapRuns breaks a line into rows across its stretches: the framework's own
// WrapRow does the breaking, one stretch at a time and in the width that is left on
// the row, so a bold word that does not fit breaks where a plain one would. A line
// with no marks is one WrapRow walk, exactly as before bold existed.
func wrapRuns(canvas *gfx.Canvas, line string, runs []styleRun, base gfx.TextStyle, width float32) [][2]int {
	if line == "" {
		return [][2]int{{0, 0}}
	}
	rows := make([][2]int, 0, 4)
	for from := 0; from < len(line); {
		to := from
		left := width
		for _, run := range runs {
			if run.end <= to {
				continue
			}
			start := max(to, run.start)
			if start >= len(line) {
				break
			}
			style := base
			if run.bold {
				style.Weight = gfx.WeightBold
			}
			segment := line[start:min(run.end, len(line))]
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

// strongKey is a block's bold runs as a comparable signature: the layout's cache
// keeps one wrapping per line, and a new run can change where its rows break.
func strongKey(block domain.NoteBlock) string {
	if len(block.Strong) == 0 {
		return ""
	}
	var key strings.Builder
	for _, span := range block.Strong {
		key.WriteString(strconv.Itoa(span.Start))
		key.WriteByte('-')
		key.WriteString(strconv.Itoa(span.End))
		key.WriteByte(',')
	}
	return key.String()
}

// clampByte keeps a mark's offset inside the text it points at.
func clampByte(offset int, line string) int {
	return max(0, min(offset, len(line)))
}

// canMarkBold reports whether the 加粗 keys have work to do: a non-empty selection
// of real words in one block that can carry a mark.
func (m *Model) canMarkBold() bool {
	block, start, end, ok := m.selectionSpan()
	if !ok {
		return false
	}
	return strings.TrimSpace(m.draft.blocks()[block].Text[start:end]) != ""
}

// selectionBold reports whether the selection is already bold whole, which is what
// the keys wear while they are on: pressing then takes the bold away.
func (m *Model) selectionBold() bool {
	block, start, end, ok := m.selectionSpan()
	if !ok {
		return false
	}
	return domain.NoteStrongBetween(m.draft.blocks()[block].Strong, start, end)
}

// toggleBold is the 加粗 action of the title bar, the band and the selection bar:
// one selection of one block becomes bold whole, or loses the bold it had whole. It
// is a meta edit, so the note is saved and the undo step is the same one the type
// keys make — no text moves, so nothing about the caret changes.
func (m *Model) toggleBold() {
	block, start, end, ok := m.selectionSpan()
	if !ok || !m.canMarkBold() {
		return
	}
	m.metaEdit(func() {
		m.draft.document.toggleStrong(block, start, end)
	})
}

// markKey is one 28px icon key of the title bar and the band: the mark at size,
// the pointer wash, the focus ring, the tooltip, and the chosen fill while it is
// on. A key with nothing to do is disabled, and dims its mark the way a disabled
// control dims what it paints itself.
func (m *Model) markKey(c ui.C, label string, icon gfx.Icon, size float32, on, enabled bool, action func()) {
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
		mark := ui.Icon(c, icon).Size(size, size)
		if !enabled {
			mark.Opacity(0.5)
		}
	})
	if button.Clicked() {
		action()
	}
}

// boldKey is the 加粗 key of the title bar: the one inline command the screen keeps
// in sight while the selection bar is not hovering over the words.
func (m *Model) boldKey(c ui.C) {
	enabled := m.canMarkBold()
	m.markKey(c, "加粗", icons.Bold, bandMarkSize, m.selectionBold(), enabled, m.toggleBold)
}
