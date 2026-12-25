package notes

import (
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/typography"
	"transactions/internal/domain"
)

const (
	// gripHitOutset grows the pointer target around the visually 18px handle to
	// 28px without moving the handle or its glyph.
	gripHitOutset float32 = 5

	// The floating preview is a same-width excerpt of the dragged block. It has
	// an 8px surface around the text column and never gets taller than 120px;
	// long content fades out under its last 24px.
	dragPreviewPad       float32 = 8
	dragPreviewMaxHeight float32 = 120
	dragPreviewFade      float32 = 24
	dragPreviewOffsetX   float32 = 16
	dragPreviewOffsetY   float32 = 14
	dragPreviewMargin    float32 = 8

	// A drag near either end of the body scrolls it at up to dragScrollSpeed
	// pixels a second; the speed drops toward the outside of the zone.
	dragScrollZone  float32 = 48
	dragScrollSpeed float32 = 720

	// blockFlashDuration is the short wash after a reorder that says where the
	// moved block landed.
	blockFlashDuration = 600 * time.Millisecond
)

// blockDropDestination turns a pointer's insertion slot in the current block
// list into the dragged block's final index after it is removed. The two slots
// on either side of the source mean "leave it where it is" and report invalid,
// so a release there neither reorders nor flashes a change that did not happen.
func blockDropDestination(from, slot, count int) (int, bool) {
	if from < 0 || from >= count || slot < 0 || slot > count {
		return 0, false
	}
	if slot == from || slot == from+1 {
		return 0, false
	}
	dest := slot
	if slot > from {
		dest--
	}
	if dest < 0 || dest >= count || dest == from {
		return 0, false
	}
	return dest, true
}

// blockDragViewportFor is the visible slice of the body inside pane. pane is
// the body's content rectangle, already shifted by the scroll offset; adding
// scroll back gives the viewport's window-coordinate top.
func (m *Model) blockDragViewportFor(pane gfx.Rect) gfx.Rect {
	height := pane.Height
	if m.area != nil && m.area.Viewport > 0 {
		height = m.area.Viewport
	}
	return gfx.Rect{X: pane.X, Y: pane.Y + m.scroll, Width: pane.Width, Height: height}
}

// blockDropSlotAt is the insertion slot nearest a pointer y: above a block's
// half it goes before that block, below every half it goes after the last.
func (m *Model) blockDropSlotAt(y float32, pane gfx.Rect) int {
	count := len(m.draft.blocks())
	offsetY := bodyOffset(pane)
	for block := range m.bodyLayout.extent {
		if block >= count {
			break
		}
		extent := m.bodyLayout.extent[block]
		if y <= offsetY+extent.top+extent.height/2 {
			return block
		}
	}
	return count
}

// updateBlockDragDrop finds the current slot from the pointer and the layout
// that was painted for pane. A slot is useful only while the pointer is inside
// the body's visible rectangle and the slot changes the order.
func (m *Model) updateBlockDragDrop(pane gfx.Rect) {
	m.dropSlot = -1
	if !m.blockDrag.Dragging() || m.dragBlock < 0 || m.dragBlock >= len(m.draft.blocks()) {
		return
	}
	viewport := m.blockDragViewportFor(pane)
	point := m.blockDrag.At()
	if viewport.Width <= 0 || viewport.Height <= 0 ||
		point.X < viewport.X || point.X > viewport.X+viewport.Width ||
		point.Y < viewport.Y || point.Y > viewport.Y+viewport.Height {
		return
	}
	slot := m.blockDropSlotAt(point.Y, pane)
	if _, ok := blockDropDestination(m.dragBlock, slot, len(m.draft.blocks())); ok {
		m.dropSlot = slot
	}
}

