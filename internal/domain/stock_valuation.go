package domain

// PositionValuation is the current worth of one open position. The card and the
// detail header read the same numbers, so a missing quote or a partial round
// cannot make them disagree.
type PositionValuation struct {
	// MarketValueCents is the latest price times the shares, or the position's
	// cost when there is no usable quote.
	MarketValueCents int64
	// PnlCents is the market value plus the current round's cash flow (buy cost
	// and fees out, sale proceeds and fees in).
	PnlCents int64
	// Rate is PnlCents as a percentage of the round's net investment (buy cost
	// minus sale proceeds); nil when that investment is not positive, as after a
	// zero-share open or a liquidation.
	Rate *float64
}

// ValuePosition values one position from its remaining cost, the current
// round's trades and, when known, the latest quote. A nil or non-positive quote
// marks the remaining shares at cost, so a failed fetch leaves the card on cost
// rather than inventing a price; after a partial sale that fallback still counts
// the proceeds, as the cards always did.
func ValuePosition(position StockPosition, trades []StockTrade, quote *StockQuote) PositionValuation {
	flow := RoundFlowOf(trades)
	marketValue := position.TotalCostCents
	if quote != nil && quote.LatestPrice > 0 {
		marketValue = AmountOf(quote.LatestPrice, int64(position.Quantity))
	}
	pnl := marketValue + flow.CashFlow
	return PositionValuation{
		MarketValueCents: marketValue,
		PnlCents:         pnl,
		Rate:             FloatingPnlRate(pnl, flow.CashFlow),
	}
}
