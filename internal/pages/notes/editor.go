package notes

import (
	"math"
	"strings"
	"time"

	vivacomponents "github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/window"

	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
)

// The body editor. The platform's text service owns input; this file owns the
// block model, the layout that gives headings their size, the painting and the
// block semantics (Enter splits, Backspace merges, pictures hold no caret).
//
// The text lives in doc as the blocks joined by '\n'; blocks mirrors the lines
// one for one, so a structural edit is one text edit plus one block-list edit.
// Undo is a stack of whole-document snapshots, so it restores both together.

const (
	// pageA4Width is A4's width at 96 dpi — 210 mm — the page 笔记设置's A4 mode
	// writes on. The page is centred and never wider than the pane, so a narrow
	// window shrinks it instead of scrolling it.
	pageA4Width float32 = 794
	// pageMargin is the least room the page leaves on each side of the pane: the
	// block's grip and a heading's level mark live there, so a page that filled
	// the pane would put the block's own handle outside it. The title row keeps
	// the same margin with its two spacers.
	pageMargin = gripGap + gripSize + headingMarkGap + headingMarkSize
	// bodyTopInset is the gap between the band and the first block.
	bodyTopInset float32 = 14
	// bodyBottomSpace is the empty strip under the last block that a click
	// turns into a new block.
	bodyBottomSpace float32 = 140
	// blockGap separates two blocks: it is what a paragraph gets from the one
	// beside it, so prose reads as paragraphs and not as one run of lines.
	blockGap float32 = 8
	// imageGap separates a picture from its neighbours.
	imageGap float32 = 10
	// dividerHeight is the band a rule takes: the line sits in the middle of it,
	// with the air a section break needs above and below.
	dividerHeight float32 = 24
	// historyLimit is how many undo snapshots one note keeps while it is open.
	historyLimit = 200
	// historyGroup is how long consecutive keystrokes share one snapshot.
	historyGroup = time.Second

	// codeFontSize is the code body's size. A code block keeps the reading step
	// but switches to the monospace face, so indentation and columns line up.
	codeFontSize float32 = 14
	// codeHeaderHeight is the block head above the code; codePadX and codePadY
	// are the air between the code and its surface.
	codeHeaderHeight float32 = 32
	codePadX         float32 = 12
	codePadY         float32 = 10
	// codeChipPadX is the air inside a code head control — the language chip and
	// the format and copy rows: the words sit the same distance from either edge.
	codeChipPadX float32 = 6
	// codeChipHeight is that control's box in the head.
	codeChipHeight float32 = 22
	// codeChevronSize is the language chip's dropdown mark, and codeChevronGap the
	// space between the label and it.
	codeChevronSize float32 = 12
	codeChevronGap  float32 = 4
)

// bodyRow is one painted row of one block.
type bodyRow struct {
	block      int
	start, end int     // byte offsets inside the block's line
	y          float32 // top, from the start of the body content
	height     float32
}

// bodyLayout is the laid-out body at one width.
type bodyLayout struct {
	width float32
	value string
	rows  []bodyRow
	tops  []float32 // top of each block, from the start of the content
	// extent is one entry per block: where its first row is and how tall the
	// block paints. The paint asks for it per block, so a long note is not
	// scanned once per line (see blockDrops).
	extent []blockExtent
	height float32 // of the content, before the bottom space
	column float32 // x of the text column inside the pane
	// listNumbers is the number an ordered item shows on screen; zero for every
	// block that is not an ordered item. It is derived from the blocks around
	// it, never stored (see domain.NoteListNumbers).
	listNumbers []int
}

// lineWrap is one line's row breaks, and the face and width they were measured
// in. The width is part of the key because a list item wraps at its own indent.
type lineWrap struct {
	text   string
	size   float32
	weight float32
	width  float32
	// marks is the block's weight-changing marks as a key: a new run can move where
	// the rows break, so a cached wrapping is only good while it matches.
	marks string
	spans [][2]int
}

// blockExtent is one block's painted box, in the body's own coordinates.
type blockExtent struct {
	top       float32 // the first row's y
	rowHeight float32 // the first row's line box, which the grip centres on
	height    float32 // the block's whole height
}

// snapshot is one undo step: the text, the block attributes beside it and the
// selection to restore.
type snapshot struct {
	text   string
	blocks []domain.NoteBlock
	sel    text.Range
}

// bodyCommand is one command of a block menu: what it turns the block into, what
// it inserts, where it moves it, or that it deletes it, with the icon and the
// chord both menus show for it. The chord is declared where the action is (see
// blockShortcuts), so the hint on the row is the shortcut that works, not a
// label of one.
type bodyCommand struct {
	label string
	kind  string
	level int
	// move is -1 for one block toward the top and +1 for one toward the bottom;
	// zero means the command is a kind, insertion or removal instead.
	move int
	icon gfx.Icon
	// modifiers zero means the command has no chord of its own; hint is then what
	// the row shows at its trailing edge — the marks that are the command, as the
	// "---" that makes a divider is, or nothing at all.
	modifiers gfx.Modifiers
	key       string
	hint      string
}

// bodyCommands are the command menu's entries, in order: the block kinds a line can
// become, then the picture.
var bodyCommands = []bodyCommand{
	{label: "正文", kind: domain.NoteBlockText, icon: icons.Type,
		modifiers: ui.Primary | ui.Alt, key: "0"},
	{label: "标题 1", kind: domain.NoteBlockHeading, level: 1, icon: icons.Heading1,
		modifiers: ui.Primary | ui.Alt, key: "1"},
	{label: "标题 2", kind: domain.NoteBlockHeading, level: 2, icon: icons.Heading2,
		modifiers: ui.Primary | ui.Alt, key: "2"},
	{label: "标题 3", kind: domain.NoteBlockHeading, level: 3, icon: icons.Heading3,
		modifiers: ui.Primary | ui.Alt, key: "3"},
	{label: "标题 4", kind: domain.NoteBlockHeading, level: 4, icon: icons.Heading4,
		modifiers: ui.Primary | ui.Alt, key: "4"},
	{label: "标题 5", kind: domain.NoteBlockHeading, level: 5, icon: icons.Heading5,
		modifiers: ui.Primary | ui.Alt, key: "5"},
	{label: "无序列表", kind: domain.NoteBlockBullet, icon: icons.List,
		modifiers: ui.Primary | ui.Alt, key: "l"},
	{label: "有序列表", kind: domain.NoteBlockOrdered, icon: icons.ListOrdered,
		modifiers: ui.Primary | ui.Alt, key: "o"},
	{label: "代码块", kind: domain.NoteBlockCode, icon: icons.Code,
		modifiers: ui.Primary | ui.Alt, key: "c"},
	{label: "图片", kind: domain.NoteBlockImage, icon: icons.Image,
		modifiers: ui.Primary | ui.Alt, key: "i"},
	{label: "分隔线", kind: domain.NoteBlockDivider, icon: icons.Minus, hint: "---"},
}

// slashState is the "/" command menu: it is open at a point of the body, for the
// block it will turn into the command the user chooses. The menu itself is a
// Viva context menu, so its keys, its rows and its closing are the framework's.
type slashState struct {
	open  bool
	block int
	at    gfx.Point
	// focus asks the paint that opens the menu to put the keyboard in its first
	// row, so typing and Enter belong to the menu rather than the note.
	focus bool
}

