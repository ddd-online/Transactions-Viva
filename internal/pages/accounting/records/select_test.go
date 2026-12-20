package records

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/pages/pagetest"
)

// TestPageSizeSelectOpensItsList: the page-size Select edits the page's own
// field, so its list survives the paint that opened it. A temporary value would
// reset the list's state on the next paint and the dropdown would look dead.
func TestPageSizeSelectOpensItsList(t *testing.T) {
	m, _ := newTestModel(t)
	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: m.View, Theme: &theme})
	session, err := headless.Open(desktop.Configure(page, app.Config{Width: 1200, Height: 800}), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	driver := session.Driver()
	pagetest.Advance(t, driver, 200*time.Millisecond)
	pagetest.Click(t, driver, "每页条数")
	pagetest.Advance(t, driver, 200*time.Millisecond)
	if !hasListbox(driver, "每页条数") {
		t.Fatal("the page-size Select painted no open list")
	}
	pagetest.Click(t, driver, "30")
	pagetest.Advance(t, driver, 200*time.Millisecond)
	if m.pageSize != 30 {
		t.Fatalf("page size = %d, want 30", m.pageSize)
	}
	if hasListbox(driver, "每页条数") {
		t.Fatal("picking a size should close the list")
	}
}

// TestRecordDialogSelectOpensItsList: the dialog's Selects edit fields of the
// composer state, so the category list stays open while the user picks.
func TestRecordDialogSelectOpensItsList(t *testing.T) {
	m, _ := newTestModel(t)
	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: m.View, Theme: &theme})
	session, err := headless.Open(desktop.Configure(page, app.Config{Width: 1200, Height: 800}), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	driver := session.Driver()
	pagetest.Advance(t, driver, 200*time.Millisecond)
	pagetest.Click(t, driver, "记一笔")
	pagetest.Advance(t, driver, 200*time.Millisecond)
	pagetest.Click(t, driver, "分类")
	pagetest.Advance(t, driver, 200*time.Millisecond)
	if !hasListbox(driver, "分类") {
		t.Fatal("the dialog's category Select painted no open list")
	}
	if !pagetest.Shows(driver, "餐饮美食") {
		t.Fatal("the category list painted no choices")
	}
	pagetest.Click(t, driver, "餐饮美食")
	pagetest.Advance(t, driver, 200*time.Millisecond)
	if hasListbox(driver, "分类") {
		t.Fatal("picking a category should close the list")
	}
}

// hasListbox reports whether a listbox with that name is on screen.
func hasListbox(driver *app.Driver, label string) bool {
	for _, hit := range driver.Snapshot().Hits {
		if hit.Role == gfx.RoleListBox && hit.Label == label {
			return true
		}
	}
	return false
}
