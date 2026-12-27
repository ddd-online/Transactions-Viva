package notes

import (
	"time"

	"github.com/vivaui/viva/ui"

	"transactions/internal/components/layout"
	"transactions/internal/components/state"
	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
)

// The band over the note: the note's path when there is room, the paragraph
// and heading keys, the commands that put content at the caret, and the note's
// own menu.
const (
	// noteInfoWidth is the note-info dropdown's width: the three-character labels,
	// a minute-precision timestamp and one short gap between them.
	noteInfoWidth float32 = 188
	// noteInfoRowHeight is one pair of label and time in that dropdown.
	noteInfoRowHeight float32 = 34
	// blockKeysMinWidth is the least editor width that keeps the 正文 key, the
	// heading dropdown, 加粗 and 删除线. Below it the link key, the two text-mark
	// keys and the insert commands are the band's content.
	blockKeysMinWidth float32 = 820
	// bandControlHeight is the box of the band's type keys, the 28px key the rail's
	// header and the insert commands use.
	bandControlHeight float32 = 28
	// bandMarkSize is the mark inside an icon key: the 16px the application's icon
	// buttons and menu rows use, so the pilcrow, the heading letters and the rest
	// of the row read as one set.
	bandMarkSize float32 = 16
	// linkMarkSize is the link key's mark. The chain glyph fills its 24px box
	// corner to corner, so at bandMarkSize its ink stands a size head above the
	// keys beside it. At 14 its ink is 13px square: the picture key's frame, and
	// one step over the text-shaped marks rather than a head above them.
	linkMarkSize float32 = 14
	// bandRuleHeight is the hairline between the type keys and the insert commands.
	bandRuleHeight float32 = 24
)

// editorBand is the strip over the document: the directory toggle, then the
// type keys and the insert commands, then the note's own menu on the far edge.
func (m *Model) editorBand() {
	ui.Row().Height(layout.SectionHeaderHeight).FillWidth().PadX(layout.Inset).
		Items(ui.Center).Children(func() {
		m.railButton()
		// The note's menu reserves its dropdown's width on the trailing edge, so
		// the band mirrors it here and the centred commands land on the band's
		// own centre instead of 80px left of it. A narrow band skips the mirror:
		// the room it would take is the room the keys need.
		if m.showBlockCommands() {
			ui.Spacer().Width(noteInfoWidth - bandControlHeight).Grow(0).Shrink(0)
		}
		// The commands are the band's middle: the toggle keeps the leading edge
		// and the note's menu the trailing one, so the centred group sits on the
		// band's own centre.
		ui.Row().Grow(1).Basis(0).MinWidth(0).Items(ui.Center).
			Justify(ui.Center).Children(func() {
			m.linkButton()
			// A narrow band drops the kind keys; the two text-mark keys stay, beside
			// 链接 — the keys that act on a selection rather than on a block.
			if !m.showBlockCommands() {
				// A fixed gap, not a flexible one: a spacer that can grow eats the
				// row's spare width and pushes 加粗 away from 链接.
				ui.Spacer().Width(2).Grow(0).Shrink(0)
				m.boldKey()
				m.strikeKey()
			}
			// The link key acts on the selection while the rest insert a block,
			// so one hairline always stands after it; with the type keys gone (a
			// narrow editor) that hairline is what keeps 链接 and 加粗 from reading
			// as two of the insert keys.
			ui.Divider().Height(bandRuleHeight).MarginX(4)
			if m.showBlockCommands() {
				m.blockCommands()
				ui.Divider().Height(bandRuleHeight).MarginX(4)
			}
			ui.Row().Gap(2).Shrink(0).Items(ui.Center).Children(func() {
				m.iconButton("插入代码块", icons.Code, m.insertCodeBlock)
				m.iconButton("插入图片", icons.Image, m.pickPicture)
				m.iconButton("插入分隔线", icons.Minus, m.insertDivider)
				m.listButtons()
			})
		})
		m.noteInfoButton()
	})
}

