package desktop

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/config"
	"transactions/internal/pages/pagetest"
	"transactions/internal/store/storetest"
)

// sidebarHit finds one navigation control in a compact column. The name alone
// is ambiguous once 待办 is both a section and its first tab, so the column's
// x separates the primary rail from the secondary card.
func sidebarHit(t *testing.T, driver *app.Driver, label string, x float32) gfx.Hit {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == label && hit.Role == gfx.RoleMenuItem && hit.Bounds.X == x {
			return hit
		}
	}
	t.Fatalf("no navigation item %q at x=%v", label, x)
	return gfx.Hit{}
}

// sidebarMenuPoint returns the middle of a blank-area menu target. The primary
// surface is labelled 侧栏; the compact second-level card is labelled 二级导航.
func sidebarMenuPoint(t *testing.T, driver *app.Driver, label string) (float32, float32) {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == label && hit.Role == gfx.RoleGroup {
			return hit.Bounds.X + hit.Bounds.Width/2, hit.Bounds.Y + hit.Bounds.Height/2
		}
	}
	t.Fatalf("no sidebar menu target %q", label)
	return 0, 0
}

func openSidebarMenu(t *testing.T, driver *app.Driver, label string) {
	t.Helper()
	x, y := sidebarMenuPoint(t, driver, label)
	if err := driver.ClickButton(x, y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	settle(t, driver)
}

func collapseSidebar(t *testing.T, driver *app.Driver) {
	t.Helper()
	openSidebarMenu(t, driver, "侧栏")
	if !pagetest.HasControl(driver, "收起侧栏") {
		t.Fatal("right-clicking the blank sidebar did not open its menu")
	}
	click(t, driver, "收起侧栏")
	settle(t, driver)
}

func clickSidebarItem(t *testing.T, driver *app.Driver, label string, x float32) {
	t.Helper()
	hit := sidebarHit(t, driver, label, x)
	if err := driver.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	settle(t, driver)
}

func tooltipLabel(driver *app.Driver) (string, gfx.Rect) {
	var out strings.Builder
	var bounds gfx.Rect
	found := false
	for _, label := range driver.Snapshot().Labels {
		if label.Layer != ui.TooltipLayer {
			continue
		}
		out.WriteString(label.Value)
		b := label.Bounds
		if !found {
			bounds, found = b, true
			continue
		}
		left, top := min(bounds.X, b.X), min(bounds.Y, b.Y)
		right, bottom := max(bounds.X+bounds.Width, b.X+b.Width), max(bounds.Y+bounds.Height, b.Y+b.Height)
		bounds = gfx.Rect{X: left, Y: top, Width: right - left, Height: bottom - top}
	}
	return out.String(), bounds
}

func secondaryCard(driver *app.Driver, theme gfx.Theme) (gfx.Rect, bool) {
	for _, primitive := range driver.Snapshot().Primitives {
		bounds := primitive.Bounds
		if bounds.X == float32(driver.Snapshot().Width)-contentCardMargin-sidebarSecondaryWidth &&
			bounds.Width == sidebarSecondaryWidth &&
			bounds.Height > 200 && primitive.Radius == theme.Metrics.RadiusSurface &&
			primitive.Color == theme.Border {
			return bounds, true
		}
	}
	return gfx.Rect{}, false
}

// TestSidebarToggleLivesOnTheEmptySurface checks the right-click contract: no
// permanent toggle button, a secondary press on a real row belongs to that
// row, and the blank primary rail and second-level card both open the menu.
func TestSidebarToggleLivesOnTheEmptySurface(t *testing.T) {
	driver, model := open(t)
	if pagetest.HasControl(driver, "收起侧栏") {
		t.Fatal("the sidebar still has a permanent toggle button")
	}
	nav, ok := controlBounds(driver, "记账")
	if !ok {
		t.Fatal("the expanded sidebar has no 记账 row")
	}
	if err := driver.ClickButton(nav.X+nav.Width/2, nav.Y+nav.Height/2, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	settle(t, driver)
	if pagetest.HasControl(driver, "收起侧栏") {
		t.Fatal("right-clicking a navigation row opened the sidebar toggle menu")
	}

	openSidebarMenu(t, driver, "侧栏")
	if !pagetest.HasControl(driver, "收起侧栏") {
		t.Fatal("right-clicking the blank sidebar did not open 收起侧栏")
	}
	click(t, driver, "收起侧栏")
	settle(t, driver)
	if !model.config.SidebarCollapsed {
		t.Fatal("the sidebar menu did not persist the collapsed state")
	}
	if pagetest.HasControl(driver, "展开侧栏") {
		t.Fatal("the compact sidebar still has a permanent expand button")
	}

	openSidebarMenu(t, driver, "二级导航")
	if !pagetest.HasControl(driver, "展开侧栏") {
		t.Fatal("right-clicking the blank second-level card did not open 展开侧栏")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	settle(t, driver)
	if pagetest.HasControl(driver, "展开侧栏") {
		t.Fatal("Escape did not dismiss the sidebar menu")
	}

	openSidebarMenu(t, driver, "侧栏")
	if !pagetest.HasControl(driver, "展开侧栏") {
		t.Fatal("right-clicking the blank compact rail did not open 展开侧栏")
	}
	click(t, driver, "展开侧栏")
	settle(t, driver)
	if model.config.SidebarCollapsed {
		t.Fatal("the sidebar menu did not expand the rail")
	}
}

// TestSidebarCollapsesIntoCompactIconNavigation covers the whole compact rail:
// the primary buttons shrink to 32px icon keys with no painted label, the
// active section and tab both carry selection, the second-level card is a card
// like the main surface, and every icon key has its name on hover.
func TestSidebarCollapsesIntoCompactIconNavigation(t *testing.T) {
	driver, model := open(t)
	ledger, ok := controlBounds(driver, "账本")
	if !ok {
		t.Fatal("the content toolbar has no ledger selector")
	}
	collapseSidebar(t, driver)
	if !model.config.SidebarCollapsed {
		t.Fatal("收起侧栏 did not persist the collapsed state")
	}
	compactLedger, ok := controlBounds(driver, "账本")
	if !ok {
		t.Fatal("the content toolbar lost its ledger selector")
	}
	if got, want := ledger.X-compactLedger.X, sidebarWidth-sidebarCompactWidth; got != want {
		t.Fatalf("the main card moved by %vpx when collapsing, want the whole %vpx rail difference", got, want)
	}

	metrics := model.theme.Metrics
	leading := metrics.GapItem
	windowWidth := float32(driver.Snapshot().Width)
	secondary := windowWidth - contentCardMargin - sidebarSecondaryWidth + 1 + leading
	primaryLabels := []string{"记账", "股票", "待办", "事件", "日记", "笔记", "设置"}
	primary := map[string]gfx.Hit{}
	for _, label := range primaryLabels {
		hit := sidebarHit(t, driver, label, leading)
		primary[label] = hit
		if hit.Bounds.Width != metrics.ControlHeight || hit.Bounds.Height != metrics.ControlHeight {
			t.Fatalf("%s hit = %v, want a %v square", label, hit.Bounds, metrics.ControlHeight)
		}
		if showsIn(driver, label, hit.Bounds) {
			t.Fatalf("%s still paints its label in the compact rail", label)
		}
	}
	if !primary["记账"].Selected {
		t.Fatal("the active section is not marked selected")
	}
	if primary["股票"].Selected {
		t.Fatal("an inactive section is marked selected")
	}

	for index, label := range []string{"记录", "分析", "标签", "模板"} {
		hit := sidebarHit(t, driver, label, secondary)
		if hit.Bounds.Width != metrics.ControlHeight || hit.Bounds.Height != metrics.ControlHeight {
			t.Fatalf("secondary %s hit = %v, want a %v square", label, hit.Bounds, metrics.ControlHeight)
		}
		if showsIn(driver, label, hit.Bounds) {
			t.Fatalf("secondary %s still paints its label in the compact rail", label)
		}
		if hit.Selected != (index == 0) {
			t.Fatalf("secondary %s selected = %v", label, hit.Selected)
		}
	}
	card, ok := secondaryCard(driver, model.theme)
	if !ok {
		t.Fatal("the compact sidebar did not paint its second-level card")
	}
	if card.X != windowWidth-contentCardMargin-sidebarSecondaryWidth ||
		card.Width != sidebarSecondaryWidth ||
		card.Y != 36 || card.Y+card.Height != float32(driver.Snapshot().Height)-contentCardMargin {
		t.Fatalf("secondary card = %v, want the compact card inset from the titlebar and bottom edge", card)
	}
	if got := model.contentTrailingMargin(); got != secondaryRailGap {
		t.Fatalf("gap between the cards = %v, want %v", got, secondaryRailGap)
	}

	tooltips := make(map[string]gfx.Rect, len(primaryLabels)+5)
	for label, hit := range primary {
		tooltips[label] = hit.Bounds
	}
	for _, label := range []string{"记录", "分析", "标签", "模板"} {
		tooltips[label] = sidebarHit(t, driver, label, secondary).Bounds
	}
	leftward := map[string]bool{"记录": true, "分析": true, "标签": true, "模板": true}
	for label, bounds := range tooltips {
		if err := driver.Move(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
			t.Fatal(err)
		}
		settle(t, driver)
		got, tip := tooltipLabel(driver)
		if got != label {
			t.Fatalf("tooltip over %s = %q", label, got)
		}
		if leftward[label] {
			if tip.X+tip.Width > bounds.X+0.5 {
				t.Fatalf("secondary tooltip %q runs right of its icon: tip=%v, icon=%v", label, tip, bounds)
			}
		} else if tip.X < bounds.X+bounds.Width-0.5 {
			t.Fatalf("left-rail tooltip %q does not open to the right: tip=%v, icon=%v", label, tip, bounds)
		}
	}
}

// TestCompactSidebarFollowsSectionAndOmitsEmptyCards switches through sections
// while compact: the secondary card shows the active section's tabs, a tab
// click changes only the chosen tab, and sections without tabs leave the
// extra card out.
func TestCompactSidebarFollowsSectionAndOmitsEmptyCards(t *testing.T) {
	driver, model := open(t)
	collapseSidebar(t, driver)
	if got := model.contentTrailingMargin(); got != secondaryRailGap {
		t.Fatalf("compact rail gap = %v, want %v", got, secondaryRailGap)
	}
	leading := model.theme.Metrics.GapItem
	secondary := float32(driver.Snapshot().Width) - contentCardMargin - sidebarSecondaryWidth + 1 + leading

	clickSidebarItem(t, driver, "股票", leading)
	if model.section != SectionStock {
		t.Fatalf("section = %v, want stock", model.section)
	}
	for _, label := range []string{"账户", "记录", "观察", "心得", "天梯"} {
		sidebarHit(t, driver, label, secondary)
	}
	if !sidebarHit(t, driver, "账户", secondary).Selected {
		t.Fatal("the stock account tab should be selected")
	}
	clickSidebarItem(t, driver, "观察", secondary)
	if model.section != SectionStock || model.pageFor(SectionStock).Tab() != 2 {
		t.Fatalf("after 观察: section=%v tab=%d", model.section, model.pageFor(SectionStock).Tab())
	}
	if !sidebarHit(t, driver, "观察", secondary).Selected {
		t.Fatal("the chosen secondary tab is not marked selected")
	}

	for _, test := range []struct {
		label   string
		section Section
	}{
		{"事件", SectionEvents},
		{"日记", SectionDiary},
		{"设置", SectionSettings},
	} {
		clickSidebarItem(t, driver, test.label, leading)
		if model.section != test.section {
			t.Fatalf("%s opened section %v", test.label, model.section)
		}
		if _, ok := secondaryCard(driver, model.theme); ok {
			t.Fatalf("%s kept an empty second-level card", test.label)
		}
		if got := model.contentTrailingMargin(); got != contentCardMargin {
			t.Fatalf("%s: outer margin = %v, want %v", test.label, got, contentCardMargin)
		}
		if !sidebarHit(t, driver, test.label, leading).Selected {
			t.Fatalf("%s is not marked selected", test.label)
		}
	}
}

// TestTabbedSectionsDeclareOneIconPerTab keeps the compact rail's second-level
// card complete: every real tab has a glyph in the same order as its label.
func TestTabbedSectionsDeclareOneIconPerTab(t *testing.T) {
	_, model := open(t)
	for _, entry := range sectionEntries {
		set := model.pageFor(entry.section)
		labels, icons := set.Tabs(), set.TabIcons()
		if len(labels) != len(icons) {
			t.Fatalf("%s declares %d tabs but %d icons", entry.label, len(labels), len(icons))
		}
	}
}

// TestSidebarCollapseIsRemembered saves the preference, opens a second model
// from that file, and checks that it starts compact without touching the
// workspace or its current section.
func TestSidebarCollapseIsRemembered(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transactions.json")
	firstStore := config.Load(path)
	first := NewWithConfig(firstStore.Config(), firstStore)
	fixture := storetest.Open(t)
	if err := first.adoptWorkspace(fixture.Workspace); err != nil {
		t.Fatal(err)
	}
	driver, _ := openModel(t, first)
	collapseSidebar(t, driver)
	reloaded := config.Load(path).Config()
	if !reloaded.SidebarCollapsed {
		t.Fatal("the collapsed preference was not written to the configuration file")
	}

	secondFixture := storetest.Open(t)
	second := NewWithConfig(reloaded, config.Load(path))
	if err := second.adoptWorkspace(secondFixture.Workspace); err != nil {
		t.Fatal(err)
	}
	secondDriver, _ := openModel(t, second)
	hit := sidebarHit(t, secondDriver, "记账", second.theme.Metrics.GapItem)
	if hit.Bounds.Width != second.theme.Metrics.ControlHeight {
		t.Fatal("a new model did not start with the compact rail remembered")
	}
	if !second.config.SidebarCollapsed {
		t.Fatal("the reloaded model lost its collapsed preference")
	}
}
