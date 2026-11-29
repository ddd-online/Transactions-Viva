package notes

import (
	"strings"

	vivacomponents "github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components"
	"transactions/internal/components/state"
	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
)

// A text link is a run of a block's words plus the address it opens. The page
// gives it three surfaces: the words themselves, painted in the accent colour
// and underlined by paintText; a bar over the selection that makes one, and the
// popup that edits it. The links themselves live on the block (see
// domain.NoteLink) and go to the workspace with it.

const (
	// linkBarWidth and linkBarHeight are the floating bar's box: one 28px key
	// inside a 4px inset.
	linkBarWidth  float32 = 44
	linkBarHeight float32 = 36
	// linkBarGap is the air between the bar and the selection's first line.
	linkBarGap float32 = 6
	// linkPopupWidth is the editing popup's width.
	linkPopupWidth float32 = 320
	// partLinkBase is the first painted link fragment's part number inside the
	// body control, clear of the grip, the drop targets and the code actions.
	partLinkBase = 4000
)

// linkEditorState is the 链接 popup: whether it is open, the block and link it
// edits (link < 0 while the link is new), the block range it applies to, and the
// two fields it edits.
type linkEditorState struct {
	open  bool
	block int
	link  int
	start int
	end   int

	target ui.Field // 链接：the address
	anchor ui.Field // 锚文本：the words the link covers
}

// linkHit is one painted fragment of a link: the part number, the link it belongs
// to, and where it was painted.
type linkHit struct {
	part  int
	block int
	link  int
	rect  gfx.Rect
}

// linkPress is a press on a link that becomes a drag (a selection) or a click (the
// address opens). A press that moves linkDragDistance before it is let go is a
// selection and opens nothing.
type linkPress struct {
	active bool
	drag   bool
	at     gfx.Point
	anchor int // document byte offset the selection starts from
	block  int
	link   int
}

// linkDragDistance is how far a press on a link moves before it is a drag and not
// a click.
const linkDragDistance float32 = 4

// selectionSpan is the selection when it lies inside one block that can carry a
// link. The offsets are inside that block.
func (m *Model) selectionSpan() (block, start, end int, ok bool) {
	editor := m.draft.document.editor
	if editor == nil || m.selected == "" {
		return 0, 0, 0, false
	}
	selection := editor.Selection()
	if selection.Start == selection.End {
		return 0, 0, 0, false
	}
	first := editor.ByteOffset(selection.Start)
	last := editor.ByteOffset(selection.End)
	if first > last {
		first, last = last, first
	}
	if first == last {
		return 0, 0, 0, false
	}
	if last > len(editor.String()) {
		last = len(editor.String())
	}
	block = blockAt(m.draft.document.starts, first)
	if block < 0 || block >= len(m.draft.document.blocks) {
		return 0, 0, 0, false
	}
	// The selection's last character decides the block it ends in: a selection
	// that stops on the next block's first byte still belongs to the block above.
	end = blockAt(m.draft.document.starts, max(first, last-1))
	if end != block {
		return 0, 0, 0, false
	}
	if !takesLinks(m.draft.document.blocks[block].Kind) {
		return 0, 0, 0, false
	}
	start = first - m.draft.document.starts[block]
	end = last - m.draft.document.starts[block]
	return block, start, end, end > start
}

// linkAtSelection is the link the selection sits whole inside, if it is one.
func (m *Model) linkAtSelection() (block, link int, ok bool) {
	block, start, end, ok := m.selectionSpan()
	if !ok {
		return 0, 0, false
	}
	from := m.draft.document.blockStart(block)
	return m.draft.document.linkBetween(from+start, from+end)
}

// canLinkSelection reports whether the 链接 key has work to do: a non-empty
// selection in one block that can hold a link.
func (m *Model) canLinkSelection() bool {
	_, _, _, ok := m.selectionSpan()
	return ok
}

// openLinkEditor opens the popup for the selection: a new link over it, or the
// link it sits in. A new link's address starts as the selected words, as the
// reference does; the address can be filled in or replaced afterwards.
func (m *Model) openLinkEditor() {
	block, start, end, ok := m.selectionSpan()
	if !ok {
		return
	}
	one := m.draft.document.blocks[block]
	text := one.Text[start:end]
	link := -1
	if block, index, inside := m.linkAtSelection(); inside {
		link = index
		one = m.draft.document.blocks[block]
		linkRange := one.Links[index]
		start, end = linkRange.Start, linkRange.End
		text = one.Text[start:end]
	}
	m.linkEditor = linkEditorState{open: true, block: block, link: link, start: start, end: end}
	m.linkEditor.anchor.SetText(text)
	if link >= 0 {
		m.linkEditor.target.SetText(one.Links[link].Target)
	} else {
		// The address defaults to the words themselves, so a link can be marked
		// now and pointed somewhere later.
		m.linkEditor.target.SetText(text)
	}
}

