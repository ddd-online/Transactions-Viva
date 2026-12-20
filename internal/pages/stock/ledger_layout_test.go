package stock

import (
	"math"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/components/layout"
	"transactions/internal/domain"
)

// TestLedgerSheetGroupsSitOneSheetGapApart: the ledger's three groups are parts
// of one section read top to bottom, so the air between them is SheetGap;
// GroupGap stays the distance between two sections of a page.
func TestLedgerSheetGroupsSitOneSheetGapApart(t *testing.T) {
	sheet := ledgerSheet{
		Entry: &domain.StockLedgerEntry{
			WhyBuy: "算力板块龙头，上方抛压小。", StopLoss: "19.9", TakeProfit: "22",
			FollowedSystem: "部分", Summary: "已经要触发严重异动",
		},
		BuyPrice: "20.76", BuyCost: "¥2081.00",
		Closed: true, SellPrice: "21.33", SellNet: "¥2126.93", NetPnl: "¥45.93", HasNet: true,
	}
	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{Theme: &theme, View: func() {
		ui.Column().FillWidth().Pad(16).Children(func() { ledgerSheetView(sheet) })
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1000, Height: 900}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	bottoms, tops := map[string]float32{}, map[string]float32{}
	for _, text := range driver.Snapshot().Texts {
		bottoms[text.Value] = text.Bounds.Y + text.Bounds.Height
		tops[text.Value] = text.Bounds.Y
	}
	// The last value of a group and the head of the group under it.
	for _, pair := range [][2]string{{"20.76", "清仓结果"}, {"21.33", "执行复盘"}} {
		got := tops[pair[1]] - bottoms[pair[0]]
		if math.Abs(float64(got-layout.SheetGap)) > 0.5 {
			t.Fatalf("the sheet leaves %.1fpx between %s and %s; want the sheet gap %.1f",
				got, pair[0], pair[1], layout.SheetGap)
		}
	}
}
