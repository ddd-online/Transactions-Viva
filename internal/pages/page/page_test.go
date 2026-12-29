package page

import (
	"errors"
	"testing"

	"github.com/vivaui/viva/gfx"
)

// viewOnly is a section that declares only the required capability.
type viewOnly struct{}

func (*viewOnly) View() {}

// withCapabilities is a section that declares every optional capability.
type withCapabilities struct {
	viewOnly
	closed   int
	entered  int
	left     int
	leaveErr error
	scrolled int
	pointed  int
	tab      int
}

func (p *withCapabilities) CloseOverlays() { p.closed++ }
func (p *withCapabilities) ReloadOnEnter() { p.entered++ }
func (p *withCapabilities) Leave() error   { p.left++; return p.leaveErr }
func (p *withCapabilities) Tabs() []string { return []string{"一", "二"} }
func (p *withCapabilities) TabIcons() []gfx.Icon {
	return []gfx.Icon{{ViewBox: 24, Stroke: 2}, {ViewBox: 24, Stroke: 2}}
}
func (p *withCapabilities) Tab() int            { return 1 }
func (p *withCapabilities) SelectTab(index int) { p.tab = index }
func (p *withCapabilities) Scroll(gfx.ScrollEvent) gfx.EventResult {
	p.scrolled++
	return gfx.EventResult{Handled: true}
}
func (p *withCapabilities) Pointer(gfx.PointerEvent) gfx.EventResult {
	p.pointed++
	return gfx.EventResult{Handled: true}
}

func TestSetAnswersForAPageWithoutOptionalCapabilities(t *testing.T) {
	set := New(&viewOnly{})
	if got := set.Tabs(); got != nil {
		t.Fatalf("view-only page reported tabs %v", got)
	}
	if got := set.Tab(); got != 0 {
		t.Fatalf("view-only page reported tab %d", got)
	}
	if got := set.Key(gfx.KeyEvent{}); got != (gfx.EventResult{}) {
		t.Fatalf("view-only page handled a key: %+v", got)
	}
	set.ReloadOnEnter()
	set.Leave()
	set.CloseOverlays()
	set.SelectTab(2)
}

func TestZeroSetIsQuietAndUnbound(t *testing.T) {
	var set Set
	if set.Bound() {
		t.Fatal("the zero set reports a page")
	}
	if got := set.Scroll(gfx.ScrollEvent{}); got != (gfx.EventResult{}) {
		t.Fatalf("zero set handled the wheel: %+v", got)
	}
	if got := set.Pointer(gfx.PointerEvent{}); got != (gfx.EventResult{}) {
		t.Fatalf("zero set handled the pointer: %+v", got)
	}
	set.ReloadOnEnter()
	set.CloseOverlays()
}

func TestSetDispatchesTheCapabilitiesThePageDeclares(t *testing.T) {
	p := &withCapabilities{}
	set := New(p)

	if !set.Bound() {
		t.Fatal("a page-bound set reports unbound")
	}
	set.CloseOverlays()
	if p.closed != 1 {
		t.Fatalf("CloseOverlays calls = %d, want 1", p.closed)
	}
	set.ReloadOnEnter()
	if p.entered != 1 {
		t.Fatalf("ReloadOnEnter calls = %d, want 1", p.entered)
	}
	set.Leave()
	if p.left != 1 {
		t.Fatalf("Leave calls = %d, want 1", p.left)
	}
	if got := set.Tabs(); len(got) != 2 || got[1] != "二" {
		t.Fatalf("Tabs = %v", got)
	}
	if got := set.TabIcons(); len(got) != 2 || got[0].ViewBox != 24 {
		t.Fatalf("TabIcons = %v", got)
	}
	if got := set.Tab(); got != 1 {
		t.Fatalf("Tab = %d, want 1", got)
	}
	set.SelectTab(0)
	if p.tab != 0 {
		t.Fatalf("SelectTab wrote %d, want 0", p.tab)
	}
	if got := set.Scroll(gfx.ScrollEvent{}); !got.Handled || p.scrolled != 1 {
		t.Fatalf("Scroll = %+v, calls = %d", got, p.scrolled)
	}
	if got := set.Pointer(gfx.PointerEvent{}); !got.Handled || p.pointed != 1 {
		t.Fatalf("Pointer = %+v, calls = %d", got, p.pointed)
	}
}

// TestSetLeaveReportsThePagesError keeps a failed draft write visible to the
// shell so it can refuse to leave or exit while the draft is still unsaved.
func TestSetLeaveReportsThePagesError(t *testing.T) {
	want := errors.New("保存失败")
	p := &withCapabilities{leaveErr: want}
	if err := New(p).Leave(); !errors.Is(err, want) {
		t.Fatalf("Leave error = %v, want %v", err, want)
	}
}
