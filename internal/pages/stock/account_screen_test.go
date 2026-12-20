package stock

import (
	"context"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/domain"
	"transactions/internal/repository"
	"transactions/internal/store/storetest"
)

// TestAccountScreenSwitchesAssetsAndPositions pins the merged 账户 sub-function:
// the account picker stays on both panes, the 资产 / 持仓 switch swaps the body
// and the trailing action, and each pane keeps its own content.
func TestAccountScreenSwitchesAssetsAndPositions(t *testing.T) {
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
		Fills:     []repository.StockFill{{PriceMilli: 10000, Lots: 2}},
	}); err != nil {
		t.Fatal(err)
	}

	accounts := newAccountStore()
	accounts.reset([]domain.StockAccount{account})
	feed := newQuoteFeed(nil)
	overview := newAccountPanel(accounts, feed)
	positions := newPositionsPanel(accounts, feed)
	overview.toaster = &ui.Toaster{}
	positions.toaster = &ui.Toaster{}
	overview.setRepository(fixture.Workspace)
	positions.setRepository(fixture.Workspace)
	screen := newAccountScreen(overview, positions)
	driver := accountScreenTestDriver(t, screen)

	// 资产 is the pane the screen opens on: the summary and its three principal
	// actions, with no positions rail.
	for _, want := range []string{"总资产", "资金变化记录", "追加本金", "主账户"} {
		if !positionsTestShows(driver, want) {
			t.Fatalf("%q did not paint on the 资产 pane", want)
		}
	}
	if positionsTestShows(driver, "建仓") {
		t.Fatal("the 资产 pane shows the positions action")
	}

	// 持仓 swaps the body and the trailing action; the account picker stays.
	positionsTestClick(t, driver, "持仓")
	for _, want := range []string{"浦发银行", "建仓", "主账户"} {
		if !positionsTestShows(driver, want) {
			t.Fatalf("%q did not paint on the 持仓 pane", want)
		}
	}
	if positionsTestShows(driver, "资金变化记录") {
		t.Fatal("the 持仓 pane still shows the asset summary")
	}

	// 资产 comes back with its own content intact.
	positionsTestClick(t, driver, "资产")
	if !positionsTestShows(driver, "资金变化记录") {
		t.Fatal("switching back lost the 资产 pane")
	}
	if positionsTestShows(driver, "建仓") {
		t.Fatal("switching back left the positions action on screen")
	}
}

// TestAccountScreenWrapsALongAccountName: the account picker takes the width
// its name needs, so the pane's actions move to a second line instead of being
// pushed off the band.
func TestAccountScreenWrapsALongAccountName(t *testing.T) {
	fixture := storetest.Open(t)
	account, err := fixture.Workspace.CreateStockAccount(context.Background(),
		strings.Repeat("长期价值投资账户", 8), "")
	if err != nil {
		t.Fatal(err)
	}
	accounts := newAccountStore()
	accounts.reset([]domain.StockAccount{account})
	feed := newQuoteFeed(nil)
	overview := newAccountPanel(accounts, feed)
	positions := newPositionsPanel(accounts, feed)
	overview.setRepository(fixture.Workspace)
	positions.setRepository(fixture.Workspace)
	screen := newAccountScreen(overview, positions)
	driver := accountScreenTestDriver(t, screen)

	hits := positionsTestHitNames(driver)
	for _, want := range []string{"资产", "持仓", "支取", "利息归本", "追加本金"} {
		found := false
		for _, name := range hits {
			if name == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("the toolbar of a long-named account lost %q; hits=%v", want, hits)
		}
	}
}

func accountScreenTestDriver(t *testing.T, screen *accountScreen) *app.Driver {
	t.Helper()
	page := ui.NewPage(ui.PageConfig{View: func() {
		screen.View()
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 960, Height: 620}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { driver.Close() })
	return driver
}
