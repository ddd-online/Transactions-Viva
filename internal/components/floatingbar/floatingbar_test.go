package floatingbar

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/icons"
	"transactions/internal/pages/pagetest"
)

// TestWidth: the panel is its keys, the air between them, the air around the
// hairlines and the panel's inset; an empty group takes nothing.
func TestWidth(t *testing.T) {
	one := []Item{{Label: "一"}}
	two := []Item{{Label: "一"}, {Label: "二"}}
	cases := []struct {
		name   string
		groups [][]Item
		want   float32
	}{
		{"one key", [][]Item{one}, 2*inset + KeySize},
		{"two keys in one group", [][]Item{two}, 2*inset + 2*KeySize + keyGap},
		{"two groups", [][]Item{one, one}, 2*inset + 2*KeySize + 2*groupGap + 1},
		{"an empty group is skipped", [][]Item{one, nil, one}, 2*inset + 2*KeySize + 2*groupGap + 1},
		{"nothing", nil, 0},
	}
	for _, test := range cases {
		if got := Width(test.groups...); got != test.want {
			t.Errorf("%s: Width = %v, want %v", test.name, got, test.want)
		}
	}
}

// TestRect: the bar centres over the anchor, sits above it, flips below when the
// top leaves no room, and stays inside the viewport's sides.
func TestRect(t *testing.T) {
	viewport := gfx.Rect{X: 100, Y: 80, Width: 600, Height: 400}
	const width = 100
	cases := []struct {
		name   string
		anchor gfx.Rect
		want   gfx.Rect
	}{
		{
			name:   "above, centred",
			anchor: gfx.Rect{X: 350, Y: 300, Width: 120, Height: 21},
			want:   gfx.Rect{X: 360, Y: 252, Width: width, Height: Height},
		},
		{
			name:   "below when the top has no room",
			anchor: gfx.Rect{X: 350, Y: 100, Width: 120, Height: 21},
			want:   gfx.Rect{X: 360, Y: 129, Width: width, Height: Height},
		},
		{
			name:   "kept off the left edge",
			anchor: gfx.Rect{X: 100, Y: 300, Width: 20, Height: 21},
			want:   gfx.Rect{X: 108, Y: 252, Width: width, Height: Height},
		},
		{
			name:   "kept off the right edge",
			anchor: gfx.Rect{X: 680, Y: 300, Width: 20, Height: 21},
			want:   gfx.Rect{X: 592, Y: 252, Width: width, Height: Height},
		},
	}
	for _, test := range cases {
		if got := Rect(Spec{Anchor: test.anchor, Viewport: viewport}, width); got != test.want {
			t.Errorf("%s: Rect = %+v, want %+v", test.name, got, test.want)
		}
	}
}

// TestShowDrawsGroupsWithAHairline: two groups paint two keys and one hairline
// between them, and the panel is exactly as wide as the keys and hairlines say.
func TestShowDrawsGroupsWithAHairline(t *testing.T) {
	anchor := gfx.Rect{X: 500, Y: 300, Width: 120, Height: 21}
	viewport := gfx.Rect{Width: 1200, Height: 800}
	var driver *app.Driver
	driver = pagetest.Run(t, func(c ui.C) {
		Show(c, Spec{Anchor: anchor, Viewport: viewport, Visible: true},
			[]Item{{Label: "甲", Icon: icons.Pilcrow, Action: func() {}}},
			[]Item{{Label: "乙", Icon: icons.Link, Action: func() {}}})
	})
	if driver == nil {
		t.Fatal("no driver")
	}
	first := control(t, driver, "甲")
	second := control(t, driver, "乙")
	if first.X >= second.X {
		t.Fatalf("the keys are out of order: %+v, %+v", first, second)
	}
	if first.Y != second.Y {
		t.Fatalf("the keys are not on one line: %+v, %+v", first, second)
	}
	// The panel: one rectangle as tall as the bar and as wide as Width says.
	wantWidth := Width([]Item{{Label: "甲"}}, []Item{{Label: "乙"}})
	panel, ok := roundedRect(driver, wantWidth, Height)
	if !ok {
		t.Fatalf("no panel %.0fx%.0f in the frame", wantWidth, Height)
	}
	if panel.Y != anchor.Y-Height-offset || panel.X+panel.Width/2 != anchor.X+anchor.Width/2 {
		t.Fatalf("panel = %+v, want it centred over %+v", panel, anchor)
	}
	// The hairline: 1px wide, as tall as a separator, between the keys.
	hairline, ok := hairlineBetween(driver, first.X+first.Width, second.X)
	if !ok {
		t.Fatalf("no hairline between the keys at %v..%v", first.X+first.Width, second.X)
	}
	if hairline.Y+hairline.Height > panel.Y+panel.Height || hairline.Y < panel.Y {
		t.Fatalf("hairline %+v is not inside the panel %+v", hairline, panel)
	}
}

// TestShowHiddenKeepsTheSurface: with Visible false the panel paints nothing but
// its box stays declared, so a popup opening over it has a surface to clear.
func TestShowHiddenKeepsTheSurface(t *testing.T) {
	anchor := gfx.Rect{X: 500, Y: 300, Width: 120, Height: 21}
	viewport := gfx.Rect{Width: 1200, Height: 800}
	driver := pagetest.Run(t, func(c ui.C) {
		Show(c, Spec{Anchor: anchor, Viewport: viewport, Visible: false},
			[]Item{{Label: "甲", Icon: icons.Pilcrow, Action: func() {}}})
	})
	if hasControl(driver, "甲") {
		t.Fatal("a hidden bar still drew its key")
	}
	if _, ok := roundedRect(driver, Width([]Item{{Label: "甲"}}), Height); ok {
		t.Fatal("a hidden bar still drew its panel")
	}
}

// control finds a key by its accessible name.
func control(t *testing.T, driver *app.Driver, label string) gfx.Rect {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == label && !hit.IsLabel {
			return hit.Bounds
		}
	}
	t.Fatalf("no control %q", label)
	return gfx.Rect{}
}

// hasControl reports whether a key is on screen.
func hasControl(driver *app.Driver, label string) bool {
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == label && !hit.IsLabel {
			return true
		}
	}
	return false
}

// roundedRect finds the panel: a rounded rectangle of the given size.
func roundedRect(driver *app.Driver, width, height float32) (gfx.Rect, bool) {
	for _, primitive := range driver.Snapshot().Primitives {
		bounds := primitive.Bounds
		if primitive.Radius > 0 && bounds.Width == width && bounds.Height == height {
			return bounds, true
		}
	}
	return gfx.Rect{}, false
}

// hairlineBetween finds the separator: a 1px line between two x positions.
func hairlineBetween(driver *app.Driver, left, right float32) (gfx.Rect, bool) {
	for _, primitive := range driver.Snapshot().Primitives {
		bounds := primitive.Bounds
		if bounds.Width <= 1.5 && bounds.X >= left && bounds.X <= right &&
			bounds.Height >= hairlineHeight-0.5 && bounds.Height <= hairlineHeight+0.5 {
			return bounds, true
		}
	}
	return gfx.Rect{}, false
}