// blockDropAccept keeps the whole visible body a drop target, including gaps
// and the empty strip after the last block. Invalid slots still accept the
// gesture so the release reaches dropBlock and clears the drag visibly; only
// the reorder itself is skipped there.
func (m *Model) blockDropAccept() bool {
	if !m.blockDrag.Dragging() {
		return false
	}
	if m.dragBlock < 0 || m.dragBlock >= len(m.draft.blocks()) {
		m.dragBlock = m.gripBlock
	}
	if m.dragBlock < 0 || m.dragBlock >= len(m.draft.blocks()) {
		return false
	}
	m.updateBlockDragDrop(m.bodyPane)
	return true
}

// syncBlockDragFrame keeps the source while the gesture owns the pointer and
// clears all transient drag state when it ends, is cancelled, or leaves the
// window. It runs before the page declares its controls, so the grip's cursor
// and declaration see this frame's state.
func (m *Model) syncBlockDragFrame() {
	if m.blockDrag.Dragging() {
		if m.dragBlock < 0 {
			m.dragBlock = m.gripBlock
		}
		if m.dragBlock >= 0 && m.dragBlock < len(m.draft.blocks()) {
			m.updateBlockDragDrop(m.bodyPane)
		} else {
			m.dropSlot = -1
		}
		return
	}
	if m.dragBlock >= 0 || m.dropSlot >= 0 || m.dragScrollDir != 0 {
		m.endBlockDrag()
	}
}

// endBlockDrag forgets the visual drag state but leaves the DragState's press
// lifecycle to Viva.
func (m *Model) endBlockDrag() {
	m.dragBlock = -1
	m.dropSlot = -1
	m.dragScrollDir = 0
	m.dragScrollAt = 0
}

// advanceBlockDragScroll moves the body while a drag rests in the top or
// bottom edge zone. It asks for another frame only while the offset can still
// move, so an idle window stays idle.
func (m *Model) advanceBlockDragScroll() {
	if !m.blockDrag.Dragging() || m.area == nil || m.area.Viewport <= 0 {
		m.dragScrollDir = 0
		return
	}
	viewport := m.blockDragViewportFor(m.bodyPane)
	point := m.blockDrag.At()
	if point.X < viewport.X || point.X > viewport.X+viewport.Width ||
		point.Y < viewport.Y || point.Y > viewport.Y+viewport.Height {
		m.dragScrollDir = 0
		return
	}
	dir, strength := 0, float32(0)
	if point.Y < viewport.Y+dragScrollZone {
		dir = -1
		strength = 1 - (point.Y-viewport.Y)/dragScrollZone
	} else if point.Y > viewport.Y+viewport.Height-dragScrollZone {
		dir = 1
		strength = 1 - (viewport.Y+viewport.Height-point.Y)/dragScrollZone
	}
	if dir == 0 {
		m.dragScrollDir = 0
		return
	}
	if m.dragScrollDir != dir || m.now < m.dragScrollAt {
		m.dragScrollDir, m.dragScrollAt = dir, m.now
	}
	elapsed := m.now - m.dragScrollAt
	if elapsed <= 0 {
		ui.Canvas().RequestFrame()
		return
	}
	speed := dragScrollSpeed * (0.25 + 0.75*strength)
	delta := float32(elapsed) / float32(time.Second) * speed * float32(dir)
	next := min(max(m.scroll+delta, 0), m.area.Max())
	if next == m.scroll {
		m.dragScrollDir, m.dragScrollAt = 0, 0
		return
	}
	m.scroll = next
	m.dragScrollAt = m.now
	ui.Canvas().RequestFrame()
}

// advanceBlockFlash expires the post-reorder wash and drives its fade.
func (m *Model) advanceBlockFlash() {
	if m.flashBlock < 0 {
		return
	}
	if m.flashBlock >= len(m.draft.blocks()) || m.now >= m.flashUntil {
		m.flashBlock = -1
		return
	}
	ui.Canvas().RequestFrame()
}

// blockFlashFade is how much of the post-reorder wash is left, from one to zero.
func (m *Model) blockFlashFade() float32 {
	if m.flashBlock < 0 || m.now >= m.flashUntil {
		return 0
	}
	start := m.flashUntil - blockFlashDuration
	elapsed := max(float32(m.now-start), 0)
	return max(0, 1-elapsed/float32(blockFlashDuration))
}

