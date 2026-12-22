package records

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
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
		kind: kindExpense, category: "餐饮美食", tags: []string{"同事"}, contains: "午餐",
	}}
	m.refilter()
	if len(m.shown) != 1 || m.shown[0].id != "mock-2" {
		t.Fatalf("the four-field AND condition left %+v", m.shown)
	}
	if m.stats != [3]int64{0, m.shown[0].amount, 0} {
		t.Fatalf("AND statistics = %v", m.stats)
	}

	// Selecting several tags in one condition requires every selected tag.
	m.filters = []filterCondition{{category: "餐饮美食", tags: []string{"日常", "同事"}}}
	m.refilter()
	if len(m.shown) != 1 || m.shown[0].id != "mock-2" {
		t.Fatalf("a multi-tag AND condition left %+v", m.shown)
	}

	// Separate conditions are alternatives.
	m.filters = []filterCondition{{kind: kindIncome}, {tags: []string{"通勤"}}}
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
	if len(m.filterDraft) != 1 || !blankFilterDraft(m.filterDraft[0]) {
		t.Fatal("clearing did not leave one blank draft condition")
	}
}

func blankFilterDraft(draft *filterDraftCondition) bool {
	return draft != nil && draft.kind == "" && draft.category == "" &&
		len(draft.tags) == 0 && draft.contains == ""
}

func focusedControlLabel(driver *app.Driver) string {
	snapshot := driver.Snapshot()
	for _, hit := range snapshot.Hits {
		if hit.ID == snapshot.Focused {
			return hit.Label
		}
	}
	return ""
}

func filterBadgeText(driver *app.Driver) string {
	snapshot := driver.Snapshot()
	button, ok := pagetest.FindHit(driver, func(hit gfx.Hit) bool {
		return hit.Label == "筛选" && hit.Role == gfx.RoleButton && !hit.IsLabel
	})
	if !ok {
		return ""
	}
	for _, label := range snapshot.Labels {
		if _, err := strconv.Atoi(label.Value); err != nil {
			continue
		}
		if label.Bounds.X >= button.Bounds.X+button.Bounds.Width/2 &&
			label.Bounds.X <= button.Bounds.Right()+20 &&
			label.Bounds.Y >= button.Bounds.Y-20 &&
			label.Bounds.Y <= button.Bounds.Y+button.Bounds.Height {
			return label.Value
		}
	}
	return ""
}

// TestRecordFilterDependencies drops a category or tag when a type change
// makes it unavailable; a valid pair survives.
func TestRecordFilterDependencies(t *testing.T) {
	m, _ := newTestModel(t)
	condition := newFilterDraftCondition(filterCondition{
		kind: kindExpense, category: "餐饮美食", tags: []string{"日常", "同事"},
	})
	m.filterKindChanged(condition)
	if condition.category != "餐饮美食" || !slices.Equal(condition.tags, []string{"日常", "同事"}) {
		t.Fatalf("a valid type change cleared %+v", condition)
	}

	condition.kind = kindIncome
	m.filterKindChanged(condition)
	if condition.category != "" || !slices.Equal(condition.tags, []string{"日常"}) {
		t.Fatalf("switching to 收入 left %+v, want only the still-valid 日常 tag", condition)
	}

	condition = newFilterDraftCondition(filterCondition{
		kind: kindExpense, category: "餐饮美食", tags: []string{"日常", "同事"},
	})
	condition.category = "交通出行"
	m.filterCategoryChanged(condition)
	if len(condition.tags) != 0 {
		t.Fatalf("switching category kept unavailable tags: %+v", condition)
	}
}

