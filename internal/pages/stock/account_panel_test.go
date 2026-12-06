package stock

import (
	"testing"

	"transactions/internal/domain"
)

// TestAccountOverviewCountsOnlySettledRounds pins that the account's 已实现盈亏
// is the settled-round concept: an open round's reduction (whose proceeds are
// already in the cash flow) does not leak into it.
func TestAccountOverviewCountsOnlySettledRounds(t *testing.T) {
	p := newAccountPanel(newAccountStore(), newQuoteFeed(nil))
	p.trades = []domain.StockTrade{
		{StockCode: "000001", TradeType: domain.TradeOpen, Shares: 100, AmountCents: 100000, FeeCents: 10},
		{StockCode: "000001", TradeType: domain.TradeReduce, Shares: 40, AmountCents: 48000, FeeCents: 5},
		{StockCode: "600000", TradeType: domain.TradeOpen, Shares: 100, AmountCents: 100000, FeeCents: 10},
		{StockCode: "600000", TradeType: domain.TradeClose, Shares: 100, AmountCents: 120000, FeeCents: 5},
	}
	// The book hands the panel the same trades already grouped by stock.
	p.tradesByCode = map[string][]domain.StockTrade{}
	for _, trade := range p.trades {
		p.tradesByCode[trade.StockCode] = append(p.tradesByCode[trade.StockCode], trade)
	}
	if got := p.overview().SettledRoundPnlCents; got != 19985 {
		t.Fatalf("settled pnl = %d, want only the closed round's 19985", got)
	}
}
