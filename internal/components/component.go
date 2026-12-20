// Package components holds the UI pieces shared by more than one page: the
// pending/empty state, and later the page header and table cells. A piece only
// one page uses belongs in that page's controls subpackage instead
// (internal/pages/<page>/controls).
//
// A component here is an ordinary page function — func Name(...) ui.Box —
// and never owns a Box or goroutine past the paint.
package components

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/state"
	"transactions/internal/components/typography"
)

// IconKey is one bare icon command: the 28px key a rail header or a toolbar puts
// beside its title — the theme's control corner, the pointer wash, the keyboard ring,
// a 16px mark and the command's name as its tooltip. action runs when the key is
// clicked; the box comes back so a command that can be on can paint its own
// background.
//
// The diary rail and the notes page both keep their commands this way, so the two
// headers cannot drift apart.
func IconKey(label string, icon gfx.Icon, action func()) ui.Box {
	return IconKeySized(label, icon, 16, action)
}

// IconKeySized is IconKey with a mark of its own size: a glyph that fills its box
// corner to corner reads a size larger than the rest of the set, so it takes one
// step down.
func IconKeySized(label string, icon gfx.Icon, size float32, action func()) ui.Box {
	theme := ui.PageTheme()
	button := ui.ButtonBase(label).Size(28, 28).
		Radius(theme.Metrics.RadiusControl).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Pressed(ui.Look{}.Background(state.Pressed(*theme))).
		Focus(ui.Look{}.Ring(2, theme.Ring)).
		Tooltip(label)
	button.Children(func() {
		ui.Icon(icon).Size(size, size)
	})
	if button.Clicked() {
		action()
	}
	return button
}

// Pending is the honest state of a screen whose structure exists but whose
// content has not been implemented yet. It names what will live there, so the
// scaffold never pretends to be existing data.
func Pending(title, note string) {
	metrics := ui.PageTheme().Metrics
	ui.Column().Grow(1).FillWidth().Pad(metrics.PadSurface * 2).Gap(metrics.GapItem).Center().Children(func() {
		typography.Title(title).TextCenter()
		typography.BodyParagraph(note, 4).Muted().TextCenter()
	})
}
