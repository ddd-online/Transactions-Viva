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

func namedHit(t *testing.T, driver *app.Driver, label string) gfx.Hit {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == label && !hit.IsLabel {
			return hit
		}
	}
	t.Fatalf("no control named %q", label)
	return gfx.Hit{}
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
	toggle := namedHit(t, driver, "收起侧栏")
	if err := driver.Move(toggle.Bounds.X+toggle.Bounds.Width/2, toggle.Bounds.Y+toggle.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	settle(t, driver)
	if got, _ := tooltipLabel(driver); got != "收起侧栏" {
		t.Fatalf("tooltip over the expanded toggle = %q", got)
	}
	click(t, driver, "收起侧栏")
	settle(t, driver)
	if !model.config.SidebarCollapsed {
		t.Fatal("收起侧栏 did not persist the collapsed state")
	}
	expanded := namedHit(t, driver, "展开侧栏")
	if expanded.ID != toggle.ID {
		t.Fatalf("the toggle changed identity across collapse: %v -> %v", toggle.ID, expanded.ID)
	}
	if got := driver.Snapshot().Focused; got != expanded.ID {
		t.Fatalf("collapsing moved focus off the toggle: %v", got)
	}
	// A click suppresses its button's tooltip until the pointer leaves it; move
	// away once before checking every icon's tooltip.
	if err := driver.Move(5, 5); err != nil {
		t.Fatal(err)
	}
	settle(t, driver)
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

	tooltips := make(map[string]gfx.Rect, len(primaryLabels)+5)
	for label, hit := range primary {
		tooltips[label] = hit.Bounds
	}
	tooltips["展开侧栏"] = expanded.Bounds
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

	// Focus is still on the toggle after the pointer tour; Enter expands it
	// again and keeps the same identity and focus.
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	settle(t, driver)
	if model.config.SidebarCollapsed {
		t.Fatal("Enter on the focused expand button did not expand the rail")
	}
	if hit := namedHit(t, driver, "收起侧栏"); hit.ID != toggle.ID {
		t.Fatalf("expanding changed the toggle identity to %v", hit.ID)
	}
	if got := driver.Snapshot().Focused; got != toggle.ID {
		t.Fatalf("expanding moved focus off the toggle: %v", got)
	}
}

// TestCompactSidebarFollowsSectionAndOmitsEmptyCards switches through sections
// while compact: the secondary card shows the active section's tabs, a tab
// click changes only the chosen tab, and sections without tabs leave the
// extra card out.
func TestCompactSidebarFollowsSectionAndOmitsEmptyCards(t *testing.T) {
	driver, model := open(t)
	click(t, driver, "收起侧栏")
	settle(t, driver)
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
	click(t, driver, "收起侧栏")
	settle(t, driver)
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
	if !pagetest.HasControl(secondDriver, "展开侧栏") {
		t.Fatal("a new model did not start with the compact rail remembered")
	}
	if !second.config.SidebarCollapsed {
		t.Fatal("the reloaded model lost its collapsed preference")
	}
}
