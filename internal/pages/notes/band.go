package notes

import (
	"slices"
	"time"

	"github.com/vivaui/viva/ui"

	"transactions/internal/components/breadcrumb"
	"transactions/internal/components/layout"
	"transactions/internal/components/state"
	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
)

// The band under the title. It no longer carries the note's path or the block
// type keys: the tree says where the note lives, and the block menus change what
// the caret's block is. The band now holds only the note's insert commands and
// its metadata menu.
const (
	// noteInfoWidth is the note-info dropdown's width: the three-character labels,
	// a minute-precision timestamp and one short gap between them.
	noteInfoWidth float32 = 188
	// noteInfoRowHeight is one pair of label and time in that dropdown.
	noteInfoRowHeight float32 = 34
	// pathMinWidth is the least editor width that keeps the breadcrumb. Below it
	// the insert keys and the note menu are the band's only content.
	pathMinWidth float32 = 680
)

// editorBand is the strip under the title: where the note lives, then the three
// insert commands, then the note's own menu. The path keeps its column while the
// editor is wide enough; below pathMinWidth it steps aside so the commands and
// the menu never collide.
func (m *Model) editorBand(c ui.C) {
	ui.Row(c).Height(layout.SectionHeaderHeight).FillWidth().PadX(layout.Inset).
		Items(ui.Center).Children(func() {
		if m.showBreadcrumb() {
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Items(ui.Center).Children(func() {
				breadcrumb.Path(c, m.breadcrumbNames()).Grow(1)
			})
			ui.Spacer(c).Width(16).Shrink(0)
		}
		ui.Row(c).Gap(2).Shrink(0).Items(ui.Center).Children(func() {
			m.iconButton(c, "插入代码块", icons.Code, m.insertCodeBlock)
			m.iconButton(c, "插入图片", icons.Image, m.pickPicture)
			m.iconButton(c, "插入分隔线", icons.Minus, m.insertDivider)
		})
		ui.Spacer(c)
		m.noteInfoButton(c)
	})
}

// showBreadcrumb reports whether the band has room for the note's path. The
// first paint, before the body has measured the pane, keeps it; the next paint
// hides it when the measured width is below the floor.
func (m *Model) showBreadcrumb() bool {
	return m.bandWidth == 0 || m.bandWidth >= pathMinWidth
}

// breadcrumbNames is where the note lives: the folders that hold it from the
// root down, then the note itself. The note's name is the draft in the title
// field and not the title last saved, so the band renames as the note is named.
func (m *Model) breadcrumbNames() []string {
	if m.selected == "" {
		return nil
	}
	node, ok := m.nodes[m.selected]
	if !ok {
		return nil
	}
	names := []string{domain.NoteDisplayTitle(m.titleText)}
	// A folder never holds itself: the walk stops at the root, and the depth guard
	// keeps a malformed parent chain from spinning the paint.
	for depth := 0; node.ParentID != "" && depth < len(m.nodes); depth++ {
		parent, ok := m.nodes[node.ParentID]
		if !ok {
			break
		}
		node = parent
		if name := m.rowName(node); name != "" {
			names = append(names, name)
		}
	}
	slices.Reverse(names)
	return names
}

// noteInfoButton is the note's own "…" at the band's trailing edge. Its dropdown
// is metadata: two pairs of label and timestamp, quiet enough to read without
// competing with the document.
func (m *Model) noteInfoButton(c ui.C) {
	// A Menu opens from its anchor's start edge, and the trigger sits on the
	// band's end edge. The anchor is the same width as the menu and ends on the
	// trigger's right edge, so the panel's right edge lands there too instead of
	// running past it to the window.
	anchor := ui.Row(c).Width(noteInfoWidth).Shrink(0).Justify(ui.End).
		Items(ui.Center).Children(func() {
		button := m.iconButton(c, "笔记信息", icons.EllipsisVertical, func() {
			m.noteMenu = !m.noteMenu
		})
		if m.noteMenu {
			// The trigger reads as on while its menu is open, as 搜索笔记 does.
			button.Background(state.Selected(*c.Theme()))
		}
	})
	ui.Menu(c, anchor, &m.noteMenu, func(items *ui.MenuItems) {
		items.WidthRange(noteInfoWidth, noteInfoWidth)
		node, ok := m.nodes[m.selected]
		if !ok {
			return
		}
		noteInfoRow(items, "创建于", node.CreatedAt)
		noteInfoRow(items, "更新于", node.UpdatedAt)
	})
}

// noteInfoRow adds one label and time to the note-info dropdown. It is a page
// row, not an item: there is nothing to choose, so the row does not light under
// the pointer and the keyboard never stops on it.
func noteInfoRow(items *ui.MenuItems, label string, at int64) {
	items.ContentPage(noteInfoRowHeight, func(c ui.C, _ ui.Rect) {
		// The menu's own padding is 4; another 4 puts the label on the same
		// inset as a menu item's text, so the row reads as this menu's own.
		ui.Row(c).FillWidth().FillHeight().PadX(4).Items(ui.Center).Children(func() {
			typography.Caption(c, label).Shrink(0)
			ui.Spacer(c)
			ui.Text(c, noteInfoTime(at)).FontSize(typography.SizeBody).Mono().
				Color(c.Theme().PopoverForeground).Shrink(0)
		})
	})
}

// noteInfoTime is a note timestamp as the dropdown reads it. An absent one is a
// dash rather than the epoch, so a half-imported note never claims 1970.
func noteInfoTime(at int64) string {
	if at <= 0 {
		return "—"
	}
	return time.Unix(at, 0).Format("2006-01-02 15:04")
}

// caretBlock is the block the caret is in, or -1 when no body holds a caret.
func (m *Model) caretBlock() int {
	if m.draft.document.editor == nil || len(m.draft.document.blocks) == 0 {
		return -1
	}
	index, _ := m.draft.document.position(m.draft.document.editor.ByteOffset(m.draft.document.editor.Caret()))
	if index < 0 || index >= len(m.draft.document.blocks) {
		return -1
	}
	return index
}
