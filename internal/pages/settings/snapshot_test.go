package settings

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// TestSnapshotIsWhatThePagePaints: the page paints the last snapshot the shell
// handed in, and asks the shell to refresh before each paint.
func TestSnapshotIsWhatThePagePaints(t *testing.T) {
	model := New()
	model.SetSnapshot(Spec{General: GeneralSection{Workspace: "/one"}})
	page := ui.NewPage(ui.PageConfig{View: model.View})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1200, Height: 800}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	if !snapshotShows(driver, "/one") {
		t.Fatal("the first snapshot was not painted")
	}
	model.SetSnapshot(Spec{General: GeneralSection{Workspace: "/two"}})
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

// TestSectionDialogsStayInTheirSection: each section's dialog stays in its
// section; switching tabs does not carry it over.
func TestSectionDialogsStayInTheirSection(t *testing.T) {
	model := New()
	model.SetSnapshot(Spec{})
	page := ui.NewPage(ui.PageConfig{View: model.View})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1200, Height: 800}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	model.tab = tabLedgers
	model.ledgerSection.form.openWith("", "", "")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !snapshotShows(driver, "新增账本") {
		t.Fatal("the ledger dialog did not paint in 账本管理")
	}
	model.tab = tabStockSettings
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if snapshotShows(driver, "新增账本") {
		t.Fatal("the ledger dialog followed the user into 股票设置")
	}

	model.stock.form.openWith("", "", "")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !snapshotShows(driver, "新增股票账户") {
		t.Fatal("the stock account dialog did not paint in 股票设置")
	}
	model.tab = tabLedgers
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if snapshotShows(driver, "新增股票账户") {
		t.Fatal("the stock account dialog followed the user into 账本管理")
	}

	model.tab = tabDiary
	model.diarySection.form.openWith("", "", "")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !snapshotShows(driver, "新建日记本") {
		t.Fatal("the diary book dialog did not paint in 日记配置")
	}
	model.tab = tabData
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if snapshotShows(driver, "新建日记本") {
		t.Fatal("the diary book dialog followed the user into 数据备份")
	}
}
