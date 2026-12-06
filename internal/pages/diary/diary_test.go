package diary

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"

	"transactions/internal/domain"
	"transactions/internal/pages/pagetest"
	"transactions/internal/store/storetest"
)

// seedDiary writes one entry on the first of each month for three years, so the
// tree is taller than the rail, and returns the oldest date.
func seedDiary(t *testing.T, model *Model) string {
	t.Helper()
	ctx := context.Background()
	book := model.ActiveBook()
	if book == "" {
		t.Fatal("the page opened without a diary book")
	}
	now := time.Now()
	oldest := ""
	for months := range 36 {
		day := now.AddDate(0, -months, 0)
		date := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.Local).Format("2006-01-02")
		if date == domain.Today() {
			continue
		}
		if _, err := model.repo.SaveDiary(ctx, book, date, "记一笔", ""); err != nil {
			t.Fatalf("save %s: %v", date, err)
		}
		oldest = date
	}
	if _, err := model.repo.SaveDiary(ctx, book, domain.Today(), "今天", ""); err != nil {
		t.Fatalf("save today: %v", err)
	}
	return oldest
}

// dateRow reports whether the tree paints the day row for date: a row's
// accessible name starts with the date read in Chinese.
func dateRow(driver *app.Driver, date string) bool {
	prefix := domain.DiaryDateCn(date)
	for _, hit := range driver.Snapshot().Hits {
		if strings.HasPrefix(hit.Label, prefix) {
			return true
		}
	}
	return false
}

// TestDiaryLocateFindsTheOpenDay: the header's crosshair key brings the open day
// back — scrolling to it when the tree has been read elsewhere, and opening its
// branch first when 收起全部 closed it. The key is only there when the book has
// entries to find.
func TestDiaryLocateFindsTheOpenDay(t *testing.T) {
	fixture := storetest.Open(t)
	model := New()
	model.SetDataSource(fixture.Workspace)
	oldest := seedDiary(t, model)
	model.Reload()
	// Open the oldest day, the far end of the tree.
	model.selectDate(oldest)
	driver := pagetest.RunWith(t, model.View, pagetest.Options{})
	paint := func() {
		t.Helper()
		pagetest.Advance(t, driver, 200*time.Millisecond)
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	paint()
	if !hasControl(driver, "定位到当前日记") {
		t.Fatal("the header should offer 定位到当前日记")
	}
	// Open every branch, then read the tree from its top: the open day is far
	// below the rail's last painted row.
	pagetest.Click(t, driver, "展开全部")
	paint()
	model.tree.ScrollTo(0, ui.ListStart)
	paint()
	paint()
	if dateRow(driver, oldest) {
		t.Fatal("the open day should be scrolled out of sight before the key is pressed")
	}
	pagetest.Click(t, driver, "定位到当前日记")
	paint()
	paint()
	if !dateRow(driver, oldest) {
		t.Fatal("定位到当前日记 did not bring the open day back into the tree")
	}
	// Closing every branch hides the day altogether; the key opens its branch.
	pagetest.Click(t, driver, "收起全部")
	paint()
	if dateRow(driver, oldest) {
		t.Fatal("收起全部 should close the day's branch")
	}
	pagetest.Click(t, driver, "定位到当前日记")
	paint()
	paint()
	if !dateRow(driver, oldest) {
		t.Fatal("定位到当前日记 did not open the branch of the open day")
	}
}

// hasControl reports whether a control is named name on screen.
func hasControl(driver *app.Driver, name string) bool {
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == name && !hit.IsLabel {
			return true
		}
	}
	return false
}

// TestDiaryDraftIsWrittenOnLeave is the exit / workspace-swap path: the shell
// calls Leave, not CloseOverlays, so a debounced draft has to be written there.
func TestDiaryDraftIsWrittenOnLeave(t *testing.T) {
	fixture := storetest.Open(t)
	model := New()
	model.SetDataSource(fixture.Workspace)
	model.Reload()
	model.selectDate(domain.Today())
	model.content = "收尾这一句"
	model.mood = ""
	model.dirty = true

	model.Leave()

	entry, err := model.repo.DiaryEntry(context.Background(), model.ActiveBook(), domain.Today())
	if err != nil {
		t.Fatal(err)
	}
	if entry.Content != "收尾这一句" {
		t.Fatalf("entry = %q, want the draft written by Leave", entry.Content)
	}
	if model.dirty {
		t.Fatal("Leave left the draft dirty")
	}
}
