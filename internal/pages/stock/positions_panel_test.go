package stock

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/components/layout"
	"transactions/internal/domain"
	"transactions/internal/pages/pagetest"
	"transactions/internal/repository"
	"transactions/internal/stockquote"
	"transactions/internal/store/storetest"
)

// TestPositionsPanelRendersAndSaves drives the 持仓 screen against a real
// workspace: the rail, the detail metrics and the two write dialogs that do not
// need a live quote source.
func TestPositionsPanelRendersAndSaves(t *testing.T) {
	fixture := storetest.Open(t)
	ctx := context.Background()
	account, err := fixture.Workspace.CreateStockAccount(ctx, "主账户", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.Workspace.AddStockPrincipal(ctx, account.ID, 100000, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.Workspace.CreateStockOrder(ctx, repository.StockOrderRequest{
		AccountID: account.ID, StockCode: "600000", StockName: "浦发银行",
		TradeType: domain.TradeOpen,
		TradeTime: seedTradeTime(),
		Fills:     []repository.StockFill{{PriceMilli: 10000, Lots: 2}},
	}); err != nil {
		t.Fatal(err)
	}

	accounts := newAccountStore()
	accounts.reset([]domain.StockAccount{account})
	panel := newPositionsPanel(accounts, newQuoteFeed(nil))
	panel.toaster = &ui.Toaster{}
	panel.setRepository(fixture.Workspace)

	driver := positionsTestDriver(t, panel)
	frame := driver.Frame()
	if frame.Width != 960 || frame.Height != 620 {
		t.Fatalf("frame = %v", frame)
	}
	for _, want := range []string{
		"浦发银行", "600000", "2 手", "现价", "浮动盈亏", "本轮费率",
		"交易台账", "每日复盘", "本轮复盘", "成交记录",
	} {
		if !positionsTestShows(driver, want) {
			t.Fatalf("%q did not paint", want)
		}
	}

	// The order dialog opens from 建仓 and closes with 取消.
	positionsTestClick(t, driver, "建仓")
	if !positionsTestShows(driver, "委托建仓") {
		t.Fatal("the order dialog did not open")
	}
	positionsTestClick(t, driver, "取消")
	if positionsTestShows(driver, "委托建仓") {
		t.Fatal("the order dialog did not close")
	}

	// 填写台账 writes the five text fields and rereads the page.
	positionsTestClick(t, driver, "填写台账")
	if !panel.ledgerEdit.state.open {
		t.Fatalf("the ledger dialog state did not open; hits=%v", positionsTestHitNames(driver))
	}
	if !positionsTestShows(driver, "当时为什么决定买这一轮") {
		t.Fatal("the ledger dialog did not open")
	}
	positionsTestType(t, driver, "为什么买", "首板放量")
	positionsTestType(t, driver, "止损", "9.00")
	positionsTestType(t, driver, "止盈", "12.00")
	if panel.ledgerEdit.draft.stopLoss != "9.00" || panel.ledgerEdit.draft.takeProfit != "12.00" {
		t.Fatalf("ledger draft levels = %+v", panel.ledgerEdit.draft)
	}
	positionsTestClick(t, driver, "保存")
	if !positionsTestShows(driver, "台账已保存") {
		t.Fatal("the ledger save toast is missing")
	}
	if !positionsTestShows(driver, "首板放量") || !positionsTestShows(driver, "盈亏比") {
		t.Fatal("the saved ledger did not paint as a sheet")
	}

	// 写今日 creates the current round's day review. The ledger sheet is
	// taller than the 620 px viewport, so bring 每日复盘 into view first.
	if err := driver.Scroll(gfx.ScrollEvent{X: 700, Y: 400, DeltaY: 600}); err != nil {
		t.Fatal(err)
	}
	positionsTestClick(t, driver, "写今日")
	positionsTestType(t, driver, "复盘", "今天放量")
	positionsTestClick(t, driver, "保存")
	if !positionsTestShows(driver, "复盘已保存") {
		t.Fatal("the daily review toast is missing")
	}
	reviews, err := fixture.Workspace.StockDayReviews(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(reviews) != 1 || reviews[0].RoundID != "" || !strings.Contains(reviews[0].Review, "今天放量") {
		t.Fatalf("day reviews = %+v", reviews)
	}

	// Back to the top for the header's 加仓 action.
	if err := driver.Scroll(gfx.ScrollEvent{X: 700, Y: 400, DeltaY: -600}); err != nil {
		t.Fatal(err)
	}
	// 加仓 records a second order through the dialog; its submit button is the
	// last control named 加仓 (the header has one too).
	positionsTestClick(t, driver, "加仓")
	if !positionsTestShows(driver, "委托加仓") {
		t.Fatal("the add-position dialog did not open")
	}
	positionsTestType(t, driver, "成交价（元）", "10.5")
	positionsTestType(t, driver, "手数", "1")
	positionsTestClickLast(t, driver, "加仓")
	if !positionsTestShows(driver, "成交已记录") {
		t.Fatal("the order toast is missing")
	}
	positions, err := fixture.Workspace.StockPositions(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(positions) != 1 || positions[0].Quantity != 300 {
		t.Fatalf("positions after 加仓 = %+v", positions)
	}
}

// TestTradeDialogGrowsWithItsForm measures the 委托 form: the dialog is as tall
// as the form it holds, so the form never scrolls. The two name fields span the
// dialog's body exactly, and a fill row the user adds moves the footer down by
// that row instead of scrolling the form inside a fixed body.
func TestTradeDialogGrowsWithItsForm(t *testing.T) {
	fixture := storetest.Open(t)
	account, err := fixture.Workspace.CreateStockAccount(context.Background(), "主账户", "")
	if err != nil {
		t.Fatal(err)
	}
	accounts := newAccountStore()
	accounts.reset([]domain.StockAccount{account})
	panel := newPositionsPanel(accounts, newQuoteFeed(nil))
	panel.toaster = &ui.Toaster{}
	panel.setRepository(fixture.Workspace)
	driver := positionsTestDriverSize(t, panel, 1413, 969)

	positionsTestClick(t, driver, "建仓")
	if !positionsTestShows(driver, "成交明细") {
		t.Fatal("the order dialog did not open")
	}
	name := positionsTestBounds(t, driver, "股票名称")
	code := positionsTestBounds(t, driver, "股票代码")
	metrics := gfx.DefaultMetrics()
	body := float32(640) - 2*(metrics.PadSurface+metrics.GapItem)
	if got := code.X + code.Width - name.X; got != body {
		t.Fatalf("the form spans %v of the %v body; want the full body", got, body)
	}

	fee := positionsTestBounds(t, driver, "过户费（%）")
	footer := positionsTestBounds(t, driver, "取消")
	if fee.Y+fee.Height > footer.Y {
		t.Fatalf("the last fee field ends at %v over the footer at %v: the dialog clips its form", fee.Y+fee.Height, footer.Y)
	}

	// The dialog is centered, so it grows by both halves: the form runs one fill
	// row and its gap taller between the name field and the footer.
	span := footer.Y - name.Y
	positionsTestClick(t, driver, "添加一笔成交")
	grownName := positionsTestBounds(t, driver, "股票名称")
	grown := positionsTestBounds(t, driver, "取消")
	if want := span + metrics.ControlHeight + layout.Gap; grown.Y-grownName.Y != want {
		t.Fatalf("the form is %v tall after a fill row; want %v, one row and its gap taller", grown.Y-grownName.Y, want)
	}
	if b := positionsTestBounds(t, driver, "过户费（%）"); b.Y+b.Height > grown.Y {
		t.Fatalf("the last fee field ends at %v over the grown footer at %v", b.Y+b.Height, grown.Y)
	}
}

func positionsTestClickLast(t *testing.T, driver *app.Driver, name string) {
	t.Helper()
	var last *gfx.Hit
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label != name || hit.IsLabel {
			continue
		}
		hit := hit
		last = &hit
	}
	if last == nil {
		t.Fatalf("no control named %q", name)
	}
	b := last.Bounds
	if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
		t.Fatal(err)
	}
}

func positionsTestDriver(t *testing.T, panel *positionsPanel) *app.Driver {
	t.Helper()
	return positionsTestDriverSize(t, panel, 960, 620)
}

func positionsTestDriverSize(t *testing.T, panel *positionsPanel, width, height int) *app.Driver {
	t.Helper()
	// The 持仓 pane sits in the merged 账户 screen now, so the driver paints the
	// screen's toolbar (账户 / 资产 / 持仓 / 建仓) with the positions body.
	screen := newAccountScreen(newAccountPanel(panel.accounts, panel.feed), panel)
	screen.view = accountPositions
	page := ui.NewPage(ui.PageConfig{View: func() {
		screen.View()
		ui.Toasts(panel.toaster)
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: width, Height: height}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { driver.Close() })
	return driver
}

func positionsTestShows(driver *app.Driver, want string) bool {
	snapshot := driver.Snapshot()
	for _, label := range snapshot.Labels {
		if strings.Contains(label.Value, want) {
			return true
		}
	}
	for _, text := range snapshot.Texts {
		if strings.Contains(text.Value, want) {
			return true
		}
	}
	return false
}

func positionsTestClick(t *testing.T, driver *app.Driver, name string) {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label != name || hit.IsLabel {
			continue
		}
		b := hit.Bounds
		if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("no control named %q", name)
}

func positionsTestType(t *testing.T, driver *app.Driver, name, value string) {
	t.Helper()
	positionsTestClick(t, driver, name)
	if err := driver.Type(value); err != nil {
		t.Fatal(err)
	}
}

func positionsTestBounds(t *testing.T, driver *app.Driver, name string) gfx.Rect {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == name && !hit.IsLabel {
			return hit.Bounds
		}
	}
	t.Fatalf("no control named %q", name)
	return gfx.Rect{}
}

func positionsTestHitNames(driver *app.Driver) []string {
	names := make([]string, 0, 16)
	for _, hit := range driver.Snapshot().Hits {
		if !hit.IsLabel {
			names = append(names, hit.Label)
		}
	}
	return names
}

// TestPositionsRefreshRefetchesTheDay: the header's refresh is one icon that
// does both jobs — it asks the source for the name again and drops the cached
// quote, so the header's price is the day's price rather than the last basket's.
func TestPositionsRefreshRefetchesTheDay(t *testing.T) {
	fixture := storetest.Open(t)
	ctx := context.Background()
	account, err := fixture.Workspace.CreateStockAccount(ctx, "主账户", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.Workspace.AddStockPrincipal(ctx, account.ID, 100_000, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.Workspace.CreateStockOrder(ctx, repository.StockOrderRequest{
		AccountID: account.ID, StockCode: "600000", StockName: "浦发银行",
		TradeType: domain.TradeOpen,
		TradeTime: seedTradeTime(),
		Fills:     []repository.StockFill{{PriceMilli: 10_000, Lots: 2}},
	}); err != nil {
		t.Fatal(err)
	}
	accounts := newAccountStore()
	accounts.reset([]domain.StockAccount{account})
	// A source is wired because the refresh is only offered when one is; the
	// basket the section usually fills is seeded here, because what refresh does
	// to it is the point.
	feed := newQuoteFeed(watchTestQuotes{names: map[string]string{"600000": "浦发银行"}})
	feed.quotes = map[string]domain.StockQuote{
		"600000": {LatestPrice: 10_230, PrevClose: 10_100},
	}
	panel := newPositionsPanel(accounts, feed)
	panel.toaster = &ui.Toaster{}
	panel.setRepository(fixture.Workspace)
	driver := positionsTestDriver(t, panel)
	if !positionsTestShows(driver, "10.23") {
		t.Fatal("the header did not paint the cached quote")
	}

	revision := feed.revision
	positionsTestClick(t, driver, "刷新名称与行情")
	if feed.revision != revision+1 {
		t.Fatalf("feed revision = %d, want %d: the cached quote was kept", feed.revision, revision+1)
	}
	if panel.refreshKey == "" || panel.refreshDone == panel.refreshKey {
		t.Fatal("the refresh did not start the name lookup")
	}
	if positionsTestShows(driver, "正在刷新") {
		t.Fatal("starting the refresh spent a toast of its own")
	}
	// The lookup answers from the fake source on the next paints; the whole
	// action ends with one toast. Wait for the effect rather than a fixed slice
	// of virtual time, so scheduling the worker cannot decide the test.
	pagetest.Wait(t, driver, "the refresh to finish", func() bool {
		return panel.refreshDone == panel.refreshKey
	})
	if !positionsTestShows(driver, "已刷新") {
		t.Fatal("the finished refresh said nothing")
	}
	if positionsTestShows(driver, "名称未变") {
		t.Fatal("the refresh still reports a second, narrower outcome")
	}
}

// TestPositionsFillsTheCodeFromTheName: 建仓's two fields fill each other, so a
// round opens from whichever of the name and the code the person remembers, and
// a code typed by hand is never replaced.
func TestPositionsFillsTheCodeFromTheName(t *testing.T) {
	fixture := storetest.Open(t)
	ctx := context.Background()
	account, err := fixture.Workspace.CreateStockAccount(ctx, "主账户", "")
	if err != nil {
		t.Fatal(err)
	}
	accounts := newAccountStore()
	accounts.reset([]domain.StockAccount{account})
	feed := newQuoteFeed(watchTestQuotes{
		names:   map[string]string{"600519": "贵州茅台", "600000": "浦发银行"},
		matches: map[string][]stockquote.Match{"贵州茅台": {{Code: "600519", Name: "贵州茅台"}}},
	})
	panel := newPositionsPanel(accounts, feed)
	panel.toaster = &ui.Toaster{}
	panel.setRepository(fixture.Workspace)
	driver := positionsTestDriver(t, panel)

	positionsTestClick(t, driver, "建仓")
	positionsTestType(t, driver, "股票名称", "贵州茅台")
	pagetest.Wait(t, driver, "the name to resolve to its code", func() bool {
		return panel.tradePair.code == "600519"
	})
	if panel.tradePair.code != "600519" {
		t.Fatalf("code = %q, want the one the name resolved to", panel.tradePair.code)
	}
	if panel.tradePair.name != "贵州茅台" {
		t.Fatalf("name = %q, want it left alone", panel.tradePair.name)
	}

	// The 股票名称 field writes a code only while the field is empty or still
	// holds what a name found; a code typed into it stays.
	other := newPositionsPanel(accounts, feed)
	other.toaster = &ui.Toaster{}
	other.setRepository(fixture.Workspace)
	driver = positionsTestDriver(t, other)
	positionsTestClick(t, driver, "建仓")
	positionsTestType(t, driver, "股票代码", "600000")
	pagetest.Advance(t, driver, 50*time.Millisecond)
	positionsTestType(t, driver, "股票名称", "贵州茅台")
	pagetest.Advance(t, driver, 50*time.Millisecond)
	if other.tradePair.code != "600000" {
		t.Fatalf("code = %q, want the one typed by hand", other.tradePair.code)
	}
}

// TestPositionsReduceToZeroThenArchive: 减仓 may sell every share — the round
// stays open, the stock stays on the rail at 0 手 and a buy-back joins the same
// round, because 高抛低吸 sells and buys again within one round. Only 清仓
// zeroes and archives it.
// seedTradeTime is the 委托时间 the dialog writes for today: noon of the day,
// not the clock time. A seeded 建仓 has to sort before the fills the dialog
// records, and the dialog never writes the current time.
func seedTradeTime() int64 {
	day, ok := domain.ParseDiaryDate(domain.Today())
	if !ok {
		return time.Now().Unix()
	}
	return day.Add(12 * time.Hour).Unix()
}

func TestPositionsReduceToZeroThenArchive(t *testing.T) {
	fixture := storetest.Open(t)
	ctx := context.Background()
	account, err := fixture.Workspace.CreateStockAccount(ctx, "主账户", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.Workspace.AddStockPrincipal(ctx, account.ID, 100_000, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.Workspace.CreateStockOrder(ctx, repository.StockOrderRequest{
		AccountID: account.ID, StockCode: "600000", StockName: "浦发银行",
		TradeType: domain.TradeOpen,
		TradeTime: seedTradeTime(),
		Fills:     []repository.StockFill{{PriceMilli: 10_000, Lots: 2}},
	}); err != nil {
		t.Fatal(err)
	}
	accounts := newAccountStore()
	accounts.reset([]domain.StockAccount{account})
	panel := newPositionsPanel(accounts, newQuoteFeed(nil))
	panel.toaster = &ui.Toaster{}
	panel.setRepository(fixture.Workspace)
	driver := positionsTestDriver(t, panel)

	// 减仓 sells both lots. Nothing is archived and the stock keeps its place.
	positionsTestClick(t, driver, "减仓")
	positionsTestType(t, driver, "成交价（元）", "10.50")
	positionsTestType(t, driver, "手数", "2")
	positionsTestClickLast(t, driver, "减仓")
	pagetest.Advance(t, driver, 20*time.Millisecond)
	if len(panel.positions) != 1 || panel.positions[0].Quantity != 0 {
		t.Fatalf("positions after 减仓 to 0 = %+v", panel.positions)
	}
	histories, err := fixture.Workspace.StockHistories(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(histories) != 0 {
		t.Fatalf("减仓 to 0 archived the round: %+v", histories)
	}
	if !positionsTestShows(driver, "0 手") || !positionsTestShows(driver, "浦发银行") {
		t.Fatalf("the rail dropped the 0 手 position; hits=%v", positionsTestHitNames(driver))
	}

	// 加仓 buys back into the same round: no second round, nothing archived.
	positionsTestClick(t, driver, "加仓")
	positionsTestType(t, driver, "成交价（元）", "9.80")
	positionsTestType(t, driver, "手数", "1")
	positionsTestClickLast(t, driver, "加仓")
	pagetest.Advance(t, driver, 20*time.Millisecond)
	trades, err := fixture.Workspace.StockTrades(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current := domain.CurrentRoundTrades(trades); len(current) != 3 {
		t.Fatalf("the buy-back did not join the open round: %+v", current)
	}
	histories, err = fixture.Workspace.StockHistories(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(histories) != 0 {
		t.Fatalf("the buy-back started a new round: %+v", histories)
	}
	positions, err := fixture.Workspace.StockPositions(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(positions) != 1 || positions[0].Quantity != 100 {
		t.Fatalf("positions after 加仓 = %+v", positions)
	}

	// 清仓 sells what is left, zeroes the position and archives the round.
	positionsTestClick(t, driver, "清仓")
	positionsTestType(t, driver, "成交价（元）", "10.80")
	positionsTestClickLast(t, driver, "清仓")
	pagetest.Advance(t, driver, 20*time.Millisecond)
	if len(panel.positions) != 0 {
		t.Fatalf("清仓 left the position in 持仓: %+v", panel.positions)
	}
	histories, err = fixture.Workspace.StockHistories(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(histories) != 1 {
		t.Fatalf("清仓 archived %d rounds, want 1", len(histories))
	}
	rounds, err := fixture.Workspace.StockRounds(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rounds) != 1 {
		t.Fatalf("清仓 recorded %d rounds, want 1", len(rounds))
	}
	if positionsTestShows(driver, "浦发银行") {
		t.Fatalf("清仓 left the stock on the rail; hits=%v", positionsTestHitNames(driver))
	}
}
