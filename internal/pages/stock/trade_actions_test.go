package stock

import (
	"context"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/domain"
	"transactions/internal/pages/pagetest"
	"transactions/internal/repository"
	"transactions/internal/store/storetest"
)

// TestPositionTradeActionsUseDangerAndPrimary pins the hierarchy of the three
// trade actions: clearing a position is destructive, adding to it is the
// emphasized action, and reducing it stays outlined. The close dialog's submit
// belongs to the same action, so it is a danger button too.
func TestPositionTradeActionsUseDangerAndPrimary(t *testing.T) {
	fixture := storetest.Open(t)
	ctx := context.Background()
	account, err := fixture.Workspace.CreateStockAccount(ctx, "主账户", "")
	if err != nil {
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

	primary := tradeButtonFill(t, driver, "建仓", false)
	if got := tradeButtonFill(t, driver, "加仓", false); got != primary {
		t.Fatalf("加仓 fill = %v, want the primary fill %v", got, primary)
	}
	danger := tradeButtonFill(t, driver, "清仓", false)
	if danger == primary || danger.Red <= danger.Blue {
		t.Fatalf("清仓 fill = %v, want the red danger fill, not the primary fill %v", danger, primary)
	}

	positionsTestClick(t, driver, "清仓")
	if !positionsTestShows(driver, "委托清仓") {
		t.Fatal("the close-position dialog did not open")
	}
	pagetest.Settle(t, driver)
	if got := tradeButtonFill(t, driver, "清仓", true); got != danger {
		t.Fatalf("the 清仓 dialog confirm fill = %v, want the danger fill %v", got, danger)
	}
	positionsTestClick(t, driver, "取消")

	positionsTestClick(t, driver, "加仓")
	if !positionsTestShows(driver, "委托加仓") {
		t.Fatal("the add-position dialog did not open")
	}
	pagetest.Settle(t, driver)
	if got := tradeButtonFill(t, driver, "加仓", true); got != primary {
		t.Fatalf("the 加仓 dialog confirm fill = %v, want the primary fill %v", got, primary)
	}
}

// tradeButtonFill returns the fill Viva painted behind a button. last picks the
// dialog's button when its label also appears in the detail header underneath.
func tradeButtonFill(t *testing.T, driver *app.Driver, label string, last bool) gfx.Color {
	t.Helper()
	snapshot := driver.Snapshot()
	var bounds gfx.Rect
	found := false
	for _, hit := range snapshot.Hits {
		if hit.Label != label || hit.IsLabel {
			continue
		}
		bounds, found = hit.Bounds, true
		if !last {
			break
		}
	}
	if !found {
		t.Fatalf("no button named %q", label)
	}
	for _, primitive := range snapshot.Primitives {
		if primitive.Kind == app.RectanglePrimitive && primitive.Bounds == bounds {
			return primitive.Color
		}
	}
	t.Fatalf("button %q at %v has no painted fill", label, bounds)
	return gfx.Color{}
}
