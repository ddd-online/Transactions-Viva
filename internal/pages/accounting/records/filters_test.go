package records

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/pages/pagetest"
)

// TestRecordFilterConditions checks the two levels of the filter: every set
// field of one condition is AND-ed, while separate conditions are OR-ed.
func TestRecordFilterConditions(t *testing.T) {
	m, _ := newTestModel(t)
	all := len(m.shown)
	if all == 0 || m.rangeCount != all {
		t.Fatalf("all rows = %d, range count = %d", all, m.rangeCount)
	}

	// A single type condition.
	m.filters = []filterCondition{{kind: kindIncome}}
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

	// All four fields in one condition must hold for the same record.
	m.filters = []filterCondition{{
		kind: kindExpense, category: "餐饮美食", tag: "同事", contains: "午餐",
	}}
	m.refilter()
	if len(m.shown) != 1 || m.shown[0].id != "mock-2" {
		t.Fatalf("the four-field AND condition left %+v", m.shown)
	}
	if m.stats != [3]int64{0, m.shown[0].amount, 0} {
		t.Fatalf("AND statistics = %v", m.stats)
	}

	// Separate conditions are alternatives.
	m.filters = []filterCondition{{kind: kindIncome}, {tag: "通勤"}}
	m.refilter()
	want := map[string]bool{
		"mock-3": true, "mock-4": true, "mock-9": true, "mock-11": true,
		"mock-14": true, "mock-19": true,
	}
	if len(m.shown) != len(want) {
		t.Fatalf("OR conditions left %d rows, want %d", len(m.shown), len(want))
	}
	for _, rec := range m.shown {
		if !want[rec.id] {
			t.Fatalf("OR conditions left unexpected row %s", rec.id)
		}
	}
	if m.rangeCount != all {
		t.Fatalf("the OR filter changed the range count from %d to %d", all, m.rangeCount)
	}

	// 描述包含 searches the description, not categories or tags.
	m.filters = []filterCondition{{contains: "交通出行"}}
	m.refilter()
	if len(m.shown) != 0 {
		t.Fatalf("描述包含 matched a non-description field: %+v", m.shown)
	}

	m.clearFilters()
	if m.filtersActive() || len(m.shown) != all {
		t.Fatalf("clearing left %d of %d rows", len(m.shown), all)
	}
	if len(m.filterDraft) != 1 || m.filterDraft[0] == nil ||
		*m.filterDraft[0] != (filterCondition{}) {
		t.Fatal("clearing did not leave one blank draft condition")
	}
}

// TestRecordFilterDependencies drops a category or tag when a type change
// makes it unavailable; a valid pair survives.
func TestRecordFilterDependencies(t *testing.T) {
	m, _ := newTestModel(t)
	condition := &filterCondition{kind: kindExpense, category: "餐饮美食", tag: "同事"}
	m.filterKindChanged(condition)
	if condition.category != "餐饮美食" || condition.tag != "同事" {
		t.Fatalf("a valid type change cleared %+v", condition)
	}

	condition.kind = kindIncome
	m.filterKindChanged(condition)
	if condition.category != "" || condition.tag != "" {
		t.Fatalf("switching to 收入 kept an unavailable category or tag: %+v", condition)
	}

	condition = &filterCondition{kind: kindExpense, category: "餐饮美食", tag: "同事"}
	condition.category = "交通出行"
	m.filterCategoryChanged(condition)
	if condition.tag != "" {
		t.Fatalf("switching category kept an unavailable tag: %+v", condition)
	}
}

// TestRecordFilterDraftList exercises the add/remove actions without a dialog:
// the list always keeps at least one condition slot.
func TestRecordFilterDraftList(t *testing.T) {
	m, _ := newTestModel(t)
	m.openFilters()
	m.addFilterCondition()
	if len(m.filterDraft) != 2 {
		t.Fatalf("添加条件 left %d draft conditions", len(m.filterDraft))
	}
	m.removeFilterCondition(1)
	if len(m.filterDraft) != 1 {
		t.Fatalf("删除条件 left %d draft conditions", len(m.filterDraft))
	}
	m.removeFilterCondition(0)
	if len(m.filterDraft) != 1 || m.filterDraft[0] == nil || *m.filterDraft[0] != (filterCondition{}) {
		t.Fatalf("removing the last slot left %+v", m.filterDraft)
	}
}

