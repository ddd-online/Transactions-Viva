// Package selectbox wraps ui.Select and ui.Combobox for the application.
//
// Viva keys a Select's state — the open list, the highlighted option — by the
// address of the value it edits. A caller that hands it a temporary (a copy of a
// record's tag, a computed page size) gives it a fresh address every paint, and
// the list closes on the paint it opened in: the dropdown looks dead. Every
// caller in this application therefore points a Select at a field of the page,
// the store or the dialog state, and never at a local.
package selectbox

import "github.com/vivaui/viva/ui"

// Combo is ui.Combobox with the same entrance guard as Select, for the same
// reason: the list's 8 px slide would otherwise be applied to everything painted
// after the field.
func Combo[T comparable](value *T, choices []T, nameOf func(T) string, label string) ui.Box {
	box := ui.Combobox(value, choices, nameOf, label)
	if _, open := box.Popup(); open {
		box.DrawOver(func(d *ui.DrawContext) { d.Canvas.EndPresence() })
	}
	return box
}

// Select is ui.Select with the entrance of its open list kept to the list, and
// with an empty list disabled.
//
// Viva paints no list at all for a Select with no choices: the field looks ready
// and every press is ignored. Disabling it is the honest state; the caller's
// placeholder should say why (选择模板 becomes 还没有模板 in the record dialog).
//
// The framework begins that entrance in the select's paint and never ends it
// (see the gap noted in docs/architecture.md): the next EndPresence of the frame
// — a dialog's, which runs once its whole body is painted — then closes the
// list's group, so the list's 8 px slide is applied to everything painted after
// the select. A Select in a form row made the rest of the dialog jump for a
// frame each time the list opened.
//
// DrawOver runs once the select itself is painted, which is where the group
// belongs; ending it there keeps the motion on the list and leaves the page
// still. Remove this wrapper when the framework ends the group itself.
func Select[T comparable](value *T, choices []T, label func(T) string, opts ...ui.Option) ui.Box {
	box := ui.Select(value, choices, label, opts...)
	if len(choices) == 0 {
		box = box.Disabled(true)
	}
	if _, open := box.Popup(); open {
		box.DrawOver(func(d *ui.DrawContext) { d.Canvas.EndPresence() })
	}
	return box
}
