package notes

import (
	"slices"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/breadcrumb"
	"transactions/internal/components/layout"
	"transactions/internal/components/state"
	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
)

// The band under the title. The title band says which note is open; this one says
// where that note lives, and what kind of block the caret is writing in — the two
// questions the body cannot answer about itself while a document is open.
const (
	// bandControlHeight is the box of the band's commands. It is the 28px icon key
	// the rail's header uses, so the two bands' controls sit on one line even
	// though their bands are in different columns.
	bandControlHeight float32 = 28
	// bandMarkSize is the mark inside a band key, and paragraphMarkSize the pilcrow's.
	// The pilcrow's ink fills its box while the H marks are capitals floating in
	// theirs, so the same 15px point made the paragraph the heaviest of the four and
	// the default read as the exception; at the caption step it weighs like its
	// neighbours, and it is the same glyph the grip and the menus print.
	bandMarkSize      float32 = 15
	paragraphMarkSize float32 = 12
	// bandRuleHeight is the hairline that separates the kind of the block from the
	// two blocks a note adds. It is the page bands' own separator height.
	bandRuleHeight float32 = 24
	// pathMinWidth is the least room the band keeps for the path: three short names
	// fit, so a narrow window slides the block commands off the band's centre line
	// instead of cutting the folders a note lives in down to their first glyph.
	pathMinWidth float32 = 200
	// noteInfoWidth is the note-info dropdown's width: the three-character labels,
	// a minute-precision timestamp and one short gap between them.
	noteInfoWidth float32 = 188
	// noteInfoRowHeight is one pair of label and time in that dropdown.
	noteInfoRowHeight float32 = 34
)

// editorBand is the strip under the title: where the note lives on the left, the
// commands that change the block being written in the middle, and the note's own
// menu at the far right.
//
// The three columns weigh the same, so the commands sit on the band's centre line
// while the path fits in its half; the path's column keeps a floor below that, so
// the path is the last thing to give up its names when the window narrows.
func (m *Model) editorBand(c ui.C) {
	ui.Row(c).Height(layout.SectionHeaderHeight).FillWidth().PadX(layout.Inset).
		Items(ui.Center).Children(func() {
		ui.Row(c).Grow(1).Basis(0).MinWidth(pathMinWidth).Items(ui.Center).Children(func() {
			breadcrumb.Path(c, m.breadcrumbNames())
		})
		m.blockCommands(c)
		ui.Row(c).Grow(1).Basis(0).Justify(ui.End).Items(ui.Center).Children(func() {
			m.noteInfoButton(c)
		})
	})
}

// noteInfoButton is the note's own "…" at the band's trailing edge. Its dropdown
// is metadata, so it carries no actions yet: two pairs of label and timestamp,
// quiet enough to read without competing with the document.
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

// bandCommands is the band's own action table: the kinds it offers, all turned
// on the block at the caret through the same document action the two menus use.
var bandCommands = []bodyCommand{
	{label: "正文", kind: domain.NoteBlockText, icon: icons.Pilcrow},
	{label: "标题 1", kind: domain.NoteBlockHeading, level: 1, icon: icons.Heading1},
	{label: "标题 2", kind: domain.NoteBlockHeading, level: 2, icon: icons.Heading2},
	{label: "标题 3", kind: domain.NoteBlockHeading, level: 3, icon: icons.Heading3},
}

// blockCommands is the band's middle: the kinds the block can take, then the picture
// and the rule a note adds rather than converts. The hairline keeps "what this block
// is" apart from "what goes into the note", the way a page band separates the ledger
// from the page's own filters.
func (m *Model) blockCommands(c ui.C) {
	ui.Row(c).Shrink(0).Gap(2).Items(ui.Center).Children(func() {
		// One kind of one block: the four keys are one stop of Tab and the arrows
		// move between them, as the buttons of a toolbar do natively. Six stops here
		// would make the keyboard walk every kind before it reached the text.
		ui.Row(c).Shrink(0).Gap(2).Items(ui.Center).FocusGroup(ui.FocusHorizontal).Children(func() {
			for _, command := range bandCommands {
				size := paragraphMarkSize
				if command.kind == domain.NoteBlockHeading {
					size = bandMarkSize
				}
				m.typeButton(c, command.kind, command.level, command.icon, size, command.label)
			}
		})
		ui.Divider(c).Height(bandRuleHeight).MarginX(4)
		m.iconButton(c, "插入图片", icons.Image, m.pickPicture)
		m.iconButton(c, "插入分隔线", icons.Minus, m.insertDivider)
	})
}

// typeButton is one kind in the band's set: it turns the block the caret is in into
// its kind, and it wears the selected fill while the caret is in that kind, so the
// band answers "what is this line" as well as "make it that".
//
// The set stops at level 3: deeper headings are a rarer hand and stay in the grip's
// menu and the "/" menu, which list all five levels and their chords.
func (m *Model) typeButton(c ui.C, kind string, level int, icon gfx.Icon, size float32, label string) {
	theme := c.Theme()
	active := false
	if index := m.caretBlock(); index >= 0 {
		block := m.draft.document.blocks[index]
		active = block.Kind == kind && (kind != domain.NoteBlockHeading || block.Level == level)
	}
	button := ui.ButtonBase(c, label).Size(bandControlHeight, bandControlHeight).
		Radius(theme.Metrics.RadiusControl).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Pressed(ui.Look{}.Background(state.Pressed(*theme))).
		Focus(ui.Look{}.Ring(2, theme.Ring)).
		Tooltip(label).Shrink(0)
	if active {
		// The chosen kind keeps its wash under the pointer: the fill is a state, not
		// a hover that can wash it away.
		button = button.Background(theme.Accent).
			Hover(ui.Look{}.Background(theme.Accent.Over(theme.Hover))).
			Pressed(ui.Look{}.Background(theme.Accent.Over(state.Pressed(*theme))))
	}
	button.Children(func() {
		ui.Icon(c, icon).Size(size, size)
	})
	if button.Clicked() {
		m.setBlockType(kind, level)
	}
}

// setBlockType turns the block the caret is in into a text block or a heading level.
// Its words stay where they are — only the block's shape changes — and the switch is
// the same one undo step the grip menu's 转为 row records.
//
// The note takes the keyboard back whether or not the block already had this kind:
// a key is a keyboard detour, and pressing the one already lit must not leave the
// focus ring on a button the writer then types into.
func (m *Model) setBlockType(kind string, level int) {
	index := m.caretBlock()
	if index < 0 || index >= len(m.draft.document.blocks) {
		return
	}
	m.applyBlockCommand(index, bodyCommand{kind: kind, level: level})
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

// breadcrumbNames is where the note lives: the folders that hold it from the root
// down, then the note itself. The note's name is the draft in the title field and
// not the title last saved, so the band renames as the note is named.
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
