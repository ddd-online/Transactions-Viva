package layout

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestPagePutsToolbarAboveContentAndCentersIt(t *testing.T) {
	page := ui.NewPage(ui.PageConfig{View: func() {
		Page(func() {
			Toolbar(func() {
				ui.Button("left").Outline()
				ui.Button("right").Outline()
			})
		}, func() {
			ui.Row().FillWidth().Height(20).Hit(ui.ID(), "body").
				Children(func() { ui.Text("body") })
		})
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 600, Height: 400}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	hits := map[string]gfx.Rect{}
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "left" || hit.Label == "right" || hit.Label == "body" {
			hits[hit.Label] = hit.Bounds
		}
	}
	left, right, body := hits["left"], hits["right"], hits["body"]
	if left.Width == 0 || right.Width == 0 || body.Width == 0 {
		t.Fatalf("missing hits: %+v", hits)
	}
	if left.Y+left.Height/2 != right.Y+right.Height/2 {
		t.Fatalf("toolbar controls are not vertically centered: %+v vs %+v", left, right)
	}
	if body.Y < ToolbarHeight+1 {
		t.Fatalf("content starts at %.1f, want below the %.0fpx toolbar", body.Y, ToolbarHeight)
	}
}

func TestFlowToolbarCentersOneLineInsideItsBand(t *testing.T) {
	page := ui.NewPage(ui.PageConfig{View: func() {
		Page(func() {
			FlowToolbar(func() {
				ui.Button("left").Outline()
				ui.Spacer()
				ui.Button("right").Outline()
			})
		}, func() {
			ui.Row().Height(20).FillWidth().Hit(ui.ID(), "body")
		})
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 600, Height: 400}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	hits := map[string]gfx.Rect{}
	for _, hit := range driver.Snapshot().Hits {
		hits[hit.Label] = hit.Bounds
	}
	left, right, body := hits["left"], hits["right"], hits["body"]
	if left.Width == 0 || right.Width == 0 {
		t.Fatalf("missing hits: %+v", hits)
	}
	if left.Y != right.Y {
		t.Fatalf("toolbar controls start at %.1f and %.1f", left.Y, right.Y)
	}
	if center := left.Y + left.Height/2; center != ToolbarHeight/2 {
		t.Fatalf("toolbar control center is %.1f, want the band center %.1f", center, ToolbarHeight/2)
	}
	if body.Y != ToolbarHeight+1 {
		t.Fatalf("content starts at %.1f, want below the %.0fpx toolbar", body.Y, ToolbarHeight)
	}
}

func TestFlowToolbarKeepsWrappedLinesAtTheTopInset(t *testing.T) {
	page := ui.NewPage(ui.PageConfig{View: func() {
		Page(func() {
			FlowToolbar(func() {
				ui.Button("first").Outline().Width(120)
				ui.Button("second").Outline().Width(120)
			})
		}, func() {
			ui.Row().Height(20).FillWidth().Hit(ui.ID(), "body")
		})
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 180, Height: 400}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	hits := map[string]gfx.Rect{}
	for _, hit := range driver.Snapshot().Hits {
		hits[hit.Label] = hit.Bounds
	}
	first, second, body := hits["first"], hits["second"], hits["body"]
	if first.Width == 0 || second.Width == 0 {
		t.Fatalf("missing hits: %+v", hits)
	}
	if first.X != Inset || second.X != Inset {
		t.Fatalf("wrapped lines start at %.1f and %.1f, want the toolbar inset %.1f", first.X, second.X, Inset)
	}
	if first.Y != 6 || second.Y != first.Y+first.Height+Gap {
		t.Fatalf("wrapped lines start at %.1f and %.1f, want 6 and %.1f", first.Y, second.Y, first.Y+first.Height+Gap)
	}
	if want := second.Y + second.Height + 6 + 1; body.Y != want {
		t.Fatalf("content starts at %.1f, want %.1f below the wrapped toolbar", body.Y, want)
	}
}

func TestTableHeaderKeepsLabelsInsideTheBand(t *testing.T) {
	page := ui.NewPage(ui.PageConfig{View: func() {
		Page(nil, func() {
			TableHeader(TableHeaderSpec{PadX: 16, Gap: 8}, func() {
				ui.Button("标头").Ghost()
			})
		})
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 600, Height: 400}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label != "标头" {
			continue
		}
		center := hit.Bounds.Y + hit.Bounds.Height/2
		if center < 0 || center > TableHeaderHeight {
			t.Fatalf("table header label center %.1f is outside the %.0fpx band", center, TableHeaderHeight)
		}
		return
	}
	t.Fatal("table header label not painted")
}

func TestSectionHeaderKeepsItsTitleOnThePageInset(t *testing.T) {
	page := ui.NewPage(ui.PageConfig{View: func() {
		Page(nil, func() {
			SectionHeader(Inset).Children(func() {
				ui.Button("标题").Ghost()
				SectionCount("3 只")
			})
			ui.Row().Height(20).FillWidth().PadX(Inset).Children(func() {
				ui.Button("内容").Ghost()
			})
		})
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 600, Height: 400}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	hits := map[string]gfx.Rect{}
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "标题" || hit.Label == "内容" {
			hits[hit.Label] = hit.Bounds
		}
	}
	title, content := hits["标题"], hits["内容"]
	if title.Width == 0 || content.Width == 0 {
		t.Fatalf("missing hits: %+v", hits)
	}
	if title.X != content.X {
		t.Fatalf("header title starts at %.1f, content at %.1f", title.X, content.X)
	}
	if center := title.Y + title.Height/2; center != SectionHeaderHeight/2 {
		t.Fatalf("header title center is %.1f, want %.1f", center, SectionHeaderHeight/2)
	}
}

func TestMetricGridKeepsOneColumnWidthInEveryRow(t *testing.T) {
	names := []string{"a", "b", "c", "d", "e", "f"}
	page := ui.NewPage(ui.PageConfig{View: func() {
		Page(nil, func() {
			MetricGrid(len(names), 4, func(index int) {
				ui.Row().Grow(1).Basis(0).Height(20).
					Hit(ui.ID(), names[index])
			})
		})
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 600, Height: 400}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	hits := map[string]gfx.Rect{}
	for _, hit := range driver.Snapshot().Hits {
		hits[hit.Label] = hit.Bounds
	}
	first, last := hits["a"], hits["d"]
	if first.Width == 0 || last.Width != first.Width {
		t.Fatalf("first row cells are not equal: %+v vs %+v", first, last)
	}
	second := hits["e"]
	if second.Width != first.Width {
		t.Fatalf("short row cell is %.1f wide, want %.1f", second.Width, first.Width)
	}
	if second.X != first.X {
		t.Fatalf("short row starts at %.1f, first row at %.1f", second.X, first.X)
	}
}

func TestStackedToolbarPutsTheActionOnItsOwnRow(t *testing.T) {
	page := ui.NewPage(ui.PageConfig{View: func() {
		Page(func() {
			StackedToolbar(func() {
				ui.Button("filter").Outline()
			}, func() {
				ui.Button("action")
			})
		}, func() {
			ui.Row().Height(20).FillWidth().Hit(ui.ID(), "body")
		})
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 600, Height: 400}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	hits := map[string]gfx.Rect{}
	for _, hit := range driver.Snapshot().Hits {
		hits[hit.Label] = hit.Bounds
	}
	filter, action, body := hits["filter"], hits["action"], hits["body"]
	if filter.Width == 0 || action.Width == 0 {
		t.Fatalf("missing hits: %+v", hits)
	}
	if action.Y <= filter.Y+filter.Height {
		t.Fatalf("action at %.1f is not on the row below the filter at %.1f", action.Y, filter.Y)
	}
	if action.X+action.Width != 600-Inset {
		t.Fatalf("action ends at %.1f, want the toolbar inset %.1f", action.X+action.Width, 600-Inset)
	}
	if body.Y < action.Y+action.Height {
		t.Fatalf("content starts at %.1f, above the action row", body.Y)
	}
}

func TestRailKeepsItsWidthWhenTheContentNeedsRoom(t *testing.T) {
	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Row().Fill().Children(func() {
			Rail(RailWidth, func() {
				ui.Row().FillWidth().Height(20).Hit(ui.ID(), "rail")
			})
			ui.Divider()
			ui.Row().Grow(1).Height(20).Hit(ui.ID(), "detail")
		})
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 600, Height: 400}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	hits := map[string]gfx.Rect{}
	for _, hit := range driver.Snapshot().Hits {
		hits[hit.Label] = hit.Bounds
	}
	rail, detail := hits["rail"], hits["detail"]
	if rail.Width != RailWidth {
		t.Fatalf("rail is %.1f wide, want %.1f", rail.Width, RailWidth)
	}
	if detail.Width == 0 || detail.X != rail.X+rail.Width+1 {
		t.Fatalf("detail starts at %.1f, want %.1f", detail.X, rail.X+rail.Width+1)
	}
}