// showBlockCommands reports whether the 正文 key and the heading dropdown fit
// beside the link key and the insert commands.
func (m *Model) showBlockCommands() bool {
	return m.bandWidth == 0 || m.bandWidth >= blockKeysMinWidth
}

// bandTypeCommand is the band's 正文 key: the one kind that is not a heading.
var bandTypeCommand = bodyCommand{label: "正文", kind: domain.NoteBlockText, icon: icons.Type}

// bandHeadingLevels are the five headings the band's dropdown offers: all of
// them, since the panel has room the row of keys never had.
var bandHeadingLevels = [5]bodyCommand{
	{label: "标题 1", kind: domain.NoteBlockHeading, level: 1, icon: icons.Heading1},
	{label: "标题 2", kind: domain.NoteBlockHeading, level: 2, icon: icons.Heading2},
	{label: "标题 3", kind: domain.NoteBlockHeading, level: 3, icon: icons.Heading3},
	{label: "标题 4", kind: domain.NoteBlockHeading, level: 4, icon: icons.Heading4},
	{label: "标题 5", kind: domain.NoteBlockHeading, level: 5, icon: icons.Heading5},
}

// bandHeadingMenuWidth is the heading dropdown's width: five 28px keys and the
// gaps between them, plus the menu's own 4px padding on each side.
const bandHeadingMenuWidth float32 = 5*bandControlHeight + 4*2 + 8

// blockCommands is the band's type group: the 正文 key, the heading dropdown and the
// two text-mark keys, 加粗 and 删除线 — the ways a run of the document is set. A code
// block is not convertible to prose, so the kind keys are disabled while the caret is
// in one; the text-mark keys are disabled wherever no selection of words can carry
// them.
func (m *Model) blockCommands() {
	locked := m.caretInCode()
	ui.Row().Shrink(0).Gap(2).Items(ui.Center).Children(func() {
		m.typeButton(bandTypeCommand, bandMarkSize, locked)
		m.headingButton(locked)
		m.boldKey()
		m.strikeKey()
	})
}

// headingButton is the band's 标题 dropdown. One fixed H sits on the key — the level
// it would set is the panel's business — and it wears the chosen kind's fill while
// the caret is in a heading. The panel it opens is the five levels as icon keys, the
// marks alone: the row has no room for names.
func (m *Model) headingButton(disabled bool) {
	theme := ui.PageTheme()
	level := m.caretHeadingLevel()
	// The key wears one fixed H: the level it would set is the dropdown's business,
	// so the band says "heading" rather than which one the caret happens to be in.
	mark := icons.LetterH
	button := ui.ButtonBase("标题").Size(bandControlHeight, bandControlHeight).
		Radius(theme.Metrics.RadiusControl).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Pressed(ui.Look{}.Background(state.Pressed(*theme))).
		Focus(ui.Look{}.Ring(2, theme.Ring)).
		Tooltip("标题").Shrink(0).Disabled(disabled)
	if level > 0 && !disabled {
		button = button.Background(theme.Accent).
			Hover(ui.Look{}.Background(theme.Accent.Over(theme.Hover))).
			Pressed(ui.Look{}.Background(theme.Accent.Over(state.Pressed(*theme))))
	}
	button.Children(func() {
		ui.Icon(mark).Size(bandMarkSize, bandMarkSize)
	})
	if button.Clicked() {
		m.headingMenu = !m.headingMenu
	}
	ui.Menu(button, &m.headingMenu, func(items *ui.MenuItems) {
		items.WidthRange(bandHeadingMenuWidth, bandHeadingMenuWidth)
		items.ContentPage(bandControlHeight, func(_ ui.Rect) {
			ui.Row().FillWidth().FillHeight().Gap(2).Items(ui.Center).Children(func() {
				for _, command := range bandHeadingLevels {
					m.headingChoice(command)
				}
			})
		})
	})
}

