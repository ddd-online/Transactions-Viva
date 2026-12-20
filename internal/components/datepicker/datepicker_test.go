package datepicker

import (
	"fmt"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// TestDayGrainYearArrowsSwitchAYear pins the pair of double chevrons beside the
// month arrows: they move the day grid a whole year, while the single arrows
// keep moving a month.
func TestDayGrainYearArrowsSwitchAYear(t *testing.T) {
	start, end := "2026-11-20", "2026-11-20"
	state := NewState()
	view := func() {
		ui.Column().Fill().Children(func() {
			Picker(&state, Spec{
				Label: "日期范围", Start: start, End: end,
				Grain: ByDay, Grains: true, Periods: true,
				Viewport: gfx.Rect{Width: 1200, Height: 800},
				OnRange:  func(from, to string) { start, end = from, to },
			})
		})
	}
	page := ui.NewPage(ui.PageConfig{View: view})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1200, Height: 800}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	clickLabel(t, driver, "2026-11-20")
	if !painted(driver, "2026 年 11 月") {
		t.Fatal("the day panel did not open on the chosen month")
	}

	clickLabel(t, driver, "上一年")
	if !painted(driver, "2025 年 11 月") {
		t.Fatal("上一年 did not move the day grid a year back")
	}
	clickLabel(t, driver, "下一年")
	clickLabel(t, driver, "下一年")
	if !painted(driver, "2027 年 11 月") {
		t.Fatal("下一年 did not move the day grid a year forward")
	}

	clickLabel(t, driver, "上个月")
	if !painted(driver, "2027 年 10 月") {
		t.Fatal("上个月 stopped moving the day grid a month")
	}
}

func TestDayCellPicksDate(t *testing.T) {
	start := ""
	state := NewState()
	view := func() {
		ui.Column().Fill().Children(func() {
			Picker(&state, Spec{
				Label: "开始时间", Start: start, Grain: ByDay,
				Placeholder: "不填", Fill: true, CloseOnPick: true,
				Viewport: gfx.Rect{Width: 1200, Height: 800},
				OnRange:  func(from, _ string) { start = from },
			})
		})
	}
	page := ui.NewPage(ui.PageConfig{View: view})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1200, Height: 800}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	clickLabel(t, driver, "不填")
	now := time.Now()
	want := now.Format("2006-01") + "-15"
	clickLabel(t, driver, fmt.Sprintf("%d 年 %d 月 15 日", now.Year(), int(now.Month())))
	if start != want {
		t.Fatalf("picked = %q, want %q", start, want)
	}
	if !painted(driver, want) {
		t.Fatalf("the field did not paint the picked date %q", want)
	}
}

// TestSingleDayPanelHasNoShortcuts keeps a one-day field's panel to its grid:
// 今天 / 近 7 天 are a range's shortcuts, and a field that picks one day ended
// with a 今天 row it did not need.
func TestSingleDayPanelHasNoShortcuts(t *testing.T) {
	open := func(t *testing.T, spec Spec, trigger string) *app.Driver {
		t.Helper()
		state := NewState()
		page := ui.NewPage(ui.PageConfig{View: func() {
			ui.Column().Fill().Children(func() { Picker(&state, spec) })
		}})
		driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1200, Height: 800}), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(driver.Close)
		clickLabel(t, driver, trigger)
		return driver
	}

	field := open(t, Spec{
		Label: "开始时间", Start: "", Grain: ByDay, Placeholder: "不填",
		Fill: true, CloseOnPick: true, Viewport: gfx.Rect{Width: 1200, Height: 800},
		OnRange: func(from, _ string) {},
	}, "不填")
	if painted(field, "今天") {
		t.Fatal("a one-day panel offered 今天")
	}
	if !painted(field, fmt.Sprintf("%d 年 %d 月", time.Now().Year(), int(time.Now().Month()))) {
		t.Fatal("the one-day panel did not open on this month")
	}

	// A range keeps the shortcuts: they are what a range is for.
	rangeDriver := open(t, Spec{
		Label: "日期范围", Start: "2026-11-01", End: "2026-11-30", Grain: ByDay,
		Viewport: gfx.Rect{Width: 1200, Height: 800},
		OnRange:  func(from, to string) {},
	}, "2026-11-01 ~ 2026-11-30")
	for _, label := range []string{"今天", "近 7 天", "本周", "本月", "上月"} {
		if !painted(rangeDriver, label) {
			t.Fatalf("the range panel lost its %q shortcut", label)
		}
	}
}

// painted reports whether the frame paints a text, the panel's title included.
func painted(driver *app.Driver, want string) bool {
	for _, text := range driver.Snapshot().Texts {
		if text.Value == want {
			return true
		}
	}
	return false
}

// clickLabel presses the middle of the first control with the name, as a user
// would; the picker's field is named by its value, the panel's arrows by their
// action.
func clickLabel(t *testing.T, driver *app.Driver, name string) {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label != name || hit.IsLabel {
			continue
		}
		bounds := hit.Bounds
		if err := driver.Click(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("no control named %q on screen", name)
}

// TestMonthPeriodShiftKeepsTheSpan: the 月 arrows move whole months. A range
// ending on a 31st must keep its month: AddDate would normalize 31 Dec minus
// one month into 1 Dec, turning one month's range into two.
func TestMonthPeriodShiftKeepsTheSpan(t *testing.T) {
	cases := []struct {
		start, end         string
		wantStart, wantEnd string
	}{
		{"2026-12-01", "2026-12-31", "2026-11-01", "2026-11-30"},
		{"2026-03-01", "2026-03-31", "2026-02-01", "2026-02-28"},
		{"2026-01-01", "2026-01-31", "2025-12-01", "2025-12-31"},
		{"2026-11-01", "2027-02-28", "2026-10-01", "2027-01-31"},
	}
	for _, test := range cases {
		start, end := shiftPeriod(test.start, test.end, ByMonth, -1)
		if start != test.wantStart || end != test.wantEnd {
			t.Errorf("shift %s..%s = %s..%s, want %s..%s",
				test.start, test.end, start, end, test.wantStart, test.wantEnd)
		}
	}
	if start, end := shiftPeriod("2026-01-01", "2026-01-31", ByMonth, 1); start != "2026-02-01" || end != "2026-02-28" {
		t.Errorf("January forward = %s..%s, want February", start, end)
	}
}

// TestMinDateDisablesEarlierDays pins the lower bound: a day before MinDate
// paints disabled and a press on it picks nothing, while the bound itself is
// still a normal day.
func TestMinDateDisablesEarlierDays(t *testing.T) {
	start := "2026-11-20"
	state := NewState()
	view := func() {
		ui.Column().Fill().Children(func() {
			Picker(&state, Spec{
				Label: "开始时间", Start: start, Grain: ByDay,
				Fill: true, CloseOnPick: true,
				MinDate:  "2026-11-18",
				Viewport: gfx.Rect{Width: 1200, Height: 800},
				OnRange:  func(from, _ string) { start = from },
			})
		})
	}
	page := ui.NewPage(ui.PageConfig{View: view})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1200, Height: 800}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	clickLabel(t, driver, "2026-11-20")
	clickLabel(t, driver, "2026 年 11 月 17 日")
	if start != "2026-11-20" {
		t.Fatalf("a day before MinDate changed the field to %q", start)
	}
	if !painted(driver, "2026 年 11 月") {
		t.Fatal("picking a disabled day closed the panel")
	}
	clickLabel(t, driver, "2026 年 11 月 18 日")
	if start != "2026-11-18" {
		t.Fatalf("the first allowed day did not pick: %q", start)
	}
}
