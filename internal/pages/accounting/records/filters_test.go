package records

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/pages/pagetest"
)

// TestRecordFilters narrows the page in memory: a type, a search phrase or
// both, with the statistics following the rows that remain.
func TestRecordFilters(t *testing.T) {
	m, _ := newTestModel(t)
	all := len(m.shown)
	if all == 0 || m.rangeCount != all {
		t.Fatalf("all rows = %d, range count = %d", all, m.rangeCount)
	}

	m.kind = kindIncome
	m.refilter()
	if len(m.shown) == 0 {
		t.Fatal("收入 left no rows")
	}
	var income int64
	for _, rec := range m.shown {
		if rec.kind != kindIncome {
			t.Fatalf("收入 left a %q row", rec.kind)
		}
		income += rec.amount
	}
	if m.stats != [3]int64{income, 0, 0} {
		t.Fatalf("income statistics = %v, want [%d 0 0]", m.stats, income)
	}
	if m.rangeCount != all {
		t.Fatalf("the type filter changed the range count from %d to %d", all, m.rangeCount)
	}

	m.kind = kindExpense
	m.query.SetText("通勤")
	m.refilter()
	if len(m.shown) == 0 {
		t.Fatal("支出 + 通勤 left no rows")
	}
	var expense int64
	for _, rec := range m.shown {
		if rec.kind != kindExpense || !rec.matches("通勤") {
			t.Fatalf("支出 + 通勤 left %+v", rec)
		}
		expense += rec.amount
	}
	if m.stats != [3]int64{0, expense, 0} {
		t.Fatalf("expense statistics = %v, want [0 %d 0]", m.stats, expense)
	}

	m.query.SetText("工资")
	m.refilter()
	if len(m.shown) != 0 || m.rangeCount != all {
		t.Fatalf("支出 + 工资 left %d rows from %d", len(m.shown), m.rangeCount)
	}

	m.clearFilters()
	if m.kind != "" || m.query.Text() != "" || len(m.shown) != all {
		t.Fatalf("clearing left kind=%q query=%q rows=%d, want %d", m.kind, m.query.Text(), len(m.shown), all)
	}
}

// TestRecordSearchMatchesRecordFields checks the words the page already shows
// are the words it searches: description, category, tag and type label.
func TestRecordSearchMatchesRecordFields(t *testing.T) {
	m, _ := newTestModel(t)
	cases := []struct {
		query, id string
	}{
		{"豆浆", "mock-1"},   // description
		{"交通出行", "mock-3"}, // category
		{"同事", "mock-2"},   // tag
		{"支出", "mock-1"},   // transaction type label
	}
	for _, test := range cases {
		m.query.SetText(test.query)
		m.refilter()
		found := false
		for _, rec := range m.shown {
			if rec.id == test.id {
				found = true
			}
		}
		if !found {
			t.Errorf("search %q did not find %q", test.query, test.id)
		}
	}
}

// TestRecordFilterControls drives the real painter and input: the type
// segments, the search field and 清除筛选 all narrow and restore the table.
func TestRecordFilterControls(t *testing.T) {
	m, _ := newTestModel(t)
	all := len(m.shown)
	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: m.View, Theme: &theme})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1440, Height: 900}), nil)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	t.Cleanup(driver.Close)
	pagetest.Advance(t, driver, 200*time.Millisecond)

	if !pagetest.Shows(driver, "早餐 · 豆浆油条") {
		t.Fatal("the page did not show its unfiltered rows")
	}
	pagetest.Click(t, driver, "收入")
	if !pagetest.Shows(driver, "工资到账") {
		t.Fatal("收入 did not keep the income row")
	}
	if pagetest.Shows(driver, "早餐 · 豆浆油条") {
		t.Fatal("收入 did not hide the expense rows")
	}
	if got := len(m.shown); got == 0 || got >= all {
		t.Fatalf("收入 left %d of %d rows", got, all)
	}
	if !pagetest.Shows(driver, "4 / 20 条") {
		t.Fatal("the active filter did not report how many rows it left")
	}

	pagetest.Click(t, driver, "搜索记录")
	if err := driver.Type("工资"); err != nil {
		t.Fatal(err)
	}
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if !pagetest.Shows(driver, "工资到账") {
		t.Fatal("搜索工资 did not keep the matching income row")
	}
	if pagetest.Shows(driver, "转卖旧相机") {
		t.Fatal("搜索工资 did not hide the other income rows")
	}

	pagetest.Click(t, driver, "清除筛选")
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if m.kind != "" || m.query.Text() != "" {
		t.Fatalf("清除筛选 left kind=%q query=%q", m.kind, m.query.Text())
	}
	if len(m.shown) != all || !pagetest.Shows(driver, "早餐 · 豆浆油条") {
		t.Fatal("清除筛选 did not restore every row")
	}

	pagetest.Click(t, driver, "搜索记录")
	if err := driver.Type("没有这样的记录"); err != nil {
		t.Fatal(err)
	}
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if !pagetest.Shows(driver, "没有匹配的记录") {
		t.Fatal("a search without matches did not show the filtered empty state")
	}
	pagetest.Click(t, driver, "清除筛选")
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if !pagetest.Shows(driver, "早餐 · 豆浆油条") {
		t.Fatal("清除筛选 did not leave the filtered empty state")
	}
}