// headingChoice is one level in the dropdown: its mark alone, wearing the fill
// while the caret's block is already that level.
func (m *Model) headingChoice(command bodyCommand) {
	theme := ui.PageTheme()
	button := ui.ButtonBase(command.label).Size(bandControlHeight, bandControlHeight).
		Radius(theme.Metrics.RadiusControl).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Pressed(ui.Look{}.Background(state.Pressed(*theme))).
		Focus(ui.Look{}.Ring(2, theme.Ring)).
		Tooltip(command.label).Shrink(0)
	if m.caretHeadingLevel() == command.level {
		button = button.Background(theme.Accent).
			Hover(ui.Look{}.Background(theme.Accent.Over(theme.Hover))).
			Pressed(ui.Look{}.Background(theme.Accent.Over(state.Pressed(*theme))))
	}
	button.Children(func() {
		ui.Icon(command.icon).Size(bandMarkSize, bandMarkSize)
	})
	if button.Clicked() {
		m.setBlockType(command.kind, command.level)
		m.headingMenu = false
	}
}

// caretHeadingLevel is the level of the caret's block when it is a heading, or 0.
func (m *Model) caretHeadingLevel() int {
	index := m.caretBlock()
	if index < 0 || index >= len(m.draft.blocks()) {
		return 0
	}
	block := m.draft.blocks()[index]
	if block.Kind != domain.NoteBlockHeading {
		return 0
	}
	return block.Level
}

// listCommands are the two list kinds the band offers beside the insert
// commands: starting a list is part of writing the block, and the same chords
// (Primary+Alt+L / Primary+Alt+O) sit in both block menus.
var listCommands = []bodyCommand{
	{label: "无序列表", kind: domain.NoteBlockBullet, icon: icons.List},
	{label: "有序列表", kind: domain.NoteBlockOrdered, icon: icons.ListOrdered},
}

// listButtons are the two list kinds, right of the insert commands. They turn the
// caret's block into an item, wear the type keys' selected fill while it already
// is one, and are disabled in a code block, which cannot become a list.
func (m *Model) listButtons() {
	locked := m.caretInCode()
	for _, command := range listCommands {
		m.typeButton(command, bandMarkSize, locked)
	}
}

// caretInCode reports whether the caret's block is a code block. Code has no way
// back to prose, a heading or a list, so the band's kind keys are disabled while
// the caret is in one.
func (m *Model) caretInCode() bool {
	index := m.caretBlock()
	return index >= 0 && index < len(m.draft.blocks()) &&
		m.draft.blocks()[index].Kind == domain.NoteBlockCode
}

// typeButton is one kind in the band's set. It turns the caret's block into that
// kind and wears the selected fill while the block already is that kind.
func (m *Model) typeButton(command bodyCommand, size float32, disabled bool) {
	theme := ui.PageTheme()
	active := false
	if index := m.caretBlock(); index >= 0 {
		block := m.draft.blocks()[index]
		active = block.Kind == command.kind &&
			(command.kind != domain.NoteBlockHeading || block.Level == command.level)
	}
	button := ui.ButtonBase(command.label).Size(bandControlHeight, bandControlHeight).
		Radius(theme.Metrics.RadiusControl).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Pressed(ui.Look{}.Background(state.Pressed(*theme))).
		Focus(ui.Look{}.Ring(2, theme.Ring)).
		Tooltip(command.label).Shrink(0).Disabled(disabled)
	if active && !disabled {
		// The chosen kind keeps its wash under the pointer: the fill is a state, not
		// a hover that can wash it away.
		button = button.Background(theme.Accent).
			Hover(ui.Look{}.Background(theme.Accent.Over(theme.Hover))).
			Pressed(ui.Look{}.Background(theme.Accent.Over(state.Pressed(*theme))))
	}
	button.Children(func() {
		ui.Icon(command.icon).Size(size, size)
	})
	if button.Clicked() {
		m.setBlockType(command.kind, command.level)
	}
}

// setBlockType turns the caret's block into a text block or heading level.
func (m *Model) setBlockType(kind string, level int) {
	index := m.caretBlock()
	if index < 0 || index >= len(m.draft.blocks()) {
		return
	}
	m.applyBlockCommand(index, bodyCommand{kind: kind, level: level})
}