// closeLinkEditor closes the popup and gives the keyboard back to the note.
func (m *Model) closeLinkEditor() {
	m.linkEditor.open = false
	m.focusBody = true
}

// commitLinkEditor writes what the popup holds. An empty anchor is refused (the
// 确定 key is disabled for it); the address may be empty until it is filled in.
func (m *Model) commitLinkEditor() {
	editor := &m.linkEditor
	anchor := editor.anchor.Text()
	if strings.TrimSpace(anchor) == "" {
		return
	}
	target := strings.TrimSpace(editor.target.Text())
	if editor.link >= 0 {
		m.draft.step()
		m.draft.document.setLinkTarget(editor.block, editor.link, target)
		m.draft.document.setLinkAnchor(editor.block, editor.link, anchor)
		m.afterLinkChange()
		return
	}
	if !m.draft.document.setLink(editor.block, editor.start, editor.end, target) {
		m.closeLinkEditor()
		return
	}
	start := m.draft.document.blockStart(editor.block) + editor.start
	m.draft.document.selectRange(start, start+len(anchor))
	m.afterLinkChange()
}

// afterLinkChange closes the popup and marks the note edited.
func (m *Model) afterLinkChange() {
	m.linkEditor.open = false
	m.focusBody = true
	m.bodyLayout = bodyLayout{}
	m.edited()
}

// linkTarget is the address the popup holds now.
func (m *Model) linkTarget() string { return strings.TrimSpace(m.linkEditor.target.Text()) }

// linkAnchorText is the anchor text the popup holds now.
func (m *Model) linkAnchorText() string { return m.linkEditor.anchor.Text() }

// linkOpenTarget opens the address in the popup, as the words on the page would.
func (m *Model) linkOpenTarget() { m.openLinkAddress(m.linkTarget()) }

// linkCopyTarget puts the address on the clipboard.
func (m *Model) linkCopyTarget() { m.copyLinkText(m.linkTarget()) }

// linkCopyAnchor puts the anchor text on the clipboard.
func (m *Model) linkCopyAnchor() { m.copyLinkText(m.linkAnchorText()) }

// linkCut copies the anchor text and removes it with its link.
func (m *Model) linkCut() {
	m.copyLinkText(m.linkAnchorText())
	m.linkDelete()
}

// linkDelete removes the anchor text and its link.
func (m *Model) linkDelete() {
	editor := &m.linkEditor
	if editor.link < 0 {
		m.closeLinkEditor()
		return
	}
	m.draft.step()
	m.draft.document.deleteLink(editor.block, editor.link)
	m.afterLinkChange()
}

// linkToText removes the link and keeps its words.
func (m *Model) linkToText() {
	editor := &m.linkEditor
	if editor.link < 0 {
		m.closeLinkEditor()
		return
	}
	m.draft.step()
	m.draft.document.removeLink(editor.block, editor.link)
	m.afterLinkChange()
}

// copyLinkText puts text on the clipboard through the shell's command.
func (m *Model) copyLinkText(value string) {
	if m.cmds.CopyText == nil || value == "" {
		return
	}
	_ = m.cmds.CopyText(value)
}

// openLinkAddress hands one address to the browser, when it is one the program
// opens. A link still holding the words it was marked from does nothing.
func (m *Model) openLinkAddress(target string) {
	if !domain.NoteLinkOpenable(target) || m.cmds.OpenURL == nil {
		return
	}
	_ = m.cmds.OpenURL(strings.TrimSpace(target))
}

// openLinkAt opens the link at one index, by a click on its words.
func (m *Model) openLinkAt(block, link int) {
	if block < 0 || block >= len(m.draft.document.blocks) {
		return
	}
	links := m.draft.document.blocks[block].Links
	if link < 0 || link >= len(links) {
		return
	}
	m.openLinkAddress(links[link].Target)
}

