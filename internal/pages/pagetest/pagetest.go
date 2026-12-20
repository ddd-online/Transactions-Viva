// Package pagetest drives one page through Viva's real painter, input and focus
// without the shell. It is test support, like storetest: production code never
// imports it. A page package uses it to reach the same controls a user does,
// and the shell's own tests use the same verbs for the window around a page.
package pagetest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// The viewport page tests paint at unless they build their own driver.
const (
	defaultWidth  = 1200
	defaultHeight = 800
)

// Options are the driver settings a page test may need beyond the default
// viewport. Zero width/height take the defaults; OnScroll wires a page's
// Scroller the way the shell does, so a wheel test reaches the page.
type Options struct {
	Width, Height int
	OnScroll      func(gfx.ScrollEvent) gfx.EventResult
}

// Run starts a driver over the page's View with the light theme and returns it.
// The driver is closed when the test ends.
func Run(t testing.TB, view func()) *app.Driver {
	t.Helper()
	return RunWith(t, view, Options{})
}

// RunWith starts a driver with the given options.
func RunWith(t testing.TB, view func(), opts Options) *app.Driver {
	t.Helper()
	width, height := opts.Width, opts.Height
	if width <= 0 {
		width = defaultWidth
	}
	if height <= 0 {
		height = defaultHeight
	}
	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: view, Theme: &theme})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{
		Width: width, Height: height, OnScroll: opts.OnScroll,
	}), nil)
	if err != nil {
		t.Fatalf("pagetest: %v", err)
	}
	t.Cleanup(driver.Close)
	return driver
}

// clickMatching presses the middle of the first enabled hit the predicate
// accepts and reports whether one was found. A matching control that is
// disabled is named in the failure: it is not the same thing as an absent one,
// and a failed press is fatal.
func clickMatching(t testing.TB, driver *app.Driver, match func(gfx.Hit) bool, describe string) bool {
	t.Helper()
	disabled := false
	for _, hit := range driver.Snapshot().Hits {
		if !match(hit) {
			continue
		}
		if hit.Disabled {
			disabled = true
			continue
		}
		bounds := hit.Bounds
		if err := driver.Click(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
			t.Fatal(err)
		}
		return true
	}
	if disabled {
		t.Fatalf("%s is disabled", describe)
	}
	return false
}

// TryClick presses the first enabled control named name and reports whether it
// found one.
func TryClick(t testing.TB, driver *app.Driver, name string) bool {
	t.Helper()
	return clickMatching(t, driver, func(hit gfx.Hit) bool {
		return hit.Label == name && !hit.IsLabel
	}, fmt.Sprintf("control %q", name))
}

// Click presses the control named name, and fails the test when it is absent.
func Click(t testing.TB, driver *app.Driver, name string) {
	t.Helper()
	if !TryClick(t, driver, name) {
		t.Fatalf("no control named %q on screen", name)
	}
}

// ClickContains presses the first control whose name contains want.
func ClickContains(t testing.TB, driver *app.Driver, want string) {
	t.Helper()
	if !clickMatching(t, driver, func(hit gfx.Hit) bool {
		return strings.Contains(hit.Label, want) && !hit.IsLabel
	}, fmt.Sprintf("control containing %q", want)) {
		t.Fatalf("no control containing %q on screen", want)
	}
}

// ClickRole presses the control named label that carries the given role, so a
// page with several identically named controls can name the one it means.
func ClickRole(t testing.TB, driver *app.Driver, label string, role gfx.Role) {
	t.Helper()
	if !clickMatching(t, driver, func(hit gfx.Hit) bool {
		return hit.Label == label && hit.Role == role && !hit.IsLabel
	}, fmt.Sprintf("%s named %q", role, label)) {
		t.Fatalf("no %s named %q on screen", role, label)
	}
}

// RightClickText presses the secondary button on the first painted text that
// contains want, which opens the context menu of the row it belongs to.
func RightClickText(t testing.TB, driver *app.Driver, want string) {
	t.Helper()
	for _, label := range driver.Snapshot().Labels {
		if !strings.Contains(label.Value, want) {
			continue
		}
		bounds := label.Bounds
		if err := driver.ClickButton(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2, gfx.PointerButtonSecondary); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("no text %q on screen", want)
}

// Shows reports whether the page paints text containing want.
func Shows(driver *app.Driver, want string) bool {
	for _, label := range driver.Snapshot().Labels {
		if strings.Contains(label.Value, want) {
			return true
		}
	}
	return false
}

// Advance moves the driver's clock by d; it repaints at frame cadence and
// applies background wakes, which is how a test waits out a debounce or an
// effect.
func Advance(t testing.TB, driver *app.Driver, d time.Duration) {
	t.Helper()
	if err := driver.Advance(d); err != nil {
		t.Fatal(err)
	}
}

// Settle lets the window's motion finish, as a user waiting a moment would.
func Settle(t testing.TB, driver *app.Driver) {
	t.Helper()
	if err := driver.Advance(300 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
}

// FindHit reports the first hit the predicate accepts, disabled or not: a
// predicate can ask about a label, a role, the bounds or the disabled flag.
func FindHit(driver *app.Driver, match func(gfx.Hit) bool) (gfx.Hit, bool) {
	for _, hit := range driver.Snapshot().Hits {
		if match(hit) {
			return hit, true
		}
	}
	return gfx.Hit{}, false
}

// HasControl reports whether the page paints a control named name.
func HasControl(driver *app.Driver, name string) bool {
	_, ok := FindHit(driver, func(hit gfx.Hit) bool {
		return hit.Label == name && !hit.IsLabel
	})
	return ok
}

// ClickLast presses the last control named name, which is how a test reaches the
// confirmation of a dialog that repeats the button's name.
func ClickLast(t testing.TB, driver *app.Driver, name string) {
	t.Helper()
	last, found := gfx.Hit{}, false
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == name && !hit.IsLabel && !hit.Disabled {
			last, found = hit, true
		}
	}
	if !found {
		t.Fatalf("no enabled control named %q on screen", name)
	}
	bounds := last.Bounds
	if err := driver.Click(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
		t.Fatal(err)
	}
}

// WaitTimeout is how long Wait keeps repainting before it fails.
const WaitTimeout = 2 * time.Second

// Wait repaints until want holds, failing with describe after WaitTimeout. It is
// the one place a test waits for an effect, a timer or a surface.
func Wait(t testing.TB, driver *app.Driver, describe string, want func() bool) {
	t.Helper()
	deadline := time.Now().Add(WaitTimeout)
	for time.Now().Before(deadline) {
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if want() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", describe)
}

// WaitShows waits until the page paints text containing want.
func WaitShows(t testing.TB, driver *app.Driver, want string) {
	t.Helper()
	Wait(t, driver, "text containing "+want, func() bool { return Shows(driver, want) })
}

// WaitHasControl waits until the page paints a control named name.
func WaitHasControl(t testing.TB, driver *app.Driver, name string) {
	t.Helper()
	Wait(t, driver, "control "+name, func() bool { return HasControl(driver, name) })
}