// noteInfoButton is the note's own "…" at the band's trailing edge. Its dropdown
// is metadata: two pairs of label and timestamp, quiet enough to read without
// competing with the document.
func (m *Model) noteInfoButton() {
	// A Menu opens from its anchor's start edge, and the trigger sits on the
	// band's end edge. The anchor is the same width as the menu and ends on the
	// trigger's right edge, so the panel's right edge lands there too instead of
	// running past it to the window.
	anchor := ui.Row().Width(noteInfoWidth).Shrink(0).Justify(ui.End).
		Items(ui.Center).Children(func() {
		button := m.iconButton("笔记信息", icons.EllipsisVertical, func() {
			m.noteMenu = !m.noteMenu
		})
		if m.noteMenu {
			// The trigger reads as on while its menu is open, as 搜索笔记 does.
			button.Background(state.Selected(*ui.PageTheme()))
		}
	})
	ui.Menu(anchor, &m.noteMenu, func(items *ui.MenuItems) {
		items.WidthRange(noteInfoWidth, noteInfoWidth)
		node, ok := m.nodes[m.selected]
		if !ok {
			return
		}
		noteInfoRow(items, "创建于", node.CreatedAt)
		noteInfoRow(items, "更新于", node.UpdatedAt)
		items.Separator()
		items.Sub("导出", func(export *ui.MenuItems) {
			for _, format := range domain.NoteExportFormats {
				if export.Item(format.Label()).Clicked() {
					m.startExport(format)
				}
			}
		})
	})
}

// startExport schedules the export after the menu's event pass. The save
// dialog is native and modal, so it must never run inside a paint.
func (m *Model) startExport(format domain.NoteExportFormat) {
	if m.cmds.ExportNote == nil || m.selected == "" || m.canvas == nil {
		return
	}
	m.noteMenu = false
	m.canvas.AfterPaint(func() { m.exportCurrent(format) })
}

// exportCurrent snapshots what is on screen — including edits the autosave
// pause has not written yet — and hands it to the shell. Exporting does not
// change the draft's dirty state and does not require a database write first.
func (m *Model) exportCurrent(format domain.NoteExportFormat) {
	if m.cmds.ExportNote == nil || m.selected == "" {
		return
	}
	node, ok := m.nodes[m.selected]
	if !ok || node.Kind != domain.NoteKindNote {
		return
	}
	node.Title = domain.NoteTitle(m.title.Text())
	blocks := append([]domain.NoteBlock(nil), m.draft.blocks()...)
	path, err := m.cmds.ExportNote(domain.Note{Node: node, Blocks: blocks}, format)
	if err != nil {
		m.report(err)
		return
	}
	if path != "" {
		m.toast("已导出到 " + path)
	}
}

// noteInfoRow adds one label and time to the note-info dropdown. It is a page
// row, not an item: there is nothing to choose, so the row does not light under
// the pointer and the keyboard never stops on it.
func noteInfoRow(items *ui.MenuItems, label string, at int64) {
	items.ContentPage(noteInfoRowHeight, func(_ ui.Rect) {
		// The menu's own padding is 4; another 4 puts the label on the same
		// inset as a menu item's text, so the row reads as this menu's own.
		ui.Row().FillWidth().FillHeight().PadX(4).Items(ui.Center).Children(func() {
			typography.Caption(label).Shrink(0)
			ui.Spacer()
			ui.Text(noteInfoTime(at)).FontSize(typography.SizeBody).Mono().
				Color(ui.PageTheme().PopoverForeground).Shrink(0)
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
	if m.draft.editor() == nil || len(m.draft.blocks()) == 0 {
		return -1
	}
	index, _ := m.draft.position(m.draft.editor().ByteOffset(m.draft.editor().Caret()))
	if index < 0 || index >= len(m.draft.blocks()) {
		return -1
	}
	return index
}