// linkBar is the bar over a selection: one key that makes the selection a link,
// or edits the link it already is.
func (m *Model) linkBar(c ui.C) {
	if m.linkEditor.open {
		// The bar's surface is kept declared, empty, while the popup is open: a
		// popup that disappears in the same frame another appears leaves its last
		// pixels in the composite.
		if rect, ok := m.linkBarRect(); ok {
			ui.Overlay(c, ui.OverlaySpec{Band: ui.LayerPaneChrome, Bounds: rect})
		}
		return
	}
	if !m.canLinkSelection() {
		return
	}
	rect, ok := m.linkBarRect()
	if !ok {
		return
	}
	theme := c.Theme()
	label := "链接"
	if _, _, inside := m.linkAtSelection(); inside {
		label = "编辑链接"
	}
	// The bar is a floating panel like the menus, so it takes the popup recipe's
	// surface and elevation rather than a flat fill of its own.
	look := vivacomponents.PopupRecipe(*theme)
	ui.Overlay(c, ui.OverlaySpec{Band: ui.LayerPaneChrome, Bounds: rect}).Children(func() {
		ui.Row(c).FillWidth().FillHeight().Radius(look.Radius).
			Background(look.Fill).Border(1, look.Border).Shadow(look.Shadow).
			Items(ui.Center).Children(func() {
			components.IconKeySized(c, label, icons.Link, linkMarkSize, m.openLinkEditor)
		})
	})
}

// linkBarRect is where the bar goes: above the selection's first line, centred on
// it, or under its last line when the pane's top leaves no room.
func (m *Model) linkBarRect() (gfx.Rect, bool) {
	start, end, ok := m.selectionPoints()
	if !ok {
		return gfx.Rect{}, false
	}
	x := (start.X + end.X) / 2
	y := start.Y - linkBarHeight - linkBarGap
	if y < m.bodyPane.Y+4 {
		y = end.Y + linkBarGap
	}
	left := m.bodyPane.X + 8
	right := m.bodyPane.X + m.bodyPane.Width - linkBarWidth - 8
	x = max(left, min(x-linkBarWidth/2, right))
	return gfx.Rect{X: x, Y: y, Width: linkBarWidth, Height: linkBarHeight}, true
}

// linkPopupAnchorRect is where the editing popup hangs from: just under the
// selection's last line, at its left edge.
func (m *Model) linkPopupAnchorRect() gfx.Rect {
	start, end, ok := m.selectionPoints()
	if !ok {
		return gfx.Rect{X: m.bodyPane.X + 16, Y: m.bodyPane.Y + 16, Width: 1, Height: 1}
	}
	return gfx.Rect{X: max(start.X, m.bodyPane.X+8), Y: end.Y, Width: 1, Height: 1}
}

// selectionPoints is the selection's first and last painted point, in window
// coordinates: the first line's left edge and the last line's baseline box.
func (m *Model) selectionPoints() (gfx.Point, gfx.Point, bool) {
	block, from, to, ok := m.selectionSpan()
	if !ok || m.canvas == nil {
		return gfx.Point{}, gfx.Point{}, false
	}
	first, ok := m.rowOf(block, from)
	if !ok {
		return gfx.Point{}, gfx.Point{}, false
	}
	last, ok := m.rowOf(block, to)
	if !ok {
		return gfx.Point{}, gfx.Point{}, false
	}
	offsetY := bodyOffset(m.bodyPane)
	indent := listTextInset(m.draft.document.blocks[block])
	firstPoint := gfx.Point{X: m.bodyLayout.column + indent + m.caretColumn(first, from), Y: offsetY + first.y}
	lastPoint := gfx.Point{X: m.bodyLayout.column + indent + m.caretColumn(last, to), Y: offsetY + last.y + last.height}
	return firstPoint, lastPoint, true
}

// linkPopup draws the editing popup: the two fields, the actions that act on the
// link, and 取消 / 确定.
func (m *Model) linkPopup(c ui.C) {
	if !m.linkEditor.open {
		return
	}
	anchor := m.linkAnchorBox(c)
	ui.Popover(c, anchor, &m.linkEditor.open, ui.PopoverSpec{Width: linkPopupWidth, Align: ui.Start, Offset: 4},
		func() {
			m.linkEditorBody(c)
		})
	if !m.linkEditor.open {
		m.focusBody = true
	}
}

// linkAnchorBox is the invisible box the popup hangs from, placed at the
// selection.
func (m *Model) linkAnchorBox(c ui.C) ui.Box {
	var anchor ui.Box
	rect := m.linkPopupAnchorRect()
	ui.Overlay(c, ui.OverlaySpec{Band: ui.LayerPaneChrome, Bounds: rect}).Children(func() {
		anchor = ui.Row(c).FillWidth().FillHeight()
	})
	return anchor
}

