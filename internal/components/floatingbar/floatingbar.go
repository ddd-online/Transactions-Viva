// Package floatingbar is the toolbar that floats over a selection: a rounded
// panel of icon keys, with a hairline between the groups of them.
//
// It is the shape a text selection gets its commands from: the page says where
// the selection is and which box the bar must stay inside, and the bar places
// itself above the selection (below it when the top of the box is taken), kept
// inside the box and away from its sides. One group per slice of items: a slice
// shows a hairline before it, so a bar with two kinds of commands reads as two
// groups.
package floatingbar

import (
	vivacomponents "github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components"
)

const (
	// KeySize is the box of one key and of the mark inside it.
	KeySize float32 = 28
	// markSize is the icon's box in a key.
	markSize float32 = 16
	// inset is the panel's air around the keys.
	inset float32 = 6
	// keyGap is the air between two keys of one group.
	keyGap float32 = 2
	// groupGap is the air on each side of the hairline between groups.
	groupGap float32 = 6
	// hairlineHeight is the line between groups.
	hairlineHeight float32 = 20
	// Height is the panel's height: one key and the panel's air above and below.
	Height float32 = KeySize + 2*inset
	// edge is how far the panel keeps from the viewport's sides.
	edge float32 = 8
	// offset is the air between the panel and the selection.
	offset float32 = 8
)

// Item is one key of the bar.
type Item struct {
	// Label is the key's accessible name and its tooltip.
	Label string
	Icon  gfx.Icon
	// Size is the mark's box; zero uses the bar's 16. A glyph that fills its box
	// corner to corner (the link chain) is drawn one step smaller, so it matches
	// the keys beside it.
	Size   float32
	Action func()
}

// Spec is where the bar points and the box it must stay inside, in window pixels.
type Spec struct {
	// Anchor is what the bar points at: the selection's box.
	Anchor gfx.Rect
	// Viewport is the box the bar must stay inside — the editor's pane.
	Viewport gfx.Rect
	// Visible false keeps the panel's surface declared and empty. A surface that
	// disappears in the frame another popup appears would leave its last pixels
	// in the composite, so hiding the bar keeps its box alive for one more frame.
	Visible bool
}

// Width is the panel's width for the given groups: their keys, the air between
// them and the hairlines between groups. An empty group takes no room.
func Width(groups ...[]Item) float32 {
	keys, sections := 0, 0
	for _, group := range groups {
		if len(group) == 0 {
			continue
		}
		keys += len(group)
		sections++
	}
	if keys == 0 {
		return 0
	}
	width := 2*inset + float32(keys)*KeySize + float32(keys-sections)*keyGap
	width += float32(sections-1) * (2*groupGap + 1)
	return width
}

// Rect places a panel of the given width for a spec: centred over the anchor,
// above it, or under it when the top of the viewport leaves no room; never past
// the viewport's sides.
func Rect(spec Spec, width float32) gfx.Rect {
	rect := gfx.Rect{Width: width, Height: Height}
	left := spec.Viewport.X + edge
	right := spec.Viewport.X + spec.Viewport.Width - width - edge
	centre := spec.Anchor.X + spec.Anchor.Width/2 - width/2
	switch {
	case right < left:
		rect.X = left
	case centre < left:
		rect.X = left
	case centre > right:
		rect.X = right
	default:
		rect.X = centre
	}
	rect.Y = spec.Anchor.Y - Height - offset
	if rect.Y < spec.Viewport.Y+edge {
		rect.Y = spec.Anchor.Y + spec.Anchor.Height + offset
	}
	if bottom := spec.Viewport.Y + spec.Viewport.Height - edge; rect.Y+Height > bottom {
		rect.Y = max(spec.Viewport.Y+edge, bottom-Height)
	}
	return rect
}

// Show draws the bar. The groups are drawn left to right with a hairline between
// them; an empty group is skipped. With Visible false the panel's box is declared
// and left empty.
func Show(c ui.C, spec Spec, groups ...[]Item) {
	width := Width(groups...)
	if width <= 0 {
		return
	}
	rect := Rect(spec, width)
	theme := c.Theme()
	// The bar is a floating panel like the menus, so it takes the popup recipe's
	// surface and elevation rather than a fill of its own.
	look := vivacomponents.PopupRecipe(*theme)
	ui.Overlay(c, ui.OverlaySpec{Band: ui.LayerPaneChrome, Bounds: rect}).Children(func() {
		if !spec.Visible {
			return
		}
		ui.Row(c).FillWidth().FillHeight().Pad(inset).Gap(0).Items(ui.Center).
			Radius(look.Radius).Background(look.Fill).Border(1, look.Border).
			Shadow(look.Shadow).Children(func() {
			drawn := false
			for _, group := range groups {
				if len(group) == 0 {
					continue
				}
				if drawn {
					ui.Divider(c).Height(hairlineHeight).MarginX(groupGap)
				}
				drawn = true
				for index, item := range group {
					if index > 0 {
						ui.Spacer(c).Width(keyGap)
					}
					size := item.Size
					if size <= 0 {
						size = markSize
					}
					components.IconKeySized(c, item.Label, item.Icon, size, item.Action)
				}
			}
		})
	})
}
