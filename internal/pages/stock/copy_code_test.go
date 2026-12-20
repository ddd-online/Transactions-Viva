package stock

import (
	"context"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/domain"
	"transactions/internal/pages/pagetest"
	"transactions/internal/repository"
	"transactions/internal/store/storetest"
)

// codeTextColor is the colour the page painted the code in.
func codeTextColor(t *testing.T, driver *app.Driver, code string) gfx.Color {
	t.Helper()
	for _, text := range driver.Snapshot().Texts {
		if text.Value == code {
			return text.Style.Color
		}
	}
	t.Fatalf("the page painted no %q", code)
	return gfx.Color{}
}

func codeHitCenter(t *testing.T, driver *app.Driver, code string) (float32, float32) {
	t.Helper()
	hit, ok := snapshotHit(driver, "复制股票代码 "+code)
	if !ok {
		t.Fatalf("no copy target for %q", code)
	}
	return hit.Bounds.X + hit.Bounds.Width/2, hit.Bounds.Y + hit.Bounds.Height/2
}

// TestCopyableCodeTurnsAccentOnHoverAndCopiesOnClick: the code is the quiet
// caption it was until the pointer rests on it, then it takes the accent colour;
// a press puts it on the clipboard and announces it in the page's toasts.
func TestCopyableCodeTurnsAccentOnHoverAndCopiesOnClick(t *testing.T) {
	theme := ui.LightTheme()
	toaster := &ui.Toaster{}
	page := ui.NewPage(ui.PageConfig{Theme: &theme, View: func() {
		ui.Row().Pad(16).Children(func() { copyableCode("002815", toaster) })
		ui.Toasts(toaster)
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 320, Height: 120}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	if got := codeTextColor(t, driver, "002815"); got != theme.MutedForeground {
		t.Fatalf("at rest the code is %v, not the muted caption %v", got, theme.MutedForeground)
	}
	x, y := codeHitCenter(t, driver, "002815")
	if err := driver.Move(x, y); err != nil {
		t.Fatal(err)
	}
	if err := driver.Advance(400 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := codeTextColor(t, driver, "002815"); got != theme.Primary {
		t.Fatalf("under the pointer the code is %v, not the accent %v", got, theme.Primary)
	}

	x, y = codeHitCenter(t, driver, "002815")
	if err := driver.Click(x, y); err != nil {
		t.Fatal(err)
	}
	if got := driver.Clipboard(); got != "002815" {
		t.Fatalf("the clipboard holds %q, not the code", got)
	}
	if toaster.Len() != 1 {
		t.Fatalf("toasts = %d, want one for the copy", toaster.Len())
	}
	if !hasSnapshotText(driver, "已复制股票代码 002815") {
		t.Fatal("the copy was not announced")
	}
}

// TestPositionsDetailCopiesItsCode: the whole reason the code is a target is
// that it is what the user pastes elsewhere, so the 持仓 detail's code copies.
func TestPositionsDetailCopiesItsCode(t *testing.T) {
	fixture := storetest.Open(t)
	ctx := context.Background()
	account, err := fixture.Workspace.CreateStockAccount(ctx, "主账户", "")
	if err != nil {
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
	panel := newPositionsPanel(accounts, newQuoteFeed(nil))
	panel.toaster = &ui.Toaster{}
	panel.setRepository(fixture.Workspace)
	driver := positionsTestDriver(t, panel)

	x, y := codeHitCenter(t, driver, "600000")
	if err := driver.Click(x, y); err != nil {
		t.Fatal(err)
	}
	if got := driver.Clipboard(); got != "600000" {
		t.Fatalf("the clipboard holds %q, not the position's code", got)
	}
}

// TestRecordsDetailCopiesItsCode: the 记录 detail head's code is the same target.
func TestRecordsDetailCopiesItsCode(t *testing.T) {
	repo, accounts := recordLayoutFixture()
	store := newAccountStore()
	store.reset(accounts)
	panel := newRecordsPanel(store, newQuoteFeed(nil))
	panel.toaster = &ui.Toaster{}
	panel.setRepository(repo)
	panel.openRound = func(string, string) {}

	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: recordsTestView(panel), Theme: &theme})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1200, Height: 900}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	x, y := codeHitCenter(t, driver, "600000")
	if err := driver.Click(x, y); err != nil {
		t.Fatal(err)
	}
	if got := driver.Clipboard(); got != "600000" {
		t.Fatalf("the clipboard holds %q, not the history's code", got)
	}
}

// TestClosedStockCardMenuCopiesItsCode: the 已清仓 card carries the code in its
// context menu too, so a closed stock can be pasted elsewhere without opening
// it first. The press still announces itself in the page's toasts.
func TestClosedStockCardMenuCopiesItsCode(t *testing.T) {
	repo, accounts := recordLayoutFixture()
	store := newAccountStore()
	store.reset(accounts)
	panel := newRecordsPanel(store, newQuoteFeed(nil))
	panel.toaster = &ui.Toaster{}
	panel.setRepository(repo)
	panel.openRound = func(string, string) {}

	driver := pagetest.Run(t, recordsTestView(panel))
	pagetest.RightClickText(t, driver, "浦发银行")
	pagetest.Click(t, driver, "复制股票代码")
	if got := driver.Clipboard(); got != "600000" {
		t.Fatalf("the clipboard holds %q, not the closed stock's code", got)
	}
	toasts := panel.toaster.GetToasts()
	if len(toasts) != 1 || toasts[0].Kind != ui.ToastSuccess {
		t.Fatalf("toasts = %+v, want one success for the copy", toasts)
	}
}

// TestLadderRowsCopyTheirCodes: every stock in the ladder carries its code as a
// copy target, broken rows included.
func TestLadderRowsCopyTheirCodes(t *testing.T) {
	driver := ladderTestDriver(t, []domain.StockLimitRung{
		{Level: 1, Entries: ladderTestEntries("甲", 3)},
	}, 1200, 800)

	x, y := codeHitCenter(t, driver, "600001")
	if err := driver.Click(x, y); err != nil {
		t.Fatal(err)
	}
	if got := driver.Clipboard(); got != "600001" {
		t.Fatalf("the clipboard holds %q, not the ladder row's code", got)
	}
}