// blockBand is the wash-shaped rectangle behind a block: it reaches 8px past
// the text column on either side, clear of the 18px grip.
func (m *Model) blockBand(block int, column, offsetY, width float32) (gfx.Rect, bool) {
	if block < 0 || block >= len(m.bodyLayout.extent) {
		return gfx.Rect{}, false
	}
	extent := m.bodyLayout.extent[block]
	if extent.height <= 0 {
		return gfx.Rect{}, false
	}
	return gfx.Rect{
		X: column - blockWashInset, Y: offsetY + extent.top,
		Width: width + 2*blockWashInset, Height: extent.height,
	}, true
}

// paintBlockDrag layers the drag over the body's clipped content: the source
// dims in place, a same-width preview follows the pointer, and a valid slot
// gets a 2px primary line with a 6px dot. Invalid pointers keep the preview,
// dim it, and paint no line.
func (m *Model) paintBlockDrag(canvas *gfx.Canvas, theme *ui.Theme, pane gfx.Rect,
	column, offsetY, width float32) {
	if !m.blockDrag.Dragging() || m.dragBlock < 0 || m.dragBlock >= len(m.draft.blocks()) {
		return
	}
	valid := m.dropSlot >= 0
	if band, ok := m.blockBand(m.dragBlock, column, offsetY, width); ok {
		strength := float32(0.64)
		if !valid {
			strength = 0.42
		}
		canvas.Rounded(band, theme.Metrics.RadiusItem(), theme.Background.WithAlpha(strength))
	}
	if preview, ok := m.blockDragPreviewRect(pane, column, width); ok {
		m.paintBlockDragPreview(canvas, theme, m.dragBlock, preview, column, offsetY)
		if !valid {
			canvas.Rounded(preview, theme.Metrics.RadiusSurface, theme.Background.WithAlpha(0.45))
		}
	}
	if valid {
		m.paintBlockDropLine(canvas, theme, column, offsetY, width)
	}
}

// blockDragPreviewRect places the preview beside the pointer, flipping and
// clamping it inside the body viewport so it stays readable at every edge.
func (m *Model) blockDragPreviewRect(pane gfx.Rect, column, width float32) (gfx.Rect, bool) {
	if m.dragBlock < 0 || m.dragBlock >= len(m.draft.blocks()) {
		return gfx.Rect{}, false
	}
	viewport := m.blockDragViewportFor(pane)
	if viewport.Width <= 2*dragPreviewMargin || viewport.Height <= 2*dragPreviewMargin {
		return gfx.Rect{}, false
	}
	content := min(m.blockHeight(m.dragBlock), dragPreviewMaxHeight-2*dragPreviewPad)
	height := content + 2*dragPreviewPad
	width += 2 * dragPreviewPad
	maxWidth := viewport.Width - 2*dragPreviewMargin
	if width > maxWidth {
		width = maxWidth
	}
	if maxHeight := viewport.Height - 2*dragPreviewMargin; height > maxHeight {
		height = maxHeight
	}
	if height < 2*dragPreviewPad {
		return gfx.Rect{}, false
	}
	point := m.blockDrag.At()
	x := point.X + dragPreviewOffsetX
	if x+width > viewport.X+viewport.Width-dragPreviewMargin {
		if left := point.X - width - dragPreviewOffsetX; left >= viewport.X+dragPreviewMargin {
			x = left
		} else {
			x = viewport.X + viewport.Width - dragPreviewMargin - width
		}
	}
	x = min(max(x, viewport.X+dragPreviewMargin), viewport.X+viewport.Width-dragPreviewMargin-width)
	y := point.Y + dragPreviewOffsetY
	if y+height > viewport.Y+viewport.Height-dragPreviewMargin {
		y = point.Y - height - dragPreviewOffsetY
	}
	y = min(max(y, viewport.Y+dragPreviewMargin), viewport.Y+viewport.Height-dragPreviewMargin-height)
	return gfx.Rect{X: x, Y: y, Width: width, Height: height}, true
}