// bodyView declares the scrollable document: the title row, then the body — its
// column of blocks, the text control and the grip of the block it shows — and
// the command menu that hangs off the text. A menu is the framework's, so its
// panel, rows, hover, clicks and keys are the app's everywhere else too.
func (m *Model) bodyView() {
	if m.selected == "" {
		m.area = nil
		return
	}
	// The note owns its offset: the wheel (Scroll), the caret and a drag on the
	// bar write it, and the area places the blocks at it in this same paint. The
	// caret can only be brought into view once the blocks are laid out, so the
	// body is laid out here first, at the width it had; PlaceWidth lays it out
	// again at the width the pane of this paint gets, and the cache makes that a
	// lookup when the width did not change.
	if area := m.area; area != nil {
		if area.Dragging() {
			m.scroll = area.Offset
		}
		if m.canvas != nil && m.bodyPane.Width > 0 {
			width, _ := m.bodyColumn(m.bodyPane.Width)
			m.layoutBody(m.canvas, width, m.theme)
			m.followCaret(area)
		}
	}
	m.column.m, m.column.block = m, m.litBlock()
	m.gripID = gfx.ID{}
	m.gripHover = -1
	var body ui.Box
	// The note is a document taller than its pane: the area clips it at the
	// offset the note gives, draws its scrollbar and hands the wheel back to the
	// page. Its name carries the note, so another note opens at its first line
	// rather than where the last one was left.
	ui.Key("note-body-" + m.selected)
	area := ui.ScrollAt(m.scroll).Grow(1).FillWidth().Scrollbars().ScrollbarLabels("笔记滚动条", "")
	m.area = area.ScrollState()
	area.Children(func() {
		m.titleRow()
		ui.CustomLayout(&m.column).FillWidth().Children(func() {
			body = ui.Control("笔记正文", &m.bodyInput).Draw(m.bodyDraw)
			if m.column.block >= 0 {
				m.blockGrip(m.column.block)
				m.headingMark(m.column.block)
			}
		})
	})
	m.gripBlock = m.column.block
	m.slashMenu(body)
	m.imageContextMenu(body)
	m.codeLanguageMenu(body)
	m.markBar()
	m.linkPopup()
	m.settleLinkEditor()
}

// headingStep is the type of one heading level: its size and weight, and the
// space the heading takes above itself.
//
// The five levels sit on the application's own steps — 24, 20, 16, 14 and 12 —
// so a note never shows a size the rest of the application does not have. The
// last two share the body and the caption step and are told apart by weight,
// which is how a document's deeper headings stand: a markdown H4 is a bold body
// line, not a size between two steps. Weight is Bold at every level because
// Chinese has no real semibold — 500 and 600 resolve to the regular face — so a
// level is carried by size, then by the space above it.
type headingStep struct {
	size, space float32
	weight      float32
}

// headingSteps is the ladder, one entry per level the block menu offers.
var headingSteps = [5]headingStep{
	{size: typography.SizeMetric, space: 24, weight: gfx.WeightBold},
	{size: typography.SizeTitle, space: 20, weight: gfx.WeightBold},
	{size: typography.SizeSection, space: 16, weight: gfx.WeightBold},
	{size: typography.SizeBody, space: 12, weight: gfx.WeightBold},
	{size: typography.SizeCaption, space: 10, weight: gfx.WeightBold},
}

// headingOf is the step of a block's heading level, clamped to the five levels.
func headingOf(block domain.NoteBlock) headingStep {
	return headingSteps[domain.NoteHeadingLevel(block.Level)-1]
}

// style is the text style of one block.
func (m *Model) style(theme *ui.Theme, block domain.NoteBlock) gfx.TextStyle {
	if block.Kind == domain.NoteBlockHeading {
		step := headingOf(block)
		return gfx.TextStyle{Size: step.size, Weight: step.weight, Color: theme.Foreground}
	}
	if block.Kind == domain.NoteBlockCode {
		return gfx.TextStyle{Size: codeFontSize, Weight: gfx.WeightRegular, Mono: true, Color: theme.Foreground}
	}
	return gfx.TextStyle{Size: typography.SizeBody, Weight: gfx.WeightRegular, Color: theme.Foreground}
}

// takesText reports whether a block kind holds words: text, a heading, a list
// item, or the code inside a code block. A picture and a rule own a line of the
// document but not its letters, so the caret never stops on them.
func takesText(kind string) bool {
	return kind == domain.NoteBlockText || kind == domain.NoteBlockHeading ||
		kind == domain.NoteBlockCode || isListKind(kind)
}

// lineHeight is the row height of a line of type at size: Viva's own leading,
// seven pixels over the size, which every box in the application inherits (12 →
// 19, 14 → 21, 16 → 23, 20 → 27, 24 → 31). The body's rows are the one place
// that has to compute it, because they are painted on the canvas instead of laid
// out by a box; every other page leaves its leading to the framework.
func lineHeight(size float32) float32 { return size + 7 }

// buildOutline rebuilds the derived outline from the draft's current blocks:
// every heading, H1 through H5, with words, in document order. A blank heading
// has no name to read in the rail, so it stays out until it is named.
func (m *Model) buildOutline() {
	m.outline = m.outline[:0]
	for index := range m.draft.blocks() {
		block := m.draft.blocks()[index]
		if block.Kind != domain.NoteBlockHeading || block.Level < 1 || block.Level > 5 {
			continue
		}
		text := strings.TrimSpace(block.Text)
		if text == "" {
			continue
		}
		m.outline = append(m.outline, outlineItem{block: index, level: block.Level, text: text})
	}
	if m.outlineActive >= len(m.outline) {
		m.outlineActive = -1
	}
}

// layoutBody lays the blocks out at width, rebuilding only when the text or the
// width changed.
func (m *Model) layoutBody(canvas *gfx.Canvas, width float32, theme *ui.Theme) {
	value := m.draft.editor().String()
	if m.bodyLayout.value == value && m.bodyLayout.width == width {
		return
	}
	m.draft.document.sync()
	if width != m.bodyLayout.width {
		m.wraps = nil
	}
	layout := bodyLayout{width: width, value: value}
	layout.listNumbers = domain.NoteListNumbers(m.draft.blocks())
	y := bodyTopInset
	for index := range m.draft.blocks() {
		block := m.draft.blocks()[index]
		top := y + blockGap
		layout.tops = append(layout.tops, top)
		if block.Kind == domain.NoteBlockDivider {
			layout.rows = append(layout.rows, bodyRow{block: index, y: top, height: dividerHeight})
			layout.extent = append(layout.extent, blockExtent{
				top: top, rowHeight: dividerHeight, height: dividerHeight,
			})
			y = top + dividerHeight + blockGap
			continue
		}
		if block.Kind == domain.NoteBlockImage {
			_, rawHeight := domain.NoteImageSize(block.ImageWidth, block.ImageHeight, block.ImageScale, float64(width))
			height := float32(rawHeight)
			if height <= 0 {
				height = 120
			}
			layout.rows = append(layout.rows, bodyRow{block: index, y: top, height: height})
			layout.extent = append(layout.extent, blockExtent{
				top: top, rowHeight: height, height: height,
			})
			y = top + height + imageGap
			continue
		}
		if block.Kind == domain.NoteBlockCode {
			text := m.draft.blockText(index)
			lines := strings.Split(text, "\n")
			codeTop := top + codeHeaderHeight + codePadY
			lineHeight := lineHeight(codeFontSize)
			offset := 0
			for lineIndex, line := range lines {
				layout.rows = append(layout.rows, bodyRow{
					block: index, start: offset, end: offset + len(line),
					y: codeTop + float32(lineIndex)*lineHeight, height: lineHeight,
				})
				offset += len(line)
				if lineIndex < len(lines)-1 {
					offset++
				}
			}
			height := codeHeaderHeight + 2*codePadY + float32(len(lines))*lineHeight
			layout.extent = append(layout.extent, blockExtent{
				top: top, rowHeight: codeHeaderHeight, height: height,
			})
			y = top + height + blockGap
			continue
		}
		style := m.style(theme, block)
		height := lineHeight(style.Size)
		if block.Kind == domain.NoteBlockHeading {
			top += headingOf(block).space
		}
		first := top
		line := ""
		if index < len(m.draft.lines()) {
			line = m.draft.lines()[index]
		}
		textWidth := width - listTextInset(block)
		marks := marksKey(block)
		wrap, cached := m.wraps[index]
		if !cached || wrap.text != line || wrap.size != style.Size || wrap.weight != style.Weight ||
			wrap.width != textWidth || wrap.marks != marks {
			wrap = lineWrap{text: line, size: style.Size, weight: style.Weight, width: textWidth,
				marks: marks, spans: wrapRuns(canvas, line, block, style, textWidth)}
			if m.wraps == nil {
				m.wraps = map[int]lineWrap{}
			}
			m.wraps[index] = wrap
		}
		for _, span := range wrap.spans {
			layout.rows = append(layout.rows, bodyRow{
				block: index, start: span[0], end: span[1], y: top, height: height,
			})
			top += height
		}
		layout.extent = append(layout.extent, blockExtent{
			top: first, rowHeight: height, height: top - first,
		})
		y = top + m.blockTrailingGap(index)
	}
	layout.height = y
	m.bodyLayout = layout
}

