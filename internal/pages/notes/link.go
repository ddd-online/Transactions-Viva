package notes

import (
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/floatingbar"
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

// linkEditorState is the link's menu: whether it is open, the link it edits, the
// point a right-click opened it at, and the two fields. The fields are drafts —
// the link takes them when the menu goes away.
type linkEditorState struct {
	open bool
	// wasOpen remembers the paint before, so a close can tell it apart from the
	// menu never having been open.
	wasOpen bool
	// skip keeps a close from writing the drafts over a change an action made.
	skip  bool
	block int
	link  int
	// at is where the press opened the menu; the panel hangs from it.
	at     gfx.Point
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

// canMakeLink reports whether the 链接 key has work to do: a non-empty selection
// in one block that can hold a link, which is not a link already — editing a link
// is a right-click on its words.
func (m *Model) canMakeLink() bool {
	if _, _, _, ok := m.selectionSpan(); !ok {
		return false
	}
	_, _, inside := m.linkAtSelection()
	return !inside
}

// linkCommand is the 链接 key on the band and on the floating bar. A selection
// becomes a link at once: its own words are the address until it is pointed
// somewhere, so marking a link is one press and opens no dialog. The selection
// stays on the new link. A selection that already is a link has nothing to make:
// editing it is a right-click on its words.
func (m *Model) linkCommand() {
	block, start, end, ok := m.selectionSpan()
	if !ok {
		return
	}
	if _, _, inside := m.linkAtSelection(); inside {
		return
	}
	target := m.draft.document.blocks[block].Text[start:end]
	m.draft.step()
	if !m.draft.document.setLink(block, start, end, target) {
		return
	}
	from := m.draft.document.blockStart(block)
	m.draft.document.selectRange(from+start, from+end)
	m.bodyLayout = bodyLayout{}
	m.edited()
}

// openLinkEditor opens the link's menu at a point, the way a right-click on its
// words does: the fields hold the link as it is now and the panel hangs from the
// press.
func (m *Model) openLinkEditor(block, link int, at gfx.Point) {
	if block < 0 || block >= len(m.draft.document.blocks) {
		return
	}
	if m.linkEditor.open {
		// Another link's menu is open: its drafts take effect before this one
		// replaces it.
		m.applyLinkEditor()
		m.linkEditor.open = false
	}
	one := m.draft.document.blocks[block]
	if link < 0 || link >= len(one.Links) {
		return
	}
	linkRange := one.Links[link]
	m.linkEditor = linkEditorState{open: true, block: block, link: link, at: at, wasOpen: true}
	m.linkEditor.anchor.SetText(one.Text[linkRange.Start:linkRange.End])
	m.linkEditor.target.SetText(linkRange.Target)
}

// settleLinkEditor applies the menu's drafts when it closes: an outside press,
// Escape or another menu takes the panel away, and the link takes what the fields
// held. A change an action already made set skip, so its result stands.
func (m *Model) settleLinkEditor() {
	editor := &m.linkEditor
	if editor.open {
		editor.wasOpen = true
		return
	}
	if !editor.wasOpen {
		return
	}
	skip := editor.skip
	editor.wasOpen, editor.skip = false, false
	if !skip {
		m.applyLinkEditor()
	}
	editor.block, editor.link = -1, -1
}

// applyLinkEditor writes the fields onto the link. An anchor of blanks leaves the
// link exactly as it was: an emptied field is not how a link is dropped (剪切,
// 删除 and 转换为文本 are).
func (m *Model) applyLinkEditor() {
	editor := &m.linkEditor
	if editor.block < 0 || editor.block >= len(m.draft.document.blocks) {
		return
	}
	one := m.draft.document.blocks[editor.block]
	if editor.link < 0 || editor.link >= len(one.Links) {
		return
	}
	anchor := editor.anchor.Text()
	if strings.TrimSpace(anchor) == "" {
		return
	}
	target := strings.TrimSpace(editor.target.Text())
	current := one.Links[editor.link]
	if target == current.Target && anchor == one.Text[current.Start:current.End] {
		return
	}
	m.draft.step()
	m.draft.document.setLinkTarget(editor.block, editor.link, target)
	m.draft.document.setLinkAnchor(editor.block, editor.link, anchor)
	m.bodyLayout = bodyLayout{}
	m.focusBody = true
	m.edited()
}

// afterLinkChange closes the menu after an action already changed the document:
// the drafts must not be written over that change.
func (m *Model) afterLinkChange() {
	m.linkEditor.open = false
	m.linkEditor.skip = true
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
		m.linkEditor.open = false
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
		m.linkEditor.open = false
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

// linkBar is the floating bar over a selection: one key that makes the selection
// a link. The bar itself is the shared floating toolbar; the page only says where
// the selection is. Over a link there is nothing to make, so the bar is gone and
// the link is edited by a right-click; while the menu is open the bar's surface
// stays declared and empty.
func (m *Model) linkBar(c ui.C) {
	show := m.canMakeLink()
	if !show && !m.linkEditor.open {
		return
	}
	anchor, ok := m.selectionAnchor()
	if !ok {
		return
	}
	floatingbar.Show(c, floatingbar.Spec{Anchor: anchor, Viewport: m.bodyPane, Visible: show && !m.linkEditor.open},
		[]floatingbar.Item{{Label: "链接", Icon: icons.Link, Size: linkMarkSize, Action: m.linkCommand}})
}

// selectionAnchor is the selection's box in window pixels: from the first line's
// start to the last line's end, one line tall at least. The bar is placed against
// it.
func (m *Model) selectionAnchor() (gfx.Rect, bool) {
	start, end, ok := m.selectionPoints()
	if !ok {
		return gfx.Rect{}, false
	}
	left, right := start.X, end.X
	if right < left {
		left, right = right, left
	}
	return gfx.Rect{X: left, Y: start.Y, Width: max(1, right-left), Height: max(1, end.Y-start.Y)}, true
}

// linkPopupAnchorRect is where the menu hangs from: the point of the press that
// opened it, like a context menu.
func (m *Model) linkPopupAnchorRect() gfx.Rect {
	at := m.linkEditor.at
	if at.X == 0 && at.Y == 0 {
		return gfx.Rect{X: m.bodyPane.X + 16, Y: m.bodyPane.Y + 16, Width: 1, Height: 1}
	}
	return gfx.Rect{X: at.X, Y: at.Y, Width: 1, Height: 1}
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
	enabled := m.canMakeLink()
	const label = "链接"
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
		m.linkCommand()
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
