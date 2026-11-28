package settings

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// TestSnapshotIsWhatThePagePaints: the page paints the last snapshot the shell
// handed in, and asks the shell to refresh before each paint.
func TestSnapshotIsWhatThePagePaints(t *testing.T) {
	model := New()
	model.SetSnapshot(Spec{Workspace: "/one"})
	page := ui.NewPage(ui.PageConfig{View: model.View})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 1200, Height: 800}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	if !snapshotShows(driver, "/one") {
		t.Fatal("the first snapshot was not painted")
	}
	model.SetSnapshot(Spec{Workspace: "/two"})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !snapshotShows(driver, "/two") || snapshotShows(driver, "/one") {
		t.Fatal("the page kept the old snapshot")
	}

	if model.Section() != SectionGeneral {
		t.Fatalf("section = %q", model.Section())
	}
}

func snapshotShows(driver *app.Driver, want string) bool {
	for _, label := range driver.Snapshot().Labels {
		if label.Value == want {
			return true
		}
	}
	return false
}
