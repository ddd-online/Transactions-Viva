package stock

import (
	"testing"

	"transactions/internal/domain"
)

// TestLedgerSheetShowsSellNumbersOnlyForAClosedRound pins the shared sheet:
// both pages fold the same five numbers, but an open round keeps its sell
// numbers hidden in the positions page, and a closed round with no sale still
// reads as closed.
func TestLedgerSheetShowsSellNumbersOnlyForAClosedRound(t *testing.T) {
	numbers := domain.LedgerNumbersOf([]domain.StockTrade{
		{TradeType: domain.TradeOpen, Shares: 100, AmountCents: 100000, FeeCents: 10},
		{TradeType: domain.TradeReduce, Shares: 40, AmountCents: 48000, FeeCents: 5},
	})

	open := ledgerSheetOfNumbers(nil, numbers, false)
	if open.Closed || open.SellPrice != "" || open.SellNet != "" || open.HasNet {
		t.Fatalf("open round leaked sell numbers: %+v", open)
	}
	if open.BuyPrice != "10.00" || open.BuyCost != "¥1000.10" {
		t.Fatalf("buy numbers = %q / %q", open.BuyPrice, open.BuyCost)
	}

	closed := ledgerSheetOfNumbers(nil, numbers, true)
	if !closed.Closed || !closed.HasNet || closed.NetCents != -52015 {
		t.Fatalf("closed round = %+v", closed)
	}
}

func TestLedgerSheetKeepsAClosedRoundWithoutSalesClosed(t *testing.T) {
	numbers := domain.LedgerNumbersOf([]domain.StockTrade{
		{TradeType: domain.TradeOpen, Shares: 100, AmountCents: 100000, FeeCents: 10},
	})
	sheet := ledgerSheetOfNumbers(nil, numbers, true)
	if !sheet.Closed {
		t.Fatal("a closed round with only buys lost its closed state")
	}
	if sheet.HasNet || sheet.SellPrice != "" || sheet.SellNet != "" {
		t.Fatalf("sell numbers appeared without a sale: %+v", sheet)
	}
}

func TestLedgerSheetOfViewUsesTheSharedNumbers(t *testing.T) {
	numbers := domain.LedgerNumbersOf([]domain.StockTrade{
		{TradeType: domain.TradeOpen, Shares: 100, AmountCents: 100000, FeeCents: 10},
		{TradeType: domain.TradeClose, Shares: 100, AmountCents: 120000, FeeCents: 5},
	})
	fromView := ledgerSheetOfView(&domain.StockLedgerView{StockLedgerNumbers: numbers})
	direct := ledgerSheetOfNumbers(nil, numbers, true)
	if fromView.BuyPrice != direct.BuyPrice || fromView.BuyCost != direct.BuyCost ||
		fromView.SellPrice != direct.SellPrice || fromView.SellNet != direct.SellNet ||
		fromView.NetPnl != direct.NetPnl || fromView.NetCents != direct.NetCents ||
		fromView.Closed != direct.Closed || fromView.HasNet != direct.HasNet {
		t.Fatalf("records sheet = %+v, shared sheet = %+v", fromView, direct)
	}
	if fromView.NetCents != 19985 {
		t.Fatalf("net = %d, want 19985", fromView.NetCents)
	}
}

func TestPositionsLedgerSheetHidesSellNumbersOnAnOpenRound(t *testing.T) {
	p := newPositionsPanel(newAccountStore(), newQuoteFeed(nil))
	p.tradesByCode["600519"] = []domain.StockTrade{
		{TradeType: domain.TradeOpen, Shares: 100, AmountCents: 100000, FeeCents: 10},
		{TradeType: domain.TradeReduce, Shares: 40, AmountCents: 48000, FeeCents: 5},
	}
	sheet := p.ledgerSheet(&domain.StockPosition{StockCode: "600519", Quantity: 60})
	if sheet.Closed || sheet.SellPrice != "" || sheet.HasNet {
		t.Fatalf("an open round leaked sell numbers: %+v", sheet)
	}
	if sheet.BuyPrice != "10.00" || sheet.BuyCost != "¥1000.10" {
		t.Fatalf("buy numbers = %q / %q", sheet.BuyPrice, sheet.BuyCost)
	}
}