// blockTrailingGap is the air a block leaves under itself before the next block
// opens with blockGap. Prose leaves an ordinary gap; a list item that is
// followed by another item of the same list leaves none, so the list's items
// stand one blockGap apart instead of two and the run reads as one object rather
// than as a series of paragraphs. A list still parts from prose on both sides by
// the full paragraph gap, because those neighbours are not items of it; a change
// of kind is a different list, so it keeps that gap too.
func (m *Model) blockTrailingGap(index int) float32 {
	blocks := m.draft.blocks()
	if index+1 < len(blocks) && isListKind(blocks[index].Kind) && blocks[index].Kind == blocks[index+1].Kind {
		return 0
	}
	return blockGap
}

// bodyColumn is the width the body's text wraps at, and the offset of the text
// column inside a pane of the given width: the page keeps the width 笔记设置
// chose — A4's sheet, or its share of the pane — centred in the pane, never
// wider than the pane, and never so wide that the writing gutter goes with it.
func (m *Model) bodyColumn(paneWidth float32) (width, offset float32) {
	width = min(m.pageWidth(paneWidth), max(paneWidth-2*pageMargin, 0))
	return width, (paneWidth - width) / 2
}

// pageWidth is the page's own width in a pane: A4's fixed sheet, or the share of
// the pane the scaled mode names. It is not the pane's limit — bodyColumn is
// what keeps the gutter, and the title row keeps the same gutter with its two
// spacers.
func (m *Model) pageWidth(paneWidth float32) float32 {
	if m.pageSize.A4 {
		return pageA4Width
	}
	return paneWidth * m.pageSize.Scale
}

// bodyOffset is the y of the body's painted content in its rectangle: the strip
// above the first block. A row's own y is added to it. The rectangle is the one
// the scroll area placed, so the offset is already in it.
func bodyOffset(pane gfx.Rect) float32 {
	return pane.Y + bodyTopInset
}

// bodyViewport is the body's visible rectangle in window coordinates: the pane
// clipped to the scroll area's viewport. The pane is the document's content,
// already shifted by the scroll offset and sitting below the title row, so the
// viewport is the pane moved back to the scroll area's top.
func (m *Model) bodyViewport() gfx.Rect {
	return m.bodyViewportFor(m.bodyPane)
}

// bodyViewportFor is bodyViewport for a pane given by the caller.
func (m *Model) bodyViewportFor(pane gfx.Rect) gfx.Rect {
	height := pane.Height
	if m.area != nil && m.area.Viewport > 0 {
		height = m.area.Viewport
	}
	return gfx.Rect{
		X: pane.X, Y: pane.Y + m.scroll - titleRowHeight(),
		Width: pane.Width, Height: height,
	}
}

// bodyHeight is how tall the body's content is: the strip above the first block,
// the blocks, and the empty strip under the last one that a click turns into a
// new block.
func (m *Model) bodyHeight() float32 {
	return bodyTopInset + m.bodyLayout.height + bodyBottomSpace
}

// drawBody paints the body and declares its text hit.
func (m *Model) drawBody(d *ui.DrawContext) {
	if m.selected == "" || d.Canvas == nil {
		return
	}
	m.bodyKey = d.Node.ID
	m.bodyPane = d.Rect
	if m.bandWidth != d.Rect.Width {
		m.bandWidth = d.Rect.Width
		d.Canvas.RequestFrame()
	}
	m.canvas = d.Canvas
	m.theme = d.Theme
	m.snapCaretOutOfLinks()
	m.linkHits = m.linkHits[:0]
	canvas, theme, rect := d.Canvas, d.Theme, d.Rect
	// The body's column is the page's column: the right column already carries
	// the page inset, so the text starts on the title's left edge.
	width, offset := m.bodyColumn(rect.Width)
	m.layoutBody(canvas, width, theme)
	column := rect.X + offset
	m.bodyLayout.column = column
	focused := d.State.Focused
	offsetY := bodyOffset(rect)
	m.updateBlockDragDrop(rect)

	// The body's text hit is declared before its contents, so a code block's head
	// controls and a picture's resize handle are hits over it, not under it. The
	// body still owns the text field's native editing state.
	if !m.bodyKey.IsZero() {
		canvas.HitWithOptions(m.bodyKey, rect, "笔记正文", gfx.HitOptions{
			Role: gfx.RoleTextField, Cursor: gfx.PointerCursorText, Multiline: true,
			Value: m.draft.editor().String(), TextBounds: rect, TextSize: theme.Metrics.FontSizeM,
			TextColor: gfx.Color{}, HideNativeOverlays: true, Placement: m,
		})
	}
	canvas.Clip(rect)
	m.paintBlockWash(canvas, theme, column, offsetY, width)
	m.paintImages(canvas, theme, rect, column, offsetY)
	m.paintDividers(canvas, theme, rect, column, offsetY, width)
	m.paintCode(canvas, theme, rect, column, offsetY, width)
	m.paintListMarkers(canvas, theme, column, offsetY)
	m.paintText(canvas, theme, rect, column, offsetY)
	m.paintCaret(canvas, theme, column, offsetY, focused)
	m.paintBlockDrag(canvas, theme, rect, column, offsetY, width)
	canvas.Unclip()

	m.blockDrops(d)
	// The address tooltip of whichever link the pointer rests on: its hint is the
	// link's target, and a link without one shows nothing.
	// The page paints the address tooltip itself because a link is a canvas
	// hit, not a control, and the frame's own tooltip only paints controls. It
	// must paint for links alone: any other hovered hit with a hint — a band
	// key, the tree's row actions — already gets the frame's tooltip, and a
	// second paint there leaves two tips on screen. Off a link the page's own
	// state is dropped, so the address does not linger as a tip of its own.
	if m.linkHovered(canvas.Hovered()) {
		if m.linkTip.Paint(canvas, *theme, m.bodyPane, vivacomponents.TooltipOptions{}, vivacomponents.HoverTooltipDelay) {
			canvas.RequestFrame()
		}
	} else {
		m.linkTip = vivacomponents.HoverTooltip{}
	}
}

