package desktop

import (
	"context"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"transactions/internal/domain"
	"transactions/internal/repository"
)

// rightClickControl presses the secondary button in the middle of the control
// with this name, which opens its context menu. A card's accessible name is not
// the text painted inside it, so the menu target is found by control, not text.
func rightClickControl(t *testing.T, driver *app.Driver, name string) {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label != name || hit.IsLabel {
			continue
		}
		bounds := hit.Bounds
		if err := driver.ClickButton(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2,
			gfx.PointerButtonSecondary); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("no control named %q on screen", name)
}

// seedStockRound opens and closes one round of a stock, so the account has both
// a position and a closed record to right-click.
func seedStockRound(t *testing.T, model *Model, code, name string) {
	t.Helper()
	ctx := context.Background()
	account := model.stock.ActiveAccount()
	if account == "" {
		t.Fatal("no active stock account")
	}
	if err := model.workspace.AddStockPrincipal(ctx, account, 100_000, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := model.workspace.CreateStockOrder(ctx, repository.StockOrderRequest{
		AccountID: account, StockCode: code, StockName: name, TradeType: domain.TradeOpen,
		Fills: []repository.StockFill{{PriceMilli: 5_000, Lots: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	model.stock.Reload()
}

// TestStockCardAddsToWatch: the 持仓 card's context menu puts the stock on the
// 观察 list.
func TestStockCardAddsToWatch(t *testing.T) {
	driver, model := open(t)
	seedStockRound(t, model, "600000", "浦发银行")
	click(t, driver, "股票")
	click(t, driver, "持仓")
	if !shows(driver, "浦发银行") {
		t.Fatal("the position card did not paint")
	}
	rightClickControl(t, driver, "浦发银行 600000")
	if !hasControl(driver, "加入观察") {
		t.Fatal("the card menu has no 加入观察")
	}
	clickLast(t, driver, "加入观察")
	if !shows(driver, "已加入观察 浦发银行 600000") {
		t.Fatal("adding from the card said nothing")
	}
	click(t, driver, "观察")
	if !shows(driver, "观察中") || !shows(driver, "浦发银行") {
		t.Fatal("the watch page does not list the stock added from 持仓")
	}
	// The stock it came from is still a position, so the card says so.
	if !shows(driver, "持仓中") {
		t.Fatal("the held stock is not marked 持仓中 on its watch card")
	}
	// Its red name is the way back to the stock's 持仓 detail.
	if !hasControl(driver, "查看持仓 浦发银行") {
		t.Fatal("the held name has no 查看持仓 control")
	}
	clickLast(t, driver, "查看持仓 浦发银行")
	if !hasControl(driver, "建仓") || !shows(driver, "成交记录") {
		t.Fatal("the name did not land on the stock's 持仓 detail")
	}
}

// TestWatchPageAddsNotesAndRemoves: the screen's own add dialog, its note dialog
// and the removing modal, end to end through the shell.
func TestWatchPageAddsNotesAndRemoves(t *testing.T) {
	driver, _ := open(t)
	click(t, driver, "股票")
	click(t, driver, "观察")
	if !shows(driver, "还没有观察的股票") {
		t.Fatal("the empty watch page did not paint")
	}
	click(t, driver, "添加观察")
	clickLast(t, driver, "股票代码")
	driver.Type("600519")
	clickLast(t, driver, "股票名称")
	driver.Type("贵州茅台")
	clickLast(t, driver, "添加")
	// Adding selects the stock and leaves the screen on it, but does not push
	// today's note over it: the dialog opens when 写今日 asks for it.
	if shows(driver, "观察笔记 · 贵州茅台") {
		t.Fatal("adding a stock opened today's note")
	}
	if !hasControl(driver, "贵州茅台 600519") {
		t.Fatal("the stock just added is not in the rail")
	}
	clickLast(t, driver, "写今日")
	if !shows(driver, "观察笔记 · 贵州茅台") {
		t.Fatal("写今日 did not open today's note")
	}
	clickLast(t, driver, "观察笔记")
	driver.Type("缩量回踩，等站回十日线")
	clickLast(t, driver, "保存")
	if !shows(driver, "缩量回踩，等站回十日线") {
		t.Fatal("the note did not reach the list")
	}
	rightClickControl(t, driver, "贵州茅台 600519")
	if !hasControl(driver, "移除观察") {
		t.Fatal("the card menu has no 移除观察")
	}
	clickLast(t, driver, "移除观察")
	clickLast(t, driver, "移除")
	if !shows(driver, "还没有观察的股票") {
		t.Fatal("removing the last watched stock did not empty the screen")
	}
}

// TestWatchTagsAreTypedInTheDetail: a watch tag is typed in the detail, the card
// paints it, and no settings page has a tag list to maintain.
func TestWatchTagsAreTypedInTheDetail(t *testing.T) {
	driver, model := open(t)
	ctx := context.Background()

	click(t, driver, "股票")
	click(t, driver, "观察")
	click(t, driver, "添加观察")
	clickLast(t, driver, "股票代码")
	driver.Type("600519")
	clickLast(t, driver, "股票名称")
	driver.Type("贵州茅台")
	clickLast(t, driver, "添加")
	if !hasControl(driver, "贵州茅台 600519") {
		t.Fatal("the stock was not added")
	}

	clickLast(t, driver, "观察标签")
	driver.Type("高标")
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	watches, err := model.workspace.StockWatches(ctx, model.stock.ActiveAccount())
	if err != nil || len(watches) != 1 {
		t.Fatalf("watches = %+v, err=%v", watches, err)
	}
	if tags := watches[0].Tags; len(tags) != 1 || tags[0] != "高标" {
		t.Fatalf("stored tags = %v", tags)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !shows(driver, "高标") {
		t.Fatal("the card does not paint the typed tag")
	}

	clickLast(t, driver, "删除标签 高标")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if watches, _ := model.workspace.StockWatches(ctx, model.stock.ActiveAccount()); len(watches) == 1 && len(watches[0].Tags) != 0 {
		t.Fatalf("tags after removing it = %v", watches[0].Tags)
	}
}

// controlDisabled reports whether the named control paints as disabled, which
// is how the 已在观察 item answers instead of failing on the press.
func controlDisabled(driver *app.Driver, name string) (found, disabled bool) {
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == name && !hit.IsLabel {
			return true, hit.Disabled
		}
	}
	return false, false
}

// TestClosedStockCardAddsToWatch: the 已清仓 cards carry the same command, and
// once the stock is watched the item says so and is disabled.
func TestClosedStockCardAddsToWatch(t *testing.T) {
	driver, model := open(t)
	ctx := context.Background()
	account := model.stock.ActiveAccount()
	if err := model.workspace.AddStockPrincipal(ctx, account, 100_000, ""); err != nil {
		t.Fatal(err)
	}
	for _, trade := range []struct {
		kind  string
		price int64
		at    int64
	}{
		{domain.TradeOpen, 5_000, 1_000_000},
		{domain.TradeClose, 6_000, 1_000_001},
	} {
		if _, err := model.workspace.CreateStockOrder(ctx, repository.StockOrderRequest{
			AccountID: account, StockCode: "600519", StockName: "贵州茅台", TradeType: trade.kind,
			TradeTime: trade.at, Fills: []repository.StockFill{{PriceMilli: trade.price, Lots: 1}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	model.stock.Reload()
	click(t, driver, "股票")
	click(t, driver, "记录")
	if !shows(driver, "贵州茅台") {
		t.Fatal("the closed-stock card did not paint")
	}

	rightClickControl(t, driver, "贵州茅台 600519")
	if !hasControl(driver, "加入观察") {
		t.Fatal("the closed card's menu has no 加入观察")
	}
	clickLast(t, driver, "加入观察")
	if !shows(driver, "已加入观察 贵州茅台 600519") {
		t.Fatal("adding from 已清仓 said nothing")
	}

	rightClickControl(t, driver, "贵州茅台 600519")
	found, disabled := controlDisabled(driver, "已在观察")
	if !found || !disabled {
		t.Fatalf("the watched item = found %v, disabled %v; want both", found, disabled)
	}
	if hasControl(driver, "加入观察") {
		t.Fatal("the menu still offers 加入观察 for a watched stock")
	}
}

// TestDetailRowAddsToWatch: the 明细 table's rows carry the command too, so a
// stock can be watched from the numbers that made it interesting.
func TestDetailRowAddsToWatch(t *testing.T) {
	driver, model := open(t)
	ctx := context.Background()
	account := model.stock.ActiveAccount()
	if err := model.workspace.AddStockPrincipal(ctx, account, 100_000, ""); err != nil {
		t.Fatal(err)
	}
	for _, trade := range []struct {
		kind  string
		price int64
		at    int64
	}{
		{domain.TradeOpen, 5_000, 1_000_000},
		{domain.TradeClose, 6_000, 1_000_001},
	} {
		if _, err := model.workspace.CreateStockOrder(ctx, repository.StockOrderRequest{
			AccountID: account, StockCode: "600519", StockName: "贵州茅台", TradeType: trade.kind,
			TradeTime: trade.at, Fills: []repository.StockFill{{PriceMilli: trade.price, Lots: 1}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	model.stock.Reload()
	click(t, driver, "股票")
	click(t, driver, "记录")
	click(t, driver, "统计")
	click(t, driver, "明细")
	if !shows(driver, "贵州茅台 600519") {
		t.Fatal("the 明细 row did not paint the stock")
	}
	rightClickControl(t, driver, "第 1 笔 · 贵州茅台 600519")
	if !hasControl(driver, "加入观察") {
		t.Fatal("the 明细 row's menu has no 加入观察")
	}
	clickLast(t, driver, "加入观察")
	if !shows(driver, "已加入观察 贵州茅台 600519") {
		t.Fatal("adding from 明细 said nothing")
	}
}
