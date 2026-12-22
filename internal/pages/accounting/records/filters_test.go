package records

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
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

	m.filterKind = kindIncome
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

	m.filterKind = kindExpense
	m.filterQuery = "通勤"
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

	m.filterQuery = "工资"
	m.refilter()
	if len(m.shown) != 0 || m.rangeCount != all {
		t.Fatalf("支出 + 工资 left %d rows from %d", len(m.shown), m.rangeCount)
	}

	m.clearFilters()
	if m.filterKind != "" || m.filterQuery != "" || len(m.shown) != all {
		t.Fatalf("clearing left kind=%q query=%q rows=%d, want %d",
			m.filterKind, m.filterQuery, len(m.shown), all)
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
		m.filterQuery = test.query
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

// TestRecordFilterControls drives the real painter and input: 筛选 opens the
// dialog, 应用筛选 narrows the table, 取消 keeps the applied filters, and the
// filter can be cleared from the dialog or from the filtered empty state.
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
	if !pagetest.HasControl(driver, "筛选") {
		t.Fatal("the toolbar has no 筛选 button")
	}
	if pagetest.HasControl(driver, "搜索记录") {
		t.Fatal("the search field is on the page instead of inside the dialog")
	}

	// Opening the dialog alone does not filter; only applying its draft does.
	pagetest.Click(t, driver, "筛选")
	if !m.filterOpen || !pagetest.Shows(driver, "筛选记录") {
		t.Fatal("筛选 did not open the filter dialog")
	}
	if !pagetest.HasControl(driver, "搜索记录") {
		t.Fatal("the filter dialog has no search field")
	}
	pagetest.Click(t, driver, "收入")
	if m.filterKind != "" || !pagetest.Shows(driver, "早餐 · 豆浆油条") {
		t.Fatal("choosing a type in the dialog filtered before 应用筛选")
	}
	pagetest.Click(t, driver, "应用筛选")
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if m.filterOpen || m.filterKind != kindIncome || m.filterQuery != "" {
		t.Fatalf("应用筛选 left open=%v kind=%q query=%q", m.filterOpen, m.filterKind, m.filterQuery)
	}
	if !pagetest.Shows(driver, "工资到账") || pagetest.Shows(driver, "早餐 · 豆浆油条") {
		t.Fatal("应用筛选 did not narrow the table to income rows")
	}
	if got := len(m.shown); got == 0 || got >= all {
		t.Fatalf("收入 left %d of %d rows", got, all)
	}
	if !pagetest.Shows(driver, "已筛选：收入") || !pagetest.Shows(driver, "共 4 条") {
		t.Fatal("the toolbar or pager did not report the active income filter")
	}

	// A cancelled edit keeps the previously applied filter.
	pagetest.Click(t, driver, "筛选")
	if m.filterDraftKind != kindIncome {
		t.Fatalf("the dialog opened with draft kind %q, want 收入", m.filterDraftKind)
	}
	pagetest.Click(t, driver, "支出")
	pagetest.Click(t, driver, "取消")
	if m.filterKind != kindIncome || pagetest.Shows(driver, "早餐 · 豆浆油条") {
		t.Fatal("取消 committed an unapplied type change")
	}

	// A keyword narrows the draft only once it is applied.
	pagetest.Click(t, driver, "筛选")
	pagetest.Click(t, driver, "搜索记录")
	if err := driver.Type("到账"); err != nil {
		t.Fatal(err)
	}
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if m.filterQuery != "" || len(m.shown) == 0 || m.shown[0].description != "工资到账" {
		t.Fatal("typing in the dialog filtered before 应用筛选")
	}
	if !pagetest.Shows(driver, "转卖旧相机") {
		t.Fatal("the live table changed while the keyword was only a draft")
	}
	pagetest.Click(t, driver, "应用筛选")
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if m.filterQuery != "到账" || len(m.shown) != 1 || m.shown[0].description != "工资到账" {
		t.Fatalf("搜索工资 left query=%q rows=%v", m.filterQuery, m.shown)
	}
	if pagetest.Shows(driver, "转卖旧相机") {
		t.Fatal("the applied keyword left another income row visible")
	}
	if !pagetest.Shows(driver, "已筛选：收入 · “到账”") {
		t.Fatal("the toolbar did not summarize the active type and keyword")
	}

	// 清除筛选 in the dialog clears both filters and closes it.
	pagetest.Click(t, driver, "筛选")
	if m.filterDraftQuery.Text() != "到账" {
		t.Fatalf("the dialog did not prefill the applied keyword: %q", m.filterDraftQuery.Text())
	}
	pagetest.Click(t, driver, "清除筛选")
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if m.filterOpen || m.filterKind != "" || m.filterQuery != "" {
		t.Fatalf("清除筛选 left open=%v kind=%q query=%q", m.filterOpen, m.filterKind, m.filterQuery)
	}
	if m.filterDraftKind != "" || m.filterDraftQuery.Text() != "" {
		t.Fatal("清除筛选 left the draft behind")
	}
	if len(m.shown) != all || !pagetest.Shows(driver, "早餐 · 豆浆油条") {
		t.Fatal("清除筛选 did not restore every row")
	}

	// A keyword without matches shows the filtered empty state, whose button
	// clears the filter without touching the ledger or time range.
	pagetest.Click(t, driver, "筛选")
	pagetest.Click(t, driver, "搜索记录")
	if err := driver.Type("没有这样的记录"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if m.filterOpen || m.filterQuery != "没有这样的记录" {
		t.Fatalf("Enter did not apply the keyword: open=%v query=%q", m.filterOpen, m.filterQuery)
	}
	if !pagetest.Shows(driver, "没有匹配的记录") {
		t.Fatal("a search without matches did not show the filtered empty state")
	}
	pagetest.Click(t, driver, "清除筛选")
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if !pagetest.Shows(driver, "早餐 · 豆浆油条") || m.filtersActive() {
		t.Fatal("the empty state's 清除筛选 did not restore every row")
	}
}