// TestFilterOptionsComeFromWorkspaceLabels keeps the category and tag
// choices populated from the workspace's labels even while the current range
// has no records.
func TestFilterOptionsComeFromWorkspaceLabels(t *testing.T) {
	m, _ := newTestModel(t)
	m.records, m.shown = nil, nil
	categories := m.filterCategoryChoices(kindExpense, "")
	for _, want := range []string{"餐饮美食", "交通出行"} {
		if !slices.Contains(categories, want) {
			t.Fatalf("empty-range categories lack %q: %v", want, categories)
		}
	}
	tags := m.filterTagChoices(kindExpense, "餐饮美食")
	for _, want := range []string{"三餐", "外卖"} {
		if !slices.Contains(tags, want) {
			t.Fatalf("餐饮美食's tag choices lack %q: %v", want, tags)
		}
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
	if len(m.filterDraft) != 1 || !blankFilterDraft(m.filterDraft[0]) {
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
	if got := focusedControlLabel(driver); got != "条件 1 类型" {
		t.Fatalf("the dialog opened with focus on %q, want 条件 1 类型", got)
	}
	for _, want := range []string{"条件 1 分类", "条件 1 标签", "条件 1 描述包含", "添加条件", "取消", "应用筛选"} {
		if err := driver.Key(gfx.KeyTab, 0); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if got := focusedControlLabel(driver); got != want {
			t.Fatalf("Tab focused %q, want %q", got, want)
		}
	}

	// Build one four-field AND condition. Nothing is applied while it is a
	// draft.
	pagetest.Click(t, driver, "条件 1 类型")
	pagetest.Click(t, driver, "收入")
	pagetest.Click(t, driver, "条件 1 分类")
	pagetest.Click(t, driver, "工资奖金")
	pagetest.Click(t, driver, "条件 1 标签")
	if !pagetest.HasControl(driver, "月薪") || pagetest.HasControl(driver, "三餐") {
		t.Fatal("the tag options were not narrowed to the chosen category")
	}
	pagetest.Click(t, driver, "月薪")
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	pagetest.Click(t, driver, "条件 1 描述包含")
	if err := driver.Type("到账"); err != nil {
		t.Fatal(err)
	}
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if got := m.filterDraft[0]; got.kind != kindIncome || got.category != "工资奖金" ||
		!slices.Equal(got.tags, []string{"月薪"}) || got.contains != "到账" {
		t.Fatalf("the draft condition = %+v", got)
	}
	if m.filtersActive() || !pagetest.Shows(driver, "早餐 · 豆浆油条") {
		t.Fatal("the draft filtered before 应用筛选")
	}
	pagetest.Click(t, driver, "应用筛选")
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if m.filterOpen || len(m.filters) != 1 || m.filters[0].kind != kindIncome ||
		m.filters[0].category != "工资奖金" || !slices.Equal(m.filters[0].tags, []string{"月薪"}) ||
		m.filters[0].contains != "到账" {
		t.Fatalf("应用筛选 left open=%v filters=%+v", m.filterOpen, m.filters)
	}
	if len(m.shown) != 1 || m.shown[0].description != "工资到账" {
		t.Fatalf("the AND condition left %+v", m.shown)
	}
	if pagetest.Shows(driver, "已筛选：") {
		t.Fatal("the old filter summary text is still painted")
	}
	if got := filterBadgeText(driver); got != "1" {
		t.Fatalf("the filter badge = %q, want 1", got)
	}
	if !pagetest.Shows(driver, "共 1 条") {
		t.Fatal("the pager did not report the applied condition")
	}

	// Cancel keeps the applied condition even after editing the draft.
	pagetest.Click(t, driver, "筛选")
	if got := m.filterDraft[0]; got.kind != kindIncome || got.category != "工资奖金" ||
		!slices.Equal(got.tags, []string{"月薪"}) || got.contains != "到账" {
		t.Fatalf("the dialog did not prefill the applied condition: %+v", got)
	}
	pagetest.Click(t, driver, "条件 1 类型")
	pagetest.Click(t, driver, "转账")
	pagetest.Click(t, driver, "取消")
	if len(m.filters) != 1 || m.filters[0].kind != kindIncome || len(m.shown) != 1 {
		t.Fatal("取消 committed an unapplied draft change")
	}

	// A second condition is OR-ed with the first. Its tags are a multi-select
	// from the chosen category, and all of them must be on the record.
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
	pagetest.Click(t, driver, "条件 2 分类")
	pagetest.Click(t, driver, "餐饮美食")
	pagetest.Click(t, driver, "条件 2 标签")
	pagetest.Click(t, driver, "日常")
	pagetest.Click(t, driver, "同事")
	if got := m.filterDraft[1].tags; len(got) != 2 ||
		!slices.Contains(got, "日常") || !slices.Contains(got, "同事") {
		t.Fatalf("multi-select 标签 kept %v", got)
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	pagetest.Advance(t, driver, 50*time.Millisecond)
	pagetest.Click(t, driver, "应用筛选")
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if len(m.filters) != 2 || len(m.shown) != 2 {
		t.Fatalf("the OR filter left %d conditions and %d rows", len(m.filters), len(m.shown))
	}
	if got := filterBadgeText(driver); got != "2" {
		t.Fatalf("the filter badge = %q, want 2", got)
	}
	for _, want := range []string{"工资到账", "午餐 · 公司楼下"} {
		if !pagetest.Shows(driver, want) {
			t.Fatalf("the OR filter hid %q", want)
		}
	}
	for _, hidden := range []string{"早餐 · 豆浆油条", "地铁通勤", "转卖旧相机"} {
		if pagetest.Shows(driver, hidden) {
			t.Fatalf("the OR filter left %q, which does not satisfy any condition", hidden)
		}
	}

	// 清除筛选 clears both applied conditions and the draft.
	pagetest.Click(t, driver, "筛选")
	pagetest.Click(t, driver, "清除筛选")
	pagetest.Advance(t, driver, 100*time.Millisecond)
	if m.filterOpen || m.filtersActive() || len(m.shown) != all ||
		!pagetest.Shows(driver, "早餐 · 豆浆油条") {
		t.Fatal("清除筛选 did not restore every row")
	}
	if got := filterBadgeText(driver); got != "" {
		t.Fatalf("clearing filters left badge %q", got)
	}

	// A category without any configured or used tags disables its tag picker
	// and says why, instead of opening an empty popup.
	pagetest.Click(t, driver, "筛选")
	pagetest.Click(t, driver, "条件 1 分类")
	pagetest.Click(t, driver, "贷款还款")
	if !pagetest.Shows(driver, "没有可选标签") {
		t.Fatal("a category without tags did not explain its disabled tag picker")
	}
	if _, ok := pagetest.FindHit(driver, func(hit gfx.Hit) bool {
		return hit.Label == "条件 1 标签" && hit.Disabled
	}); !ok {
		t.Fatal("the tag picker stayed enabled when it had no options")
	}
	pagetest.Click(t, driver, "取消")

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