func (m *Model) paintBlockDragPreview(canvas *gfx.Canvas, theme *ui.Theme, block int,
	box gfx.Rect, column, offsetY float32) {
	radius := theme.Metrics.RadiusSurface
	canvas.Elevate(box, radius, gfx.ShadowMD)
	canvas.Rounded(box, radius, theme.Popover)
	canvas.ClipRounded(box, radius)
	inner := gfx.Rect{
		X: box.X + dragPreviewPad, Y: box.Y + dragPreviewPad,
		Width: box.Width - 2*dragPreviewPad, Height: box.Height - 2*dragPreviewPad,
	}
	kind := m.draft.blocks()[block].Kind
	switch kind {
	case domain.NoteBlockImage:
		m.paintBlockDragImage(canvas, theme, block, inner)
	case domain.NoteBlockDivider:
		canvas.Fill(gfx.Rect{
			X: inner.X, Y: inner.Y + inner.Height/2,
			Width: inner.Width, Height: 1,
		}, theme.Border)
	case domain.NoteBlockCode:
		m.paintBlockDragCode(canvas, theme, block, inner)
	default:
		m.paintBlockDragText(canvas, theme, block, inner, column, offsetY)
	}
	if kind != domain.NoteBlockImage && kind != domain.NoteBlockDivider && m.blockHeight(block) > inner.Height {
		fade := min(dragPreviewFade, inner.Height)
		top := inner.Y + inner.Height - fade
		canvas.FillLinearGradient(gfx.Rect{X: inner.X, Y: top, Width: inner.Width, Height: fade}, gfx.LinearGradient{
			Start: gfx.Point{X: inner.X, Y: top},
			End:   gfx.Point{X: inner.X, Y: inner.Y + inner.Height},
			From:  theme.Popover.WithAlpha(0), To: theme.Popover,
		})
	}
	canvas.Unclip()
	canvas.RoundedOutline(box, radius, 1, theme.Border)
}

func (m *Model) paintBlockDragText(canvas *gfx.Canvas, theme *ui.Theme, block int,
	inner gfx.Rect, column, offsetY float32) {
	extent := m.bodyLayout.extent[block]
	dx := inner.X - column
	dy := inner.Y - (offsetY + extent.top)
	item := m.draft.blocks()[block]
	markerStyle := gfx.TextStyle{Size: typography.SizeBody, Weight: gfx.WeightRegular, Color: theme.MutedForeground}
	for _, row := range m.bodyLayout.rows {
		if row.block != block {
			continue
		}
		y := offsetY + row.y + dy
		if y+row.height < inner.Y || y > inner.Y+inner.Height {
			continue
		}
		if row.start == 0 && isListKind(item.Kind) {
			right := column + listMarkerRight(item) + dx
			if item.Kind == domain.NoteBlockBullet {
				canvas.Rounded(gfx.Rect{
					X: right - listDotSize, Y: y + (row.height-listDotSize)/2,
					Width: listDotSize, Height: listDotSize,
				}, listDotSize/2, theme.MutedForeground)
			} else if block < len(m.bodyLayout.listNumbers) && m.bodyLayout.listNumbers[block] > 0 {
				label := strconv.Itoa(m.bodyLayout.listNumbers[block]) + "."
				width := canvas.TextCaretStyle(label, markerStyle, len(label))
				x := right - width
				if x < inner.X-6 {
					x = inner.X - 6
				}
				canvas.Label(label, gfx.Rect{X: x, Y: y, Width: right - x, Height: row.height}, markerStyle)
			}
		}
		line := ""
		if block < len(m.draft.lines()) {
			line = m.draft.lines()[block]
		}
		if row.start > len(line) {
			continue
		}
		rowText := line[row.start:min(row.end, len(line))]
		style := m.style(theme, item)
		runs := rowRuns(canvas, theme, item, row, rowText, style)
		for _, run := range runs {
			piece := rowText[run.start:run.end]
			rect := gfx.Rect{
				X: column + listTextInset(item) + dx + run.x, Y: y,
				Width: run.width, Height: row.height,
			}
			canvas.Label(piece, rect, run.style)
			if !run.underline && !run.strike {
				continue
			}
			baseline := canvas.LabelBaseline(rect, run.style)
			if run.underline {
				canvas.Fill(gfx.Rect{X: rect.X, Y: baseline + 1, Width: rect.Width, Height: 1}, theme.Primary)
			}
			if run.strike {
				canvas.Fill(gfx.Rect{X: rect.X, Y: baseline - strikeRise(run.style.Size), Width: rect.Width, Height: 1}, run.style.Color)
			}
		}
	}
}