// TestRecordFilterControls drives the real painter and input: 筛选 opens the
// condition builder, a condition's fields are AND-ed, adding a condition makes
// another OR group, and clearing restores the rows.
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
	if pagetest.HasControl(driver, "条件 1 类型") {
		t.Fatal("the condition fields are on the page instead of inside the dialog")
	}

	pagetest.Click(t, driver, "筛选")
	if !m.filterOpen || !pagetest.Shows(driver, "筛选记录") {
		t.Fatal("筛选 did not open the filter dialog")
	}
	for _, name := range []string{"条件 1 类型", "条件 1 分类", "条件 1 标签", "条件 1 描述包含", "添加条件"} {
		if !pagetest.HasControl(driver, name) {
			t.Fatalf("the filter dialog has no %q", name)
		}
	}

	// Build one four-field AND condition. Nothing is applied while it is a
	// draft.
	pagetest.Click(t, driver, "条件 1 类型")
	pagetest.Click(t, driver, "收入")
	pagetest.Click(t, driver, "条件 1 分类")
	pagetest.Click(t, driver, "工资奖金")
	pagetest.Click(t, driver, "条件 1 标签")
	pagetest.Click(t, driver, "月薪")
	pagetest.Click(t, driver, "条件 1 描述包含")
	if err := driver.Type("到账"); err != nil {
		t.Fatal(err)
	}
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if got := m.filterDraft[0]; got.kind != kindIncome || got.category != "工资奖金" ||
		got.tag != "月薪" || got.contains != "到账" {
		t.Fatalf("the draft condition = %+v", got)
	}
	if m.filtersActive() || !pagetest.Shows(driver, "早餐 · 豆浆油条") {
		t.Fatal("the draft filtered before 应用筛选")
	}
	pagetest.Click(t, driver, "应用筛选")
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if m.filterOpen || len(m.filters) != 1 || m.filters[0] != (filterCondition{
		kind: kindIncome, category: "工资奖金", tag: "月薪", contains: "到账",
	}) {
		t.Fatalf("应用筛选 left open=%v filters=%+v", m.filterOpen, m.filters)
	}
	if len(m.shown) != 1 || m.shown[0].description != "工资到账" {
		t.Fatalf("the AND condition left %+v", m.shown)
	}
	if !pagetest.Shows(driver, "已筛选：收入") ||
		!pagetest.Shows(driver, "共 1 条") {
		t.Fatal("the toolbar or pager did not report the applied condition")
	}

	// Cancel keeps the applied condition even after editing the draft.
	pagetest.Click(t, driver, "筛选")
	if got := m.filterDraft[0]; got.kind != kindIncome || got.category != "工资奖金" ||
		got.tag != "月薪" || got.contains != "到账" {
		t.Fatalf("the dialog did not prefill the applied condition: %+v", got)
	}
	pagetest.Click(t, driver, "条件 1 类型")
	pagetest.Click(t, driver, "转账")
	pagetest.Click(t, driver, "取消")
	if len(m.filters) != 1 || m.filters[0].kind != kindIncome || len(m.shown) != 1 {
		t.Fatal("取消 committed an unapplied draft change")
	}

	// A second condition is OR-ed with the first. Its tag is chosen from tags
	// present on records even when the default label table does not list it.
	pagetest.Click(t, driver, "筛选")
	pagetest.Click(t, driver, "添加条件")
	if len(m.filterDraft) != 2 {
		t.Fatalf("添加条件 left %d draft conditions", len(m.filterDraft))
	}
	pagetest.Click(t, driver, "删除条件 2")
	if len(m.filterDraft) != 1 {
		t.Fatalf("删除条件 2 left %d draft conditions", len(m.filterDraft))
	}
	pagetest.Click(t, driver, "添加条件")
	pagetest.Click(t, driver, "条件 2 标签")
	pagetest.Click(t, driver, "日常")
	pagetest.Click(t, driver, "应用筛选")
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if len(m.filters) != 2 || len(m.shown) != 5 {
		t.Fatalf("the OR filter left %d conditions and %d rows", len(m.filters), len(m.shown))
	}
	if !strings.Contains(m.filterSummary(), " 或 ") {
		t.Fatalf("the summary does not join conditions with 或: %q", m.filterSummary())
	}
	for _, want := range []string{"工资到账", "早餐 · 豆浆油条", "午餐 · 公司楼下", "转卖旧相机", "咖啡续杯"} {
		if !pagetest.Shows(driver, want) {
			t.Fatalf("the OR filter hid %q", want)
		}
	}
	if pagetest.Shows(driver, "地铁通勤") {
		t.Fatal("the OR filter left a row satisfying neither condition")
	}

	// 清除筛选 clears both applied conditions and the draft.
	pagetest.Click(t, driver, "筛选")
	pagetest.Click(t, driver, "清除筛选")
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if m.filterOpen || m.filtersActive() || len(m.shown) != all ||
		!pagetest.Shows(driver, "早餐 · 豆浆油条") {
		t.Fatal("清除筛选 did not restore every row")
	}

	// A description substring with no matches shows the filtered empty state,
	// whose button clears the filter and restores the rows.
	pagetest.Click(t, driver, "筛选")
	pagetest.Click(t, driver, "条件 1 描述包含")
	if err := driver.Type("没有这样的记录"); err != nil {
		t.Fatal(err)
	}
	pagetest.Click(t, driver, "应用筛选")
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if !pagetest.Shows(driver, "没有匹配的记录") {
		t.Fatal("a condition without matches did not show the filtered empty state")
	}
	pagetest.Click(t, driver, "清除筛选")
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if !pagetest.Shows(driver, "早餐 · 豆浆油条") || m.filtersActive() {
		t.Fatal("the empty state's 清除筛选 did not restore every row")
	}
}
