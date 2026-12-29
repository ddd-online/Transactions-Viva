// Package page is the shell's contract with one section. Every section
// declares View; a section that can also take keys, the wheel, the pointer,
// second-level tabs, a floating overlay or unsaved work to commit on leaving
// declares that capability as the small interface below. The shell resolves the capabilities once, when it is built,
// so a paint never asserts on a page and a missing capability is simply quiet.
package page

import (
	"github.com/vivaui/viva/gfx"
)

// Page is the one required capability: the section declares its content.
type Page interface {
	View()
}

// EnterReloader rereads the workspace when the shell enters the section. It is
// a separate capability from a page's own Reload so the shell can reload on
// entry without forcing every page to expose a reload it never wants.
type EnterReloader interface {
	ReloadOnEnter()
}

// Leaver commits a page's unsaved work before the shell hides it, swaps the
// workspace or exits. It reports a failed write so the shell can keep the draft
// and the window: losing a draft silently is worse than staying open. A page
// that keeps no unsaved work simply omits it.
type Leaver interface {
	Leave() error
}

// Keyer takes the keys the page itself did not consume.
type Keyer interface {
	Key(event gfx.KeyEvent) gfx.EventResult
}

// Scroller takes the wheel over the page's own scroll areas.
type Scroller interface {
	Scroll(event gfx.ScrollEvent) gfx.EventResult
}

// Pointer takes the pointer over the page's own hit regions.
type Pointer interface {
	Pointer(event gfx.PointerEvent) gfx.EventResult
}

// Tabs is the section's second-level navigation. TabIcons returns one glyph
// per label in the same order; the compact rail shows those glyphs instead of
// the labels.
type Tabs interface {
	Tabs() []string
	TabIcons() []gfx.Icon
	Tab() int
	SelectTab(index int)
}

// Overlayer closes the floating panels a page paints over itself.
type Overlayer interface {
	CloseOverlays()
}

// Set is one section's page and the optional capabilities it declares. Build it
// with New; the zero Set is quiet, so a section without a capability needs no
// branch at the call site.
type Set struct {
	page      Page
	enter     EnterReloader
	leaver    Leaver
	keyer     Keyer
	scroller  Scroller
	pointer   Pointer
	tabs      Tabs
	overlayer Overlayer
}

// New resolves p's optional capabilities once.
func New(p Page) Set {
	set := Set{page: p}
	set.enter, _ = p.(EnterReloader)
	set.leaver, _ = p.(Leaver)
	set.keyer, _ = p.(Keyer)
	set.scroller, _ = p.(Scroller)
	set.pointer, _ = p.(Pointer)
	set.tabs, _ = p.(Tabs)
	set.overlayer, _ = p.(Overlayer)
	return set
}

// View declares the section's content.
func (s Set) View() {
	if s.page != nil {
		s.page.View()
	}
}

// Bound reports whether the section has a page. The shell checks its seven
// sections once at construction.
func (s Set) Bound() bool { return s.page != nil }

// ReloadOnEnter rereads the section when it implements EnterReloader.
func (s Set) ReloadOnEnter() {
	if s.enter != nil {
		s.enter.ReloadOnEnter()
	}
}

// Leave commits the section's draft when it implements Leaver.
func (s Set) Leave() error {
	if s.leaver != nil {
		return s.leaver.Leave()
	}
	return nil
}

// Key gives the section its keys when it implements Keyer.
func (s Set) Key(event gfx.KeyEvent) gfx.EventResult {
	if s.keyer == nil {
		return gfx.EventResult{}
	}
	return s.keyer.Key(event)
}

// Scroll gives the section the wheel when it implements Scroller.
func (s Set) Scroll(event gfx.ScrollEvent) gfx.EventResult {
	if s.scroller == nil {
		return gfx.EventResult{}
	}
	return s.scroller.Scroll(event)
}

// Pointer gives the section the pointer when it implements Pointer.
func (s Set) Pointer(event gfx.PointerEvent) gfx.EventResult {
	if s.pointer == nil {
		return gfx.EventResult{}
	}
	return s.pointer.Pointer(event)
}

// Tabs are the section's second-level entries, or nil when it has none.
func (s Set) Tabs() []string {
	if s.tabs == nil {
		return nil
	}
	return s.tabs.Tabs()
}

// TabIcons are the glyphs for the section's second-level entries. They sit
// beside Tabs in the same order; the shell uses them when the rail is compact.
func (s Set) TabIcons() []gfx.Icon {
	if s.tabs == nil {
		return nil
	}
	return s.tabs.TabIcons()
}

// Tab is the section's chosen second-level entry, or 0 when it has none.
func (s Set) Tab() int {
	if s.tabs == nil {
		return 0
	}
	return s.tabs.Tab()
}

// SelectTab chooses one of the section's second-level entries.
func (s Set) SelectTab(index int) {
	if s.tabs != nil {
		s.tabs.SelectTab(index)
	}
}

// CloseOverlays closes the section's floating panels when it implements
// Overlayer.
func (s Set) CloseOverlays() {
	if s.overlayer != nil {
		s.overlayer.CloseOverlays()
	}
}
