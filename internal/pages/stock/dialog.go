package stock

import (
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/typography"
)

// dialog is one modal of a stock screen: whether it is open and the error line
// under its fields. Opening clears the last message and closing drops it, so a
// dialog never reopens on yesterday's error; the screens keep their own fields.
type dialog struct {
	open  bool
	error string
}

// begin opens the dialog with no error left over.
func (d *dialog) begin() {
	d.open, d.error = true, ""
}

// close shuts it and drops the error line.
func (d *dialog) close() {
	d.open, d.error = false, ""
}

// fail puts the message under the fields and keeps the dialog open.
func (d *dialog) fail(message string) {
	d.error = message
}

// dialogGroup is every dialog a screen can open, declared once by the screen, so
// leaving it closes them all without a second list that is easy to forget.
type dialogGroup []*dialog

func (g *dialogGroup) add(dialogs ...*dialog) {
	*g = append(*g, dialogs...)
}

// closeAll shuts every dialog the screen declared.
func (g dialogGroup) closeAll() {
	for _, d := range g {
		d.close()
	}
}

// dialogError paints a dialog's error line, or nothing when it has none.
func dialogError(c ui.C, message string) {
	if message == "" {
		return
	}
	typography.Caption(c, message).Color(c.Theme().Danger)
}

// dialogAction is the primary button of a dialog footer. A destructive action
// (删除) keeps the red button, so it is part of the same convention.
type dialogAction struct {
	label  string
	danger bool
	run    func()
}

// dialogFooter is the footer every stock dialog shares: 取消 beside the primary
// action, in that order.
func dialogFooter(c ui.C, primary dialogAction, cancel func()) {
	if ui.Button(c, "取消").Outline().Clicked() {
		cancel()
	}
	button := ui.Button(c, primary.label)
	if primary.danger {
		button = button.Destructive()
	}
	if button.Clicked() {
		primary.run()
	}
}
