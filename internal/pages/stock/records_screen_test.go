package stock

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/domain"
)

// TestRecordsScreenSwitchesThreePanes pins the merged 记录 sub-function: one
// 记录 / 统计 / 明细 switch swaps the pane and the account picker stays above
// it, and the statistics filters follow the two statistics panes.
func TestRecordsScreenSwitchesThreePanes(t *testing.T) {
	repo, accounts := recordLayoutFixture()
	store := newAccountStore()
	store.reset(accounts)
	history := newRecordsPanel(store, newQuoteFeed(nil))
	history.setRepository(repo)
	history.openRound = func(string, string) {}

	stats := newStatisticsPanel(store)
	stats.setRepository(&statisticsTestRepo{
		tags: []string{"分析"},
		stats: domain.StockStatistics{
			Principal: 1000000, RoundCount: 20, Points: statisticsTestPoints(20),
		},
	})
	screen := newRecordsScreen(history, stats)
	stats.onOpenRound = func(string, string) { screen.showHistory() }
	driver := recordsScreenTestDriver(t, screen)

	// 记录 is the pane the screen opens on; the account picker stays above it.
	for _, want := range []string{"已清仓", "浦发银行", "默认股票账户", "明细"} {
		if !positionsTestShows(driver, want) {
			t.Fatalf("%q did not paint on the 记录 pane", want)
		}
	}
	if positionsTestShows(driver, "结算统计") {
		t.Fatal("the 记录 pane shows the statistics summary")
	}

	// 统计 is the summary.
	positionsTestClick(t, driver, "统计")
	for _, want := range []string{"结算统计", "统计曲线", "默认股票账户", "逐笔累计"} {
		if !positionsTestShows(driver, want) {
			t.Fatalf("%q did not paint on the 统计 pane", want)
		}
	}
	if positionsTestShows(driver, "已清仓") {
		t.Fatal("the 统计 pane still shows the records rail")
	}

	// 明细 is the per-settlement table, a pane of its own.
	positionsTestClick(t, driver, "明细")
	if positionsTestShows(driver, "统计曲线") {
		t.Fatal("明细 still shows the summary curve")
	}
	if !positionsTestShows(driver, "共 20 条") {
		t.Fatal("明细 did not paint the settlement table")
	}

	// The table's stock target opens its round on the 记录 pane, in the frame
	// the click already caused.
	positionsTestClick(t, driver, "查看这一轮交易")
	if !positionsTestShows(driver, "已清仓") {
		t.Fatal("the statistics jump did not return to the 记录 pane")
	}

	// 统计 comes back as the summary: the switch is the only choice, so 明细 no
	// longer lingers behind 统计.
	positionsTestClick(t, driver, "统计")
	if !positionsTestShows(driver, "统计曲线") || positionsTestShows(driver, "共 20 条") {
		t.Fatal("统计 did not show the summary again")
	}

	// And 记录 is still its own content.
	positionsTestClick(t, driver, "记录")
	if !positionsTestShows(driver, "已清仓") {
		t.Fatal("switching back lost the 记录 pane")
	}
	if positionsTestShows(driver, "共 20 条") {
		t.Fatal("the 记录 pane still shows the statistics table")
	}
}

// TestOpenRoundShowsTheRecordsPane: the 统计 table's jump opens the round on the
// 记录 pane instead of leaving the statistics in front of it.
func TestOpenRoundShowsTheRecordsPane(t *testing.T) {
	m := New(nil)
	m.tab = tabLessons
	m.recordsScreen.view = recordsDetail
	m.openRound("600000", "r1")
	if m.tab != tabRecords {
		t.Fatalf("jump left the section on tab %v", m.tab)
	}
	if m.recordsScreen.view != recordsHistory {
		t.Fatalf("jump left the merged screen on pane %v", m.recordsScreen.view)
	}
}

func recordsScreenTestDriver(t *testing.T, screen *recordsScreen) *app.Driver {
	t.Helper()
	page := ui.NewPage(ui.PageConfig{View: screen.View})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1200, Height: 800}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	return driver
}
