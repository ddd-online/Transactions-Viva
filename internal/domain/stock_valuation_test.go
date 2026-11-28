package domain

import "testing"

// valuationTrade is a buy/sell line with the fields valuation reads.
func valuationTrade(kind string, shares int, priceMilli, feeCents int64) StockTrade {
	return StockTrade{
		TradeType:   kind,
		Shares:      shares,
		PriceMilli:  priceMilli,
		AmountCents: AmountOf(priceMilli, int64(shares)),
		FeeCents:    feeCents,
	}
}

func TestValuePositionFallsBackToCostWithoutAQuote(t *testing.T) {
	position := StockPosition{Quantity: 100, TotalCostCents: 50100}
	trades := []StockTrade{valuationTrade(TradeOpen, 100, 5000, 100)}

	got := ValuePosition(position, trades, nil)
	if got.MarketValueCents != 50100 {
		t.Fatalf("market value = %d, want cost 50100", got.MarketValueCents)
	}
	if got.PnlCents != 0 {
		t.Fatalf("pnl = %d, want 0", got.PnlCents)
	}
	if got.Rate == nil || *got.Rate != 0 {
		t.Fatalf("rate = %v, want 0", got.Rate)
	}

	// A zero latest price is as unknown as no quote.
	zero := StockQuote{LatestPrice: 0}
	if got := ValuePosition(position, trades, &zero); got.MarketValueCents != 50100 {
		t.Fatalf("market value with a zero quote = %d, want cost", got.MarketValueCents)
	}
}

func TestValuePositionAfterAPartialReduction(t *testing.T) {
	// Buy 100 at 10.00 with 0.10 fee, sell 40 at 12.00 with 0.05 fee: the
	// remaining 60 shares cost 600.00 and the round's net flow is -520.15.
	position := StockPosition{Quantity: 60, TotalCostCents: 60000}
	trades := []StockTrade{
		valuationTrade(TradeOpen, 100, 10000, 10),
		valuationTrade(TradeReduce, 40, 12000, 5),
	}
	quote := StockQuote{LatestPrice: 13000}

	got := ValuePosition(position, trades, &quote)
	if got.MarketValueCents != 78000 {
		t.Fatalf("market value = %d, want 78000", got.MarketValueCents)
	}
	wantPnl := int64(78000) - 52015
	if got.PnlCents != wantPnl {
		t.Fatalf("pnl = %d, want %d", got.PnlCents, wantPnl)
	}
	if got.Rate == nil || *got.Rate != 49.96 {
		t.Fatalf("rate = %v, want 49.96", got.Rate)
	}
}

func TestValuePositionAfterALiquidation(t *testing.T) {
	// A close empties the current round, so the position has no value left to
	// show; its realised profit belongs to the settled round, not this card.
	position := StockPosition{Quantity: 0, TotalCostCents: 0}
	trades := []StockTrade{
		valuationTrade(TradeOpen, 100, 10000, 10),
		valuationTrade(TradeClose, 100, 12000, 5),
	}
	quote := StockQuote{LatestPrice: 13000}

	got := ValuePosition(position, trades, &quote)
	if got.MarketValueCents != 0 {
		t.Fatalf("market value = %d, want 0", got.MarketValueCents)
	}
	if got.PnlCents != 0 {
		t.Fatalf("pnl = %d, want 0 after the close", got.PnlCents)
	}
	if got.Rate != nil {
		t.Fatalf("rate = %v, want nil after the close", got.Rate)
	}
}

func TestValuePositionWithAZeroShareOpenRound(t *testing.T) {
	// Reduced to zero shares without closing: the round stays current, its net
	// investment is negative again, and the valuation is the round's cash flow.
	position := StockPosition{Quantity: 0, TotalCostCents: 0}
	trades := []StockTrade{
		valuationTrade(TradeOpen, 100, 10000, 10),
		valuationTrade(TradeReduce, 100, 11000, 5),
	}

	got := ValuePosition(position, trades, nil)
	if got.MarketValueCents != 0 {
		t.Fatalf("market value = %d, want 0", got.MarketValueCents)
	}
	if got.PnlCents != 9985 {
		t.Fatalf("pnl = %d, want 9985", got.PnlCents)
	}
	if got.Rate != nil {
		t.Fatalf("rate = %v, want nil: the round has no cost left", got.Rate)
	}
}

// TestValuePositionWithoutAQuoteAfterAPartialReduction pins the cost-basis
// fallback: the remaining shares stay at cost while the sale's proceeds already
// sit in the round's flow, so the card shows a paper profit even without a
// price. That is the number the cards showed before the extraction.
func TestValuePositionWithoutAQuoteAfterAPartialReduction(t *testing.T) {
	position := StockPosition{Quantity: 60, TotalCostCents: 60000}
	trades := []StockTrade{
		valuationTrade(TradeOpen, 100, 10000, 10),
		valuationTrade(TradeReduce, 40, 12000, 5),
	}

	got := ValuePosition(position, trades, nil)
	if got.MarketValueCents != 60000 {
		t.Fatalf("market value = %d, want remaining cost 60000", got.MarketValueCents)
	}
	if got.PnlCents != 7985 {
		t.Fatalf("pnl = %d, want 7985", got.PnlCents)
	}
	if got.Rate == nil || *got.Rate != 15.35 {
		t.Fatalf("rate = %v, want 15.35", got.Rate)
	}
}
