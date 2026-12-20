// Package linkmenu is the panel that edits one text link: the address and the
// words it covers as labeled fields — each with a small key that copies it — then
// a hairline and the actions that act on the link. It is the shape a link's menu
// takes: the caller owns the popover, its placement and when the fields take
// effect; this package owns the content.
package linkmenu

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/state"
	"transactions/internal/components/typography"
	"transactions/internal/icons"
)

const (
	// copyKeySize is the box of the small key beside a field's label.
	copyKeySize float32 = 20
	// copyMarkSize is its copy glyph.
	copyMarkSize float32 = 12
	// rowHeight is one action row's height.
	rowHeight float32 = 32
	// rowMarkSize is an action's icon.
	rowMarkSize float32 = 16
)

// Fields are the two values the panel edits.
type Fields struct {
	// Target is the address the link opens.
	Target *ui.Field
	// Anchor is the words the link covers.
	Anchor *ui.Field
}

// Actions are what the key beside a label and each row does.
type Actions struct {
	// CopyTarget copies the address; it is the key beside 链接.
	CopyTarget func()
	// CopyAnchor copies the words; it is the key beside 锚文本 and the 复制 row.
	CopyAnchor func()
	Cut        func()
	Delete     func()
	// ToText drops the link and keeps its words.
	ToText func()
}

// Body declares the panel's content in the caller's popover.
func Body(fields Fields, actions Actions) {
	ui.Column().Gap(10).Children(func() {
		fieldBlock("链接", fields.Target, "复制链接", actions.CopyTarget)
		fieldBlock("锚文本", fields.Anchor, "复制锚文本", actions.CopyAnchor)
		ui.Divider()
		actionRow("复制", icons.Copy, false, actions.CopyAnchor)
		actionRow("剪切", icons.Scissors, false, actions.Cut)
		actionRow("删除", icons.Trash2, true, actions.Delete)
		toTextRow(actions.ToText)
	})
}

// fieldBlock is one label, its copy key and the field itself.
func fieldBlock(label string, field *ui.Field, copyLabel string, copy func()) {
	ui.Row().Gap(2).Items(ui.Center).Children(func() {
		typography.Caption(label)
		copyKey(copyLabel, copy)
	})
	ui.TextField(field, label, "").FillWidth()
}

// copyKey is the small key beside a label: it copies that field's value.
func copyKey(label string, action func()) {
	theme := ui.PageTheme()
	key := ui.ButtonBase(label).Size(copyKeySize, copyKeySize).
		Radius(theme.Metrics.RadiusItem()).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Pressed(ui.Look{}.Background(state.Pressed(*theme))).
		Focus(ui.Look{}.Ring(2, theme.Ring)).
		Tooltip(label).Shrink(0)
	key.Children(func() {
		ui.Icon(icons.Copy).Size(copyMarkSize, copyMarkSize).Color(theme.MutedForeground)
	})
	if key.Clicked() {
		action()
	}
}

// actionRow is one full-width row: an icon, a name, and the whole row pressable.
// A destructive row wears the danger colour, as every destructive row does.
func actionRow(label string, icon gfx.Icon, destructive bool, action func()) {
	theme := ui.PageTheme()
	color := theme.Foreground
	if destructive {
		color = theme.Danger
	}
	row := ui.ButtonBase(label).FillWidth().Height(rowHeight).
		Radius(theme.Metrics.RadiusItem()).PadX(6).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Pressed(ui.Look{}.Background(state.Pressed(*theme))).
		Focus(ui.Look{}.Ring(2, theme.Ring))
	row.Children(func() {
		ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() {
			ui.Icon(icon).Size(rowMarkSize, rowMarkSize).Color(color)
			ui.Text(label).FontSize(typography.SizeBody).Color(color)
			ui.Spacer()
		})
	})
	if row.Clicked() {
		action()
	}
}

// toTextRow is 转换为文本 with the word the action leaves behind set in bold, as
// the menu says what it turns the link into. It is destructive-looking in
// reverse: the link goes, the words stay. Its T is the full-size Type glyph: it
// stands with the row's pictorial icons (copy, scissors, bin), not with the
// H1–H5 marks the type menus use, so it keeps their size.
func toTextRow(action func()) {
	theme := ui.PageTheme()
	row := ui.ButtonBase("转换为文本").FillWidth().Height(rowHeight).
		Radius(theme.Metrics.RadiusItem()).PadX(6).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Pressed(ui.Look{}.Background(state.Pressed(*theme))).
		Focus(ui.Look{}.Ring(2, theme.Ring))
	row.Children(func() {
		ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() {
			ui.Icon(icons.Type).Size(rowMarkSize, rowMarkSize).Color(theme.Foreground)
			ui.Text("转换为").FontSize(typography.SizeBody).Color(theme.Foreground)
			ui.Text("文本").FontSize(typography.SizeBody).Color(theme.Foreground).Bold()
			ui.Spacer()
		})
	})
	if row.Clicked() {
		action()
	}
}