// linkEditorBody is the popup's content.
func (m *Model) linkEditorBody(c ui.C) {
	editor := &m.linkEditor
	ui.Column(c).Gap(8).Children(func() {
		typography.Caption(c, "链接")
		ui.TextField(c, &editor.target, "链接", "https://example.com").AutoFocus().FillWidth()
		typography.Caption(c, "锚文本")
		ui.TextField(c, &editor.anchor, "锚文本", "").FillWidth()
		ui.Row(c).Gap(6).Children(func() {
			m.linkEditorAction(c, "打开链接", m.linkOpenTarget, false)
			m.linkEditorAction(c, "复制链接", m.linkCopyTarget, false)
			m.linkEditorAction(c, "复制", m.linkCopyAnchor, false)
		})
		ui.Row(c).Gap(6).Children(func() {
			m.linkEditorAction(c, "剪切", m.linkCut, false)
			m.linkEditorAction(c, "删除", m.linkDelete, true)
			m.linkEditorAction(c, "转换为文本", m.linkToText, false)
		})
		ui.Divider(c)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "取消").Ghost().Clicked() {
				m.closeLinkEditor()
			}
			confirm := ui.Button(c, "确定")
			if strings.TrimSpace(editor.anchor.Text()) == "" {
				confirm = confirm.Disabled(true)
			}
			if confirm.Clicked() {
				m.commitLinkEditor()
			}
		})
	})
}

// linkEditorAction is one action row of the popup.
func (m *Model) linkEditorAction(c ui.C, label string, action func(), destructive bool) {
	button := ui.Button(c, label).Grow(1)
	if destructive {
		button = button.Destructive()
	} else {
		button = button.Ghost()
	}
	button.Small()
	if button.Clicked() {
		action()
	}
}

// linkButton is the band's 链接 key: it stands left of the paragraph keys and is
// disabled until the caret holds a selection one block can link.
func (m *Model) linkButton(c ui.C) {
	theme := c.Theme()
	enabled := m.canLinkSelection()
	label := "链接"
	if _, _, inside := m.linkAtSelection(); inside {
		label = "编辑链接"
	}
	button := ui.ButtonBase(c, label).Size(bandControlHeight, bandControlHeight).
		Radius(theme.Metrics.RadiusControl).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Pressed(ui.Look{}.Background(state.Pressed(*theme))).
		Focus(ui.Look{}.Ring(2, theme.Ring)).
		Tooltip(label).Shrink(0).Disabled(!enabled)
	button.Children(func() {
		// A key without work to do fades its mark the way the framework's own
		// disabled controls do: the recipe dims what it paints itself, not a mark
		// the page hands it.
		icon := ui.Icon(c, icons.Link).Size(linkMarkSize, linkMarkSize)
		if !enabled {
			icon.Opacity(0.5)
		}
	})
	if button.Clicked() {
		m.openLinkEditor()
	}
}

// snapCaretOutOfLinks moves the caret and the selection's ends out of any link's
// interior: a link is one object to the caret, so it never rests inside one. An
// end that moved forward through a link jumps to the link's end and one that
// moved backward jumps to its start, so Left and Right step over the whole link
// instead of sticking at its edge; an end that did not move (a press, or a jump
// by Up and Down) goes to the nearer edge. The native editor moves Left and
// Right itself, so this runs before the note is painted and before a text event
// is applied.
func (m *Model) snapCaretOutOfLinks() {
	document := &m.draft.document
	editor := document.editor
	if editor == nil || len(document.blocks) == 0 {
		return
	}
	selection := editor.Selection()
	start := editor.ByteOffset(selection.Start)
	end := editor.ByteOffset(selection.End)
	snappedStart := m.snapLinkEnd(document, start, m.linkCaretStart)
	snappedEnd := m.snapLinkEnd(document, end, m.linkCaretEnd)
	if snappedStart > snappedEnd {
		snappedStart, snappedEnd = snappedEnd, snappedStart
	}
	if snappedStart != start || snappedEnd != end {
		editor.SetSelection(text.Range{
			Start: document.bytesToRune(snappedStart),
			End:   document.bytesToRune(snappedEnd),
		})
		start, end = snappedStart, snappedEnd
	}
	m.linkCaretStart, m.linkCaretEnd = start, end
}

