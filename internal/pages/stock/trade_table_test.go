package stock

import (
	"testing"

	"github.com/vivaui/viva/ui"

	"transactions/internal/domain"
	"transactions/internal/pages/pagetest"
)

// tradeTableTestTrades is one buy and one sell: the two directions the money
// cells have to show.
func tradeTableTestTrades() []domain.StockTrade {
	return []domain.StockTrade{
		{
			ID: "t1", StockCode: "600000", StockName: "浦发银行",
			TradeType: domain.TradeOpen, PriceMilli: 10_800, Lots: 1, Shares: 100,
			AmountCents: 108_000, FeeCents: 540, TradeTime: 1_796_529_600,
		},
		{
			ID: "t2", StockCode: "600000", StockName: "浦发银行",
			TradeType: domain.TradeReduce, PriceMilli: 11_200, Lots: 1, Shares: 100,
			AmountCents: 112_000, FeeCents: 560, TradeTime: 1_796_529_600,
		},
	}
}

// TestTradeTableWritesOneMoneyFace locks the reason the table is one module:
// every money cell of a row uses the same ¥ face, whichever screen paints it.
func TestTradeTableWritesOneMoneyFace(t *testing.T) {
	columns := []tradeColumnSpec{
		fixedTradeColumn(tradeColumnDate, 112),
		fixedTradeColumn(tradeColumnType, 56),
		fixedTradeColumn(tradeColumnAmount, 120),
		fixedTradeColumn(tradeColumnFee, 96),
		fixedTradeColumn(tradeColumnActions, 56),
	}
	driver := pagetest.RunWith(t, func(c ui.C) {
		tradeTable(c, tradeTableSpec{
			trades:  tradeTableTestTrades(),
			columns: columns,
			edit:    func(domain.StockTrade) {},
			remove:  func(domain.StockTrade) {},
		})
	}, pagetest.Options{Width: 720, Height: 320})

	for _, want := range []string{"¥1080.00", "¥5.40", "¥1120.00", "¥5.60"} {
		if !pagetest.Shows(driver, want) {
			t.Fatalf("the table did not paint %q", want)
		}
	}
	// 资金变动 is not one of the columns here, so the signed cash stays out.
	if pagetest.Shows(driver, "-¥1085.40") {
		t.Fatal("a column the screen did not ask for was painted")
	}
}

// TestTradeTableCashColumnIsSigned checks the optional 资金变动 column: a buy
// costs amount plus fee, a sell returns amount minus fee.
func TestTradeTableCashColumnIsSigned(t *testing.T) {
	columns := []tradeColumnSpec{
		fixedTradeColumn(tradeColumnAmount, 120),
		fixedTradeColumn(tradeColumnCash, 120),
	}
	driver := pagetest.RunWith(t, func(c ui.C) {
		tradeTable(c, tradeTableSpec{trades: tradeTableTestTrades(), columns: columns})
	}, pagetest.Options{Width: 520, Height: 240})

	for _, want := range []string{"-¥1085.40", "¥1114.40"} {
		if !pagetest.Shows(driver, want) {
			t.Fatalf("the cash column did not paint %q", want)
		}
	}
}

// TestTradeTableHidesEditOnCloseFills is the 记录 rule: a close fill has no 编辑,
// but the slot stays so 删除 lines up with the rows above.
func TestTradeTableHidesEditOnCloseFills(t *testing.T) {
	trades := []domain.StockTrade{{
		ID: "t3", StockCode: "600000", TradeType: domain.TradeClose,
		PriceMilli: 11_000, Lots: 1, Shares: 100, AmountCents: 110_000, FeeCents: 550,
		TradeTime: 1_796_529_600,
	}}
	columns := []tradeColumnSpec{fixedTradeColumn(tradeColumnActions, 72)}
	driver := pagetest.RunWith(t, func(c ui.C) {
		tradeTable(c, tradeTableSpec{
			trades:   trades,
			columns:  columns,
			compact:  true,
			editable: func(trade domain.StockTrade) bool { return trade.TradeType != domain.TradeClose },
			edit:     func(domain.StockTrade) { t.Error("a close fill offered 编辑") },
			remove:   func(domain.StockTrade) {},
		})
	}, pagetest.Options{Width: 320, Height: 200})

	edits, deletes := 0, 0
	for _, hit := range driver.Snapshot().Hits {
		switch hit.Label {
		case "编辑成交":
			edits++
		case "删除整笔委托":
			deletes++
		}
	}
	if edits != 0 {
		t.Fatalf("a close fill offered 编辑 %d times", edits)
	}
	if deletes != 1 {
		t.Fatalf("the close row offered %d 删除 buttons, want 1", deletes)
	}
}