// linkHovered reports whether the pointer is on one of the link fragments this
// paint declared.
func (m *Model) linkHovered(hovered gfx.ID) bool {
	if hovered.IsZero() {
		return false
	}
	parts := m.bodyInput.Parts()
	for _, hit := range m.linkHits {
		if parts.At(hit.part) == hovered {
			return true
		}
	}
	return false
}

// paintText paints the text rows, the selection and the input method's
// composition underline.
func (m *Model) paintText(canvas *gfx.Canvas, theme *ui.Theme, rect gfx.Rect,
	column, offsetY float32) {
	selection := m.draft.editor().Selection()
	selStart, selEnd := m.draft.editor().ByteOffset(selection.Start), m.draft.editor().ByteOffset(selection.End)
	if selStart > selEnd {
		selStart, selEnd = selEnd, selStart
	}
	outline := theme.Primary.WithAlpha(0.22)
	compositionStart, compositionEnd := 0, 0
	if composition, ok := m.draft.editor().Composition(); ok {
		compositionStart, compositionEnd = m.draft.editor().ByteOffset(composition.Start), m.draft.editor().ByteOffset(composition.End)
	}
	for index := range m.bodyLayout.rows {
		row := m.bodyLayout.rows[index]
		y := offsetY + row.y
		if y+row.height < rect.Y || y > rect.Y+rect.Height {
			continue
		}
		block := m.draft.blocks()[row.block]
		if !takesText(block.Kind) || block.Kind == domain.NoteBlockCode {
			continue
		}
		line := ""
		if row.block < len(m.draft.lines()) {
			line = m.draft.lines()[row.block]
		}
		if row.start > len(line) {
			continue
		}
		rowText := ""
		if row.start < len(line) {
			rowText = line[row.start:min(row.end, len(line))]
		}
		global := m.draft.blockStart(row.block) + row.start
		rowEnd := m.draft.blockStart(row.block) + row.end
		style := m.style(theme, block)
		indent := listTextInset(block)
		runs := rowRuns(canvas, theme, block, row, rowText, style)
		if selEnd > selStart && selEnd > global && selStart < rowEnd {
			start := max(selStart, global) - global
			end := min(selEnd, rowEnd) - global
			for _, span := range rowSelection(canvas, rowText, runs, start, end) {
				canvas.Fill(gfx.Rect{X: column + indent + span.X, Y: y, Width: span.Width, Height: row.height}, outline)
			}
		}
		if rowText != "" {
			m.paintTextRow(canvas, theme, block, row, rowText, column+indent, y, runs)
		}
		if compositionEnd > compositionStart && compositionEnd > global && compositionStart < rowEnd {
			start := max(compositionStart, global) - global
			end := min(compositionEnd, rowEnd) - global
			if end > start {
				x := rowCaretX(canvas, rowText, runs, start)
				right := rowCaretX(canvas, rowText, runs, end)
				canvas.Fill(gfx.Rect{X: column + indent + x, Y: y + row.height - 2, Width: right - x, Height: 1}, theme.Foreground)
			}
		}
	}
}

// paintCaret draws the caret when the control has the keyboard and the
// selection is empty.
func (m *Model) paintCaret(canvas *gfx.Canvas, theme *ui.Theme, column, offsetY float32, focused bool) {
	if !focused {
		return
	}
	rect, ok := m.CaretBounds()
	if ok {
		canvas.Fill(rect, theme.Foreground)
	}
	_ = column
	_ = offsetY
}

// paintImages paints every picture block in view, with a placeholder until the
// bitmap arrives.
func (m *Model) paintImages(canvas *gfx.Canvas, theme *ui.Theme, rect gfx.Rect,
	column, offsetY float32) {
	for index := range m.bodyLayout.rows {
		row := m.bodyLayout.rows[index]
		block := m.draft.blocks()[row.block]
		if block.Kind != domain.NoteBlockImage {
			continue
		}
		y := offsetY + row.y
		if y+row.height < rect.Y || y > rect.Y+rect.Height {
			continue
		}
		width := m.bodyLayout.width
		rawWidth, rawHeight := domain.NoteImageSize(block.ImageWidth, block.ImageHeight, block.ImageScale, float64(width))
		w, h := float32(rawWidth), float32(rawHeight)
		if w <= 0 || h <= 0 {
			w, h = width, 120
		}
		target := gfx.Rect{X: column + (width-w)/2, Y: y, Width: w, Height: h}
		bitmap, ok := m.noteImages[block.ImagePath]
		if !ok || bitmap.Width == 0 {
			canvas.Fill(target, theme.Muted)
			continue
		}
		canvas.DrawBitmap(bitmap, target)
		if block.ID != "" && block.ID == m.selectedBlockID() {
			// The frame is the picture's own edge: square, like the bitmap, so
			// the page never rounds a corner the picture has.
			canvas.Border(target, 2, theme.Primary, gfx.Color{})
		}
	}
}

// paintDividers paints every rule in view: one hairline across the text column,
// the line ui.Divider draws in the rest of the application, centred in its band.
func (m *Model) paintDividers(canvas *gfx.Canvas, theme *ui.Theme, rect gfx.Rect,
	column, offsetY, width float32) {
	for index := range m.bodyLayout.rows {
		row := m.bodyLayout.rows[index]
		if row.block >= len(m.draft.blocks()) || m.draft.blocks()[row.block].Kind != domain.NoteBlockDivider {
			continue
		}
		y := offsetY + row.y
		if y+row.height < rect.Y || y > rect.Y+rect.Height {
			continue
		}
		// The rule is one pixel tall and sits on a whole pixel: half a pixel
		// would spread it over two rows at half strength.
		top := float32(math.Round(float64(y + row.height/2 - 0.5)))
		canvas.Fill(gfx.Rect{X: column, Y: top, Width: width, Height: 1}, theme.Border)
	}
}

// selectedBlockID is the picture block the user clicked, if any.
func (m *Model) selectedBlockID() string {
	if m.selectedImage < 0 || m.selectedImage >= len(m.draft.blocks()) {
		return ""
	}
	return m.draft.blocks()[m.selectedImage].ID
}

// followCaret moves the offset so the caret stays in sight, when the caret moved
// since the last paint. A wheel, a scrollbar drag or a block drag moves the area
// without moving the caret, and that offset is the user's: a caret that stayed
// where it was must not pull the view back.
func (m *Model) followCaret(area *ui.ScrollState) {
	caret := m.draft.editor().ByteOffset(m.draft.editor().Caret())
	if area.Viewport <= 0 || (caret == m.caretShown && area.Viewport == m.caretViewport) {
		return
	}
	m.caretShown, m.caretViewport = caret, area.Viewport
	block, inLine := m.draft.position(caret)
	if block < 0 {
		return
	}
	row, ok := m.rowOf(block, inLine)
	if !ok {
		return
	}
	top := titleRowHeight() + bodyTopInset + row.y
	bottom := top + row.height
	if top < m.scroll {
		m.scroll = top
	}
	if bottom > m.scroll+area.Viewport {
		m.scroll = bottom - area.Viewport
	}
	if max := area.Max(); m.scroll > max {
		m.scroll = max
	}
}