// snapLinkEnd moves one end of the selection out of a link's interior: forward
// toward the link's end, backward toward its start, or to the nearer edge when it
// did not move.
func (m *Model) snapLinkEnd(document *document, offset, previous int) int {
	block, inBlock := document.position(offset)
	if block < 0 || block >= len(document.blocks) {
		return offset
	}
	for _, link := range document.blocks[block].Links {
		if link.Start >= inBlock || inBlock >= link.End {
			continue
		}
		at := document.blockStart(block)
		switch {
		case offset > previous:
			return at + link.End
		case offset < previous:
			return at + link.Start
		case inBlock-link.Start > link.End-inBlock:
			return at + link.End
		default:
			return at + link.Start
		}
	}
	return offset
}

// linkHitAt maps a press on a painted link fragment back to its link.
func (m *Model) linkHitAt(target gfx.ID) (linkHit, bool) {
	if target.IsZero() {
		return linkHit{}, false
	}
	index, ok := target.In(m.bodyInput.Parts())
	if !ok {
		return linkHit{}, false
	}
	for _, hit := range m.linkHits {
		if hit.part == index {
			return hit, true
		}
	}
	return linkHit{}, false
}

// linkPressEvent takes the pointer events of a press on a link: a press that is
// let go without moving opens the address, and one that drags selects the text it
// crosses. Presses on links never reach the platform's own placement, which would
// put the caret inside one.
func (m *Model) linkPressEvent(event gfx.PointerEvent) (gfx.EventResult, bool) {
	if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary {
		hit, ok := m.linkHitAt(event.Target)
		if !ok {
			return gfx.EventResult{}, false
		}
		m.linkPress = linkPress{
			active: true, at: gfx.Point{X: event.X, Y: event.Y},
			block: hit.block, link: hit.link,
			anchor: m.snapOffsetAt(event.X, event.Y),
		}
		return gfx.EventResult{Handled: true}, true
	}
	if !m.linkPress.active {
		return gfx.EventResult{}, false
	}
	switch event.Kind {
	case gfx.PointerMove:
		if !m.linkPress.drag {
			dx, dy := event.X-m.linkPress.at.X, event.Y-m.linkPress.at.Y
			m.linkPress.drag = dx*dx+dy*dy > linkDragDistance*linkDragDistance
		}
		if m.linkPress.drag {
			m.selectFromLinkPress(event.X, event.Y)
			return gfx.EventResult{Handled: true, Repaint: true}, true
		}
		return gfx.EventResult{Handled: true}, true
	case gfx.PointerUp:
		pressed := m.linkPress
		m.linkPress = linkPress{}
		if pressed.drag {
			return gfx.EventResult{Handled: true, Repaint: true}, true
		}
		hit, ok := m.linkHitAt(event.Target)
		if ok && hit.block == pressed.block && hit.link == pressed.link {
			m.openLinkAt(pressed.block, pressed.link)
		}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	return gfx.EventResult{}, false
}

// selectFromLinkPress extends the selection from where a press on a link started
// to the pointer.
func (m *Model) selectFromLinkPress(x, y float32) {
	at := m.snapOffsetAt(x, y)
	start, end := m.linkPress.anchor, at
	if start > end {
		start, end = end, start
	}
	m.draft.document.selectRange(start, end)
}

// snapOffsetAt is the caret position nearest a point, kept out of link interiors.
func (m *Model) snapOffsetAt(x, y float32) int {
	point := gfx.Point{X: x, Y: y}
	offset, ok := m.OffsetAt(point)
	if !ok {
		return m.draft.document.editor.ByteOffset(m.draft.document.editor.Caret())
	}
	return offset
}

// snapCaretNearest moves the selection's ends to the nearer edge of any link they
// landed in. Up, Down and Page keys jump by column rather than stepping, so there
// is no direction to step through a link: the caret comes to rest beside it.
func (m *Model) snapCaretNearest() {
	document := &m.draft.document
	editor := document.editor
	if editor == nil || len(document.blocks) == 0 {
		return
	}
	selection := editor.Selection()
	start := document.snapOutOfLinks(editor.ByteOffset(selection.Start))
	end := document.snapOutOfLinks(editor.ByteOffset(selection.End))
	if start > end {
		start, end = end, start
	}
	editor.SetSelection(text.Range{Start: document.bytesToRune(start), End: document.bytesToRune(end)})
	m.linkCaretStart, m.linkCaretEnd = start, end
}
