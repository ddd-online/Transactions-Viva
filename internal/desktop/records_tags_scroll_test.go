package desktop

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"transactions/internal/domain"
	"transactions/internal/store/storetest"
)

// TestRecordDialogTagsPopupScrolls pins the wheel inside the 记一笔 dialog. A
// dialog is a wheel panel: the page stops the wheel over it before its own
// OnScroll, so the 标签 list cannot scroll unless the shell hands the wheel to
// the section's popups first.
func TestRecordDialogTagsPopupScrolls(t *testing.T) {
	fixture := storetest.Open(t)
	ctx := context.Background()
	key := domain.LabelKey("餐饮美食", domain.KindExpense)
	for i := 0; i < 20; i++ {
		if err := fixture.Workspace.CreateTag(ctx, fixture.Home.ID, fmt.Sprintf("标签%02d", i), key); err != nil {
			t.Fatalf("seed tag %d: %v", i, err)
		}
	}
	model := New()
	if err := model.adoptWorkspace(fixture.Workspace); err != nil {
		t.Fatalf("adopt workspace: %v", err)
	}
	driver, _ := openModel(t, model)

	click(t, driver, "记一笔")
	clickLast(t, driver, "分类")
	clickLast(t, driver, "餐饮美食")
	clickLast(t, driver, "标签")
	var popup gfx.Rect
	for _, hit := range driver.Snapshot().Hits {
		if hit.Role == gfx.RoleListBox {
			popup = hit.Bounds
		}
	}
	if popup.Width == 0 {
		t.Fatalf("the 标签 popup did not open; hits=%v", hitNames(driver))
	}
	before := optionLabels(driver, popup)
	if len(before) < 2 {
		t.Fatalf("the 标签 popup painted %v, too few rows to scroll", before)
	}

	if err := driver.Scroll(gfx.ScrollEvent{
		X: popup.X + popup.Width/2, Y: popup.Y + popup.Height/2,
		DeltaY: 96, Viewport: gfx.Size{Width: 1200, Height: 800},
	}); err != nil {
		t.Fatal(err)
	}
	after := optionLabels(driver, popup)
	if strings.Join(before, "|") == strings.Join(after, "|") {
		t.Fatalf("the 标签 popup did not scroll; rows stayed %v", before)
	}
	if after[0] != before[3] {
		t.Fatalf("the 标签 popup scrolled to %v, want three rows on from %v", after, before)
	}
}

// optionLabels are the popup rows the last frame painted, top to bottom.
func optionLabels(driver *app.Driver, popup gfx.Rect) []string {
	var rows []string
	for _, hit := range driver.Snapshot().Hits {
		b := hit.Bounds
		if hit.Role != gfx.RoleOption || b.X < popup.X || b.Y < popup.Y ||
			b.X+b.Width > popup.X+popup.Width || b.Y+b.Height > popup.Y+popup.Height {
			continue
		}
		rows = append(rows, hit.Label)
	}
	return rows
}

// hitNames lists the controls of the last frame, for a failure that could not
// find the popup.
func hitNames(driver *app.Driver) []string {
	names := make([]string, 0, 16)
	for _, hit := range driver.Snapshot().Hits {
		if !hit.IsLabel {
			names = append(names, hit.Label)
		}
	}
	return names
}