// Scroll handles the wheel over the note. The body is a scroll area whose offset
// the note owns, so the area hands the wheel back here; the area's own stepping
// and range are used, and the page keeps the number.
func (m *Model) Scroll(event gfx.ScrollEvent) gfx.EventResult {
	if m.selected == "" ||
		(event.Target != m.bodyKey && event.Target != m.gripID && event.Target != m.titleID) {
		return gfx.EventResult{}
	}
	if event.DeltaX != 0 || (event.Modifiers&gfx.ModifierShift != 0 && event.DeltaY != 0) {
		if block := m.codeBlockAtY(event.Y); block >= 0 {
			direction := event.DeltaX
			if direction == 0 {
				direction = event.DeltaY
			}
			m.scrollCode(block, direction)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	area := m.area
	if area == nil {
		return gfx.EventResult{}
	}
	area.Offset = m.scroll
	result := area.Wheel(event)
	m.scroll = area.Offset
	return result
}

// rowOf finds the painted row of a block that holds an offset inside its line.
func (m *Model) rowOf(block, inLine int) (bodyRow, bool) {
	var last bodyRow
	found := false
	for _, row := range m.bodyLayout.rows {
		if row.block != block {
			continue
		}
		if row.start <= inLine && inLine <= row.end {
			return row, true
		}
		last, found = row, true
	}
	return last, found
}

// state is the editor's native text state.
func (m *Model) state() window.TextState {
	sel := m.draft.editor().Selection()
	state := window.TextState{
		Value:     m.draft.editor().String(),
		Selection: window.TextRange{Start: sel.Start, End: sel.End},
	}
	if composition, ok := m.draft.editor().Composition(); ok {
		state.Composition = window.TextRange{Start: composition.Start, End: composition.End}
		state.Composing = true
	}
	return state
}

// bodyText gives the platform the editor while the body has the keyboard.
func (m *Model) bodyText(context window.TextInputContext) *window.TextInput {
	if m.selected == "" || context.ReadOnly {
		return nil
	}
	input := &window.TextInput{}
	input.State = m.state()
	input.NavigationKeys = context.NavigationKeys
	input.OnEvent = m.bodyEvent
	return input
}

// bodyEvent routes one native text event into the block model.
func (m *Model) bodyEvent(event window.TextEvent) (window.TextState, error) {
	if m.selected == "" {
		return window.TextState{}, nil
	}
	m.snapCaretOutOfLinks()
	if m.draft.editor().CompositionActive() {
		// The input method owns the text until it commits.
		m.draft.document.applyText(event)
		m.settle()
		return m.state(), nil
	}
	// A picture and a rule hold no words: a keystroke aimed at one goes to the
	// nearest text block first, so their line never keeps a letter.
	m.moveCaretToText()
	switch event.Kind {
	case window.TextPasteNoText:
		m.pastePicture()
		return m.state(), nil
	case window.TextPaste:
		m.pasteText(event)
		return m.state(), nil
	case window.TextInsert:
		if m.dividerMarks(event.Text) {
			return m.state(), nil
		}
		if m.listMarks(event.Text) {
			return m.state(), nil
		}
		if slashTrigger(event.Text) && m.slashStart() {
			m.openSlash()
			return m.state(), nil
		}
		m.typeEdit(func() {
			m.draft.document.applyText(event)
		})
		return m.state(), nil
	case window.TextSetSelection:
		m.draft.document.applyText(event)
		return m.state(), nil
	case window.TextSetMarked, window.TextUnmark, window.TextCancelComposition:
		// Composition edits are previewEdit: the input method owns the undo
		// history, so there is no step, but the body layout still describes the
		// old lines and a preedit can shrink after a longer one.
		m.previewEdit(func() {
			m.draft.document.applyText(event)
		})
		return m.state(), nil
	case window.TextCommandEvent:
		switch event.Command {
		case window.TextUndo:
			m.undo()
			return m.state(), nil
		case window.TextRedo:
			return m.state(), nil
		case window.TextSelectAll:
			if block, _, ok := m.codeBlockAtCaret(); ok {
				m.draft.document.selectCodeBlock(block)
				return m.state(), nil
			}
			m.draft.document.applyText(event)
			return m.state(), nil
		case window.TextInsertNewline, window.TextInsertLineBreak:
			if m.listEnter() {
				return m.state(), nil
			}
			if block, language, ok := m.codeFence(); ok {
				m.commitCodeFence(block, language)
				return m.state(), nil
			}
			m.edit(func() {
				m.draft.document.applyText(event)
			})
			return m.state(), nil
		case window.TextInsertTab:
			if block, _, ok := m.listBlockAtCaret(); ok {
				m.listIndent(block, false)
				return m.state(), nil
			}
			if _, _, ok := m.codeBlockAtCaret(); ok {
				m.codeTab(false)
				return m.state(), nil
			}
			m.edit(func() {
				m.draft.document.applyText(event)
			})
			return m.state(), nil
		case window.TextDeleteBackward:
			if m.listBackspace() {
				return m.state(), nil
			}
			selection := m.draft.editor().Selection()
			offset := m.draft.editor().ByteOffset(m.draft.editor().Caret())
			block, inBlock := m.draft.position(offset)
			if selection.Start == selection.End && block >= 0 && block < len(m.draft.blocks()) &&
				m.draft.blocks()[block].Kind == domain.NoteBlockCode && inBlock == 0 {
				if strings.TrimSpace(m.draft.blockText(block)) == "" {
					m.edit(func() {
						m.draft.document.deleteBlock(block)
					})
				}
				return m.state(), nil
			}
			start := m.backspaceStart()
			if start < 0 || start >= len(m.draft.blocks()) {
				return m.state(), nil
			}
			if !takesText(m.draft.blocks()[start].Kind) {
				// A rule has no words to join, so a backspace at the start of the line
				// under it takes the rule away instead. A picture's line keeps its guard:
				// one keystroke is not how a picture is deleted. A selection is left to
				// the text system, which deletes the words it holds.
				selection := m.draft.editor().Selection()
				if selection.Start == selection.End && m.draft.blocks()[start].Kind == domain.NoteBlockDivider {
					m.deleteDivider(start)
				}
				return m.state(), nil
			}
			m.edit(func() {
				m.draft.document.applyText(event)
			})
			return m.state(), nil
		case window.TextDeleteForward:
			selection := m.draft.editor().Selection()
			offset := m.draft.editor().ByteOffset(m.draft.editor().Caret())
			block, inBlock := m.draft.position(offset)
			if selection.Start == selection.End && block >= 0 && block < len(m.draft.blocks()) {
				if m.draft.blocks()[block].Kind == domain.NoteBlockCode &&
					inBlock == len(m.draft.blockText(block)) {
					return m.state(), nil
				}
				if inBlock == len(m.draft.blockText(block)) && block+1 < len(m.draft.blocks()) &&
					m.draft.blocks()[block+1].Kind == domain.NoteBlockCode {
					return m.state(), nil
				}
			}
			m.edit(func() {
				m.draft.document.applyText(event)
			})
			return m.state(), nil
		default:
			m.draft.document.applyText(event)
			m.moveCaretToText()
			return m.state(), nil
		}
	}
	m.draft.document.applyText(event)
	return m.state(), nil
}

// backspaceStart is the block a backspace joins into: the one holding the
// character before the caret.
func (m *Model) backspaceStart() int {
	selection := m.draft.editor().Selection()
	if selection.Start != selection.End {
		return m.selectionStart()
	}
	offset := m.draft.editor().ByteOffset(m.draft.editor().Caret())
	if offset <= 0 {
		return 0
	}
	block, _ := m.draft.position(offset - 1)
	return block
}

// selectionStart is the block the selection begins in.
func (m *Model) selectionStart() int {
	selection := m.draft.editor().Selection()
	start := min(selection.Start, selection.End)
	block, _ := m.draft.position(m.draft.editor().ByteOffset(start))
	return block
}

// pasteText inserts pasted text, splitting a text block on its line breaks. A
// code block keeps its lines and shows pasted tabs as four spaces.
func (m *Model) pasteText(event window.TextEvent) {
	if _, _, ok := m.codeBlockAtCaret(); ok {
		event.Text = strings.ReplaceAll(event.Text, "\t", "    ")
	}
	m.edit(func() {
		m.draft.document.applyText(event)
	})
}

// moveCaretToText puts the caret in the nearest block that takes text: a picture
// and a rule own a line of the document but not its letters, so the caret never
// stops on them.
func (m *Model) moveCaretToText() {
	for passes := 0; passes < len(m.draft.blocks())+1; passes++ {
		block, _ := m.draft.position(m.draft.editor().ByteOffset(m.draft.editor().Caret()))
		if block < 0 || block >= len(m.draft.blocks()) || takesText(m.draft.blocks()[block].Kind) {
			return
		}
		if block+1 < len(m.draft.blocks()) {
			m.draft.document.moveTo(m.draft.blockStart(block+1), false)
			continue
		}
		if block > 0 {
			m.draft.document.moveTo(m.draft.blockStart(block)-1, false)
			continue
		}
		return
	}
}

// pastePicture inserts the clipboard's picture as a block.
func (m *Model) pastePicture() {
	if m.repo == nil || m.cmds.PasteImage == nil {
		return
	}
	path, width, height, err := m.cmds.PasteImage(m.selected)
	if err != nil || path == "" {
		return
	}
	m.insertPicture(domain.NoteBlock{
		Kind: domain.NoteBlockImage, ImagePath: path, ImageWidth: width, ImageHeight: height,
	})
}

// insertPicture puts a picture block at the caret, at the size it arrives in at: its
// own pixels, or the whole column for a picture wider than the page. The block keeps
// that as a fraction of the column, so the picture follows the window afterwards. The
// effect that decodes the note's pictures reads the key the page builds from its
// blocks, so the new one is decoded on the next paint — before its save has to land.
func (m *Model) insertPicture(block domain.NoteBlock) {
	if m.selected == "" {
		return
	}
	block.ImageScale = domain.NoteImageNaturalFraction(block.ImageWidth, float64(m.bodyLayout.width))
	m.metaEdit(func() {
		m.insertColdBlock(block, true)
	})
}

// insertDivider puts a rule at the caret: it takes the empty block's place, or a
// line of its own under the text. A rule ends the note only sometimes, so only
// then does an empty line of its own follow it: where the note already has a line
// under it, those are the words the caret goes to.
func (m *Model) insertDivider() {
	if m.selected == "" {
		return
	}
	m.metaEdit(func() {
		m.insertColdBlock(domain.NoteBlock{Kind: domain.NoteBlockDivider}, false)
	})
}

// deleteDivider takes a rule away from under the caret, the backspace at the start of
// the line beneath it: the line that was under the rule keeps its words and its place,
// and the caret stays at its start. It is one undo step, like the rule's insertion.
func (m *Model) deleteDivider(index int) {
	if index < 0 || index >= len(m.draft.blocks()) ||
		m.draft.blocks()[index].Kind != domain.NoteBlockDivider {
		return
	}
	// The guard above is the only way deleteDivider refuses, so the rule always
	// comes away when this runs.
	m.metaEdit(func() {
		m.draft.document.deleteDivider(index)
	})
}

// dividerMarks turns the "--" that a third dash completes into a divider: the
// marks are the command, so they leave the text and the block becomes the rule,
// with a text line under it where the next word goes. Undo brings the dashes back.
func (m *Model) dividerMarks(typed string) bool {
	if typed != "-" {
		return false
	}
	block, inLine := m.draft.position(m.draft.editor().ByteOffset(m.draft.editor().Caret()))
	if block < 0 || block >= len(m.draft.blocks()) || block >= len(m.draft.lines()) ||
		m.draft.blocks()[block].Kind != domain.NoteBlockText {
		return false
	}
	line := m.draft.lines()[block]
	if line != "--" || inLine != len(line) {
		return false
	}
	m.metaEdit(func() {
		m.draft.document.setBlockText(block, "")
		m.insertColdBlock(domain.NoteBlock{Kind: domain.NoteBlockDivider}, false)
	})
	return true
}

// insertColdBlock puts a block that holds no words — a picture or a rule — at the
// caret: it takes the empty block's place, or a line of its own under the text.
// The caret never stops on it, so a line follows it: trail opens a fresh one right
// under it, which is what a picture needs; a rule is left to caretUnderCold, which
// keeps the line the note already has under it and opens one only at the end. The
// caller records the history step, so one gesture stays one undo.
func (m *Model) insertColdBlock(block domain.NoteBlock, trail bool) {
	if m.selected == "" {
		return
	}
	m.draft.document.insertCold(block, trail)
	m.focusBody = true
}

// undo restores the last snapshot; the whole document, attributes included.
func (m *Model) undo() {
	if !m.draft.undo() {
		return
	}
	m.bodyLayout = bodyLayout{}
	m.selectedImage = -1
	m.countsDirty = true
	m.outlineDirty = true
}

// slashTrigger reports whether the text just typed asks for the block menu: the
// ASCII slash, and the 顿号 "、" that Chinese prose puts between items. Someone
// writing 中文 reaches for 顿号 without leaving the input method, so both open the
// menu; neither mark is inserted, and both count only at the start of an empty
// block (see slashStart).
func slashTrigger(text string) bool { return text == "/" || text == "、" }

// slashStart reports whether a slash typed now should open the block menu: the
// block is empty text and the caret is at its start.
func (m *Model) slashStart() bool {
	offset := m.draft.editor().ByteOffset(m.draft.editor().Caret())
	block, inLine := m.draft.position(offset)
	if block < 0 || block >= len(m.draft.blocks()) ||
		m.draft.blocks()[block].Kind != domain.NoteBlockText {
		return false
	}
	return inLine == 0 && strings.TrimSpace(m.draft.blockText(block)) == ""
}

// openSlash opens the "/" menu under the caret, for the block the caret is in.
func (m *Model) openSlash() {
	offset := m.draft.editor().ByteOffset(m.draft.editor().Caret())
	block, _ := m.draft.position(offset)
	at := gfx.Point{}
	if rect, ok := m.CaretBounds(); ok {
		at = gfx.Point{X: rect.X, Y: rect.Y + rect.Height + 2}
	}
	m.slash = slashState{open: true, block: block, at: at, focus: true}
}

// closeSlash closes the menu.
func (m *Model) closeSlash() { m.slash = slashState{} }

// slashMenu declares the command menu as a Viva context menu at the caret. It
// carries its own table, raised by typing "/" or "、" at the start of a block;
// the rows it offers run the same block action as the band and the grip.
// It is declared after the body, so the body is the control the menu hangs off
// and the press that chooses a row lands in the menu rather than the text.
func (m *Model) slashMenu(body ui.Box) {
	if !m.slash.open {
		return
	}
	var first gfx.ID
	ui.ContextMenuAt(body, &m.slash.open, m.slash.at, func(items *ui.MenuItems) {
		for _, command := range bodyCommands {
			entry := shortcutHint(items.Item(command.label).Icon(command.icon), command)
			if first.IsZero() {
				first = entry.ID()
			}
			if entry.Clicked() {
				m.chooseSlash(command)
			}
		}
	})
	if m.slash.focus && !first.IsZero() {
		ui.Canvas().RequestFocus(first)
		m.slash.focus = false
	}
}

// chooseSlash turns the block the menu was opened on into the chosen kind.
func (m *Model) chooseSlash(item bodyCommand) {
	block := m.slash.block
	m.closeSlash()
	m.applyBlockCommand(block, item)
}

// bodyPointer handles presses on pictures, on the command menu and on the strip
// under the last block; text presses go to the placement.
func (m *Model) bodyPointer(event gfx.PointerEvent) gfx.EventResult {
	if m.selected == "" {
		return gfx.EventResult{}
	}
	if result := m.blockMouse(event); result.Handled {
		return result
	}
	if result, taken := m.linkPressEvent(event); taken {
		return result
	}
	if event.Kind == gfx.PointerMove {
		// The grip of the block under the pointer shows and hides with it, so a
		// move that changes the block is a reason to paint.
		block := m.blockAtPoint(event.Y)
		if block == m.hoverBlock {
			return gfx.EventResult{}
		}
		m.hoverBlock = block
		return gfx.EventResult{Repaint: true}
	}
	if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary {
		action, ok := m.codeActionAt(event.Target)
		if !ok {
			action, ok = m.codeActionAtPoint(event.X, event.Y)
		}
		if ok {
			m.handleCodeAction(action)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonSecondary {
		// A link's menu hangs from the press, like a context menu: the words under
		// it are the link edited, and the note's caret stays where it was.
		if hit, ok := m.linkHitAt(event.Target); ok {
			m.closeSlash()
			m.blockMenu.open = false
			m.openLinkEditor(hit.block, hit.link, gfx.Point{X: event.X, Y: event.Y})
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		// A picture's menu hangs from the press: the block under it is the picture
		// commanded, and the note's caret stays where it was. The other menus close
		// first, so only one is on screen.
		if block := m.blockAtPoint(event.Y); block >= 0 && block < len(m.draft.blocks()) &&
			m.draft.blocks()[block].Kind == domain.NoteBlockImage {
			m.closeSlash()
			m.blockMenu.open = false
			m.openImageMenu(block, gfx.Point{X: event.X, Y: event.Y})
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return gfx.EventResult{}
	}
	if event.Kind != gfx.PointerDown || event.Button != gfx.PointerButtonPrimary {
		return gfx.EventResult{}
	}
	if m.slash.open {
		if index, ok := event.Target.In(m.bodyInput.Parts()); ok && index < len(bodyCommands) {
			// The release's click pass chooses the item; the press keeps the
			// menu open for it.
			return gfx.EventResult{}
		}
		m.closeSlash()
	}
	if m.bodyKey.IsZero() || event.Target != m.bodyKey {
		return gfx.EventResult{}
	}
	offsetY := bodyOffset(m.bodyPane)
	for index := range m.bodyLayout.rows {
		row := m.bodyLayout.rows[index]
		if row.block >= len(m.draft.blocks()) {
			continue
		}
		y := offsetY + row.y
		if event.Y < y || event.Y > y+row.height {
			continue
		}
		switch m.draft.blocks()[row.block].Kind {
		case domain.NoteBlockImage:
			if m.selectedImage == row.block {
				block := m.draft.blocks()[row.block]
				m.openLightbox(block.ImagePath, block.ImageWidth, block.ImageHeight)
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			m.selectedImage = row.block
			return gfx.EventResult{Handled: true, Repaint: true}
		case domain.NoteBlockDivider:
			// A rule holds no caret: a press on it puts the caret in the text
			// line under it, which is where the next word would go.
			m.selectedImage = -1
			m.caretAfterDivider(row.block)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	if event.Y > offsetY+m.bodyLayout.height {
		m.appendBlockAtEnd()
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	m.selectedImage = -1
	return gfx.EventResult{}
}

// caretAfterDivider puts the caret in the text line under a rule, or opens one
// when the rule is the last block: a press on a rule means the words after it.
func (m *Model) caretAfterDivider(block int) {
	if block+1 < len(m.draft.blocks()) {
		m.draft.document.moveTo(m.draft.blockStart(block+1), false)
		m.moveCaretToText()
		return
	}
	m.appendBlockAtEnd()
}

// appendBlockAtEnd adds or focuses the empty block under the last block.
func (m *Model) appendBlockAtEnd() {
	m.edit(func() {
		m.draft.document.appendBlockAtEnd()
	})
}

// bodyKeyEvent handles the keys the platform leaves to the application: the
// visual movements, Escape and Tab.
func (m *Model) bodyKeyEvent(event gfx.KeyEvent) gfx.EventResult {
	if m.selected == "" || event.Target != m.bodyKey {
		return gfx.EventResult{}
	}
	m.snapCaretOutOfLinks()
	if m.slash.open {
		if event.Key == gfx.KeyEscape {
			m.closeSlash()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	if m.draft.editor().CompositionActive() {
		return gfx.EventResult{}
	}
	extend := event.Modifiers&gfx.ModifierShift != 0
	switch event.Key {
	case gfx.KeyUp:
		m.moveVertical(-1, extend)
		m.snapCaretNearest()
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.KeyDown:
		m.moveVertical(1, extend)
		m.snapCaretNearest()
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.KeyHome:
		m.moveLine(false, extend)
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.KeyEnd:
		m.moveLine(true, extend)
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.KeyPageUp:
		m.movePage(-1, extend)
		m.snapCaretNearest()
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.KeyPageDown:
		m.movePage(1, extend)
		m.snapCaretNearest()
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.KeyTab:
		if block, _, ok := m.listBlockAtCaret(); ok {
			m.listIndent(block, event.Modifiers&gfx.ModifierShift != 0)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if _, _, ok := m.codeBlockAtCaret(); ok {
			m.codeTab(event.Modifiers&gfx.ModifierShift != 0)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	return gfx.EventResult{}
}

// moveVertical moves the caret one painted row up or down, skipping pictures
// and keeping the horizontal position.
func (m *Model) moveVertical(direction int, extend bool) {
	block, inLine := m.draft.position(m.draft.editor().ByteOffset(m.draft.editor().Caret()))
	row, ok := m.rowOf(block, inLine)
	if !ok {
		return
	}
	column := m.caretColumn(row, inLine)
	for passes := 0; passes < len(m.bodyLayout.rows); passes++ {
		var next bodyRow
		block, next, ok = m.neighbourRow(block, row, direction)
		if !ok {
			if direction > 0 && block >= 0 && block < len(m.draft.blocks()) &&
				m.draft.blocks()[block].Kind == domain.NoteBlockCode {
				m.appendBlockAtEnd()
			}
			return
		}
		row = next
		if takesText(m.draft.blocks()[block].Kind) {
			break
		}
	}
	m.placeInRow(block, row, column, extend)
}

// neighbourRow is the row above or below one.
func (m *Model) neighbourRow(block int, row bodyRow, direction int) (int, bodyRow, bool) {
	for index := range m.bodyLayout.rows {
		candidate := m.bodyLayout.rows[index]
		if candidate.block == block && candidate.start == row.start && candidate.y == row.y {
			next := index + direction
			if next < 0 || next >= len(m.bodyLayout.rows) {
				return 0, bodyRow{}, false
			}
			target := m.bodyLayout.rows[next]
			return target.block, target, true
		}
	}
	return 0, bodyRow{}, false
}

// caretColumn is the horizontal position of the caret inside its row.
func (m *Model) caretColumn(row bodyRow, inLine int) float32 {
	if m.canvas == nil {
		return 0
	}
	line := m.draft.blockText(row.block)
	if row.start > len(line) {
		return 0
	}
	block := m.draft.blocks()[row.block]
	style := m.style(m.theme, block)
	rowText := line[row.start:max(row.start, min(max(row.end, inLine), len(line)))]
	runs := rowRuns(m.canvas, m.theme, block, row, rowText, style)
	return rowCaretX(m.canvas, rowText, runs, min(inLine, len(line))-row.start)
}

// placeInRow puts the caret at the column inside a row.
func (m *Model) placeInRow(block int, row bodyRow, column float32, extend bool) {
	if m.canvas == nil {
		return
	}
	line := m.draft.blockText(block)
	if row.start > len(line) {
		return
	}
	style := m.style(m.theme, m.draft.blocks()[block])
	rowText := ""
	if row.start < len(line) {
		rowText = line[row.start:min(row.end, len(line))]
	}
	runs := rowRuns(m.canvas, m.theme, m.draft.blocks()[block], row, rowText, style)
	offset := rowOffsetAt(m.canvas, rowText, runs, column)
	global := m.draft.blockStart(block) + row.start + offset
	m.draft.document.moveTo(global, extend)
}

// moveLine moves the caret to the start or the end of its physical line. A code
// block has several; a text block has exactly one.
func (m *Model) moveLine(end bool, extend bool) {
	block, inLine := m.draft.position(m.draft.editor().ByteOffset(m.draft.editor().Caret()))
	row, ok := m.rowOf(block, inLine)
	if !ok {
		return
	}
	offset := row.start
	if end {
		offset = row.end
	}
	m.draft.document.moveTo(m.draft.blockStart(block)+offset, extend)
}

// movePage moves the caret a screen up or down.
func (m *Model) movePage(direction int, extend bool) {
	step := max(1, int((m.bodyPane.Height-bodyTopInset)/lineHeight(m.theme.Metrics.FontSizeM)))
	for count := 0; count < step; count++ {
		m.moveVertical(direction, extend)
	}
}

// OffsetAt maps a point in the window to a byte offset in doc: where a press
// lands.
func (m *Model) OffsetAt(point gfx.Point) (int, bool) {
	if m.selected == "" || len(m.bodyLayout.rows) == 0 || m.canvas == nil {
		return 0, false
	}
	offsetY := bodyOffset(m.bodyPane)
	localY := point.Y - offsetY
	row := m.bodyLayout.rows[0]
	found := false
	for _, candidate := range m.bodyLayout.rows {
		if localY >= candidate.y {
			row, found = candidate, true
		}
	}
	if !found {
		row = m.bodyLayout.rows[0]
	}
	line := m.draft.blockText(row.block)
	style := m.style(m.theme, m.draft.blocks()[row.block])
	rowText := ""
	if row.start < len(line) {
		rowText = line[row.start:min(row.end, len(line))]
	}
	x := m.bodyLayout.column
	if m.draft.blocks()[row.block].Kind == domain.NoteBlockCode {
		x += codePadX - m.codeScroll[row.block]
	} else {
		x += listTextInset(m.draft.blocks()[row.block])
	}
	inLine := row.start
	if takesText(m.draft.blocks()[row.block].Kind) {
		block := m.draft.blocks()[row.block]
		runs := rowRuns(m.canvas, m.theme, block, row, rowText, style)
		inLine = row.start + rowOffsetAt(m.canvas, rowText, runs, point.X-x)
	}
	// A link is one object to the caret: a press inside one lands at its nearer
	// end, never in its middle.
	return m.draft.document.snapOutOfLinks(m.draft.blockStart(row.block) + inLine), true
}

// CaretBounds places the input method's window under the caret.
func (m *Model) CaretBounds() (gfx.Rect, bool) {
	if m.selected == "" || m.canvas == nil {
		return gfx.Rect{}, false
	}
	block, inLine := m.draft.position(m.draft.editor().ByteOffset(m.draft.editor().Caret()))
	row, ok := m.rowOf(block, inLine)
	if !ok {
		return gfx.Rect{}, false
	}
	line := m.draft.blockText(block)
	if row.start > len(line) {
		return gfx.Rect{}, false
	}
	style := m.style(m.theme, m.draft.blocks()[block])
	rowText := ""
	if row.start < len(line) {
		rowText = line[row.start:min(row.end, len(line))]
	}
	x := m.bodyLayout.column
	if m.draft.blocks()[block].Kind == domain.NoteBlockCode {
		x += codePadX - m.codeScroll[block]
	} else {
		x += listTextInset(m.draft.blocks()[block])
	}
	runs := rowRuns(m.canvas, m.theme, m.draft.blocks()[block], row, rowText, style)
	x += rowCaretX(m.canvas, rowText, runs, inLine-row.start)
	y := bodyOffset(m.bodyPane) + row.y
	return gfx.Rect{X: x, Y: y + 2, Width: 2, Height: row.height - 4}, true
}

// paintTextRow paints one painted row of a block: the stretches its marks make, in
// the style each paints in, and each link fragment with the accent colour, its
// underline and a hit that shows the pointer and its address. The stretches split
// the row, so a link or a bold run that wraps carries its own style to the next line
// too.
func (m *Model) paintTextRow(canvas *gfx.Canvas, theme *ui.Theme, block domain.NoteBlock, row bodyRow,
	rowText string, x, y float32, runs []rowRun) {
	for _, run := range runs {
		piece := rowText[run.start:run.end]
		rect := gfx.Rect{X: x + run.x, Y: y, Width: run.width, Height: row.height}
		canvas.Label(piece, rect, run.style)
		// The decorations ride the words' own ink, so a mark that is not a link gets
		// one too: an underline just under the baseline, a strike through the middle
		// of the letters.
		if run.underline || run.strike {
			baseline := canvas.LabelBaseline(rect, run.style)
			if run.underline {
				canvas.Fill(gfx.Rect{X: rect.X, Y: baseline + 1, Width: rect.Width, Height: 1}, theme.Primary)
			}
			if run.strike {
				canvas.Fill(gfx.Rect{X: rect.X, Y: baseline - strikeRise(run.style.Size), Width: rect.Width, Height: 1},
					run.style.Color)
			}
		}
		if run.mark < 0 {
			continue
		}
		target := ""
		if run.mark < len(block.Marks) {
			target = block.Marks[run.mark].Target
		}
		part := partLinkBase + len(m.linkHits)
		m.linkHits = append(m.linkHits, linkHit{part: part, block: row.block, link: run.mark, rect: rect})
		canvas.HitWithOptions(m.bodyInput.Parts().At(part), rect, "链接："+piece,
			gfx.HitOptions{Role: gfx.RoleLink, Cursor: gfx.PointerCursorHand, Hint: target, SkipFocus: true})
	}
}