func (m *Model) paintBlockDragCode(canvas *gfx.Canvas, theme *ui.Theme, block int, inner gfx.Rect) {
	canvas.Rounded(inner, theme.Metrics.RadiusControl, theme.Muted)
	item := m.draft.blocks()[block]
	canvas.Label(codeLanguageLabel(item.Language), gfx.Rect{
		X: inner.X + codePadX, Y: inner.Y + 5,
		Width: max(inner.Width-2*codePadX, 0), Height: lineHeight(typography.SizeCaption),
	}, gfx.TextStyle{Size: typography.SizeCaption, Color: theme.MutedForeground})
	style := m.style(theme, item)
	placeholder := strings.TrimSpace(m.draft.blockText(block)) == ""
	y := inner.Y + codeHeaderHeight
	for _, line := range strings.Split(m.draft.blockText(block), "\n") {
		if y+lineHeight(codeFontSize) > inner.Y+inner.Height {
			break
		}
		if placeholder {
			canvas.Label("输入代码", gfx.Rect{
				X: inner.X + codePadX, Y: y,
				Width: max(inner.Width-2*codePadX, 0), Height: lineHeight(codeFontSize),
			}, gfx.TextStyle{Size: codeFontSize, Weight: gfx.WeightRegular, Mono: true, Color: theme.MutedForeground})
			break
		}
		m.paintCodeLine(canvas, theme, line, inner.X+codePadX, y, lineHeight(codeFontSize), style, item.Language)
		y += lineHeight(codeFontSize)
	}
}

func (m *Model) paintBlockDragImage(canvas *gfx.Canvas, theme *ui.Theme, block int, inner gfx.Rect) {
	item := m.draft.blocks()[block]
	bitmap, ok := m.noteImages[item.ImagePath]
	if !ok || bitmap.Width == 0 || bitmap.Height == 0 {
		canvas.Rounded(inner, theme.Metrics.RadiusControl, theme.Muted)
		return
	}
	width, height := float32(bitmap.Width), float32(bitmap.Height)
	scale := min(inner.Width/width, inner.Height/height)
	drawWidth, drawHeight := width*scale, height*scale
	canvas.DrawBitmap(bitmap, gfx.Rect{
		X: inner.X + (inner.Width-drawWidth)/2, Y: inner.Y + (inner.Height-drawHeight)/2,
		Width: drawWidth, Height: drawHeight,
	})
}

func (m *Model) paintBlockDropLine(canvas *gfx.Canvas, theme *ui.Theme,
	column, offsetY, width float32) {
	slot := m.dropSlot
	count := len(m.bodyLayout.extent)
	if slot < 0 || count == 0 {
		return
	}
	y := offsetY + blockGap/2
	switch {
	case slot >= count:
		last := m.bodyLayout.extent[count-1]
		y = offsetY + last.top + last.height + blockGap/2
	case slot > 0:
		before, after := m.bodyLayout.extent[slot-1], m.bodyLayout.extent[slot]
		y = offsetY + (before.top+before.height+after.top)/2
	}
	canvas.Fill(gfx.Rect{X: column, Y: y - 1, Width: width, Height: 2}, theme.Primary)
	canvas.Rounded(gfx.Rect{X: column, Y: y - 3, Width: 6, Height: 6}, 3, theme.Primary)
}
