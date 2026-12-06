package domain

import "testing"

func trade(id, tradeType string, amount, fee int64) StockTrade {
	return StockTrade{
		ID:          id,
		TradeType:   tradeType,
		AmountCents: amount,
		FeeCents:    fee,
		Shares:      100,
	}
}

func TestCurrentRoundTrades(t *testing.T) {
	trades := []StockTrade{
		trade("1", TradeOpen, 100, 1),
		trade("2", TradeAdd, 200, 2),
		trade("3", TradeReduce, 300, 3),
		trade("4", TradeClose, 400, 4),
		trade("5", TradeOpen, 500, 5),
	}
	current := CurrentRoundTrades(trades)
	if len(current) != 1 || current[0].ID != "5" {
		t.Fatalf("current round = %+v", current)
	}

	// 减仓到 0 不结束轮次：close 之前的 reduce 仍留在当前轮。
	trades = []StockTrade{
		trade("1", TradeOpen, 1000, 1),
		trade("2", TradeReduce, 900, 1),
	}
	if current := CurrentRoundTrades(trades); len(current) != 2 {
		t.Fatalf("reduce-to-zero round length = %d", len(current))
	}
}

func TestRoundFlowAndSettledRoundPnl(t *testing.T) {
	trades := []StockTrade{
		trade("1", TradeOpen, 10_000, 5),
		trade("2", TradeAdd, 20_000, 10),
		trade("3", TradeReduce, 15_000, 5),
		trade("4", TradeClose, 20_000, 5),
	}
	flow := RoundFlowOf(trades[:3])
	if flow.BuyCost != 30_015 || flow.CashFlow != -15_020 {
		t.Fatalf("round flow = %+v", flow)
	}
	if got := SettledRoundPnl(trades); got != 4_975 {
		t.Fatalf("settled pnl = %d", got)
	}
	buyCost, sellNet, pnl, rate := RoundPnl(trades)
	if buyCost != 30_015 || sellNet != 34_990 || pnl != 4_975 || rate != 16.58 {
		t.Fatalf("round pnl = %d %d %d %.2f", buyCost, sellNet, pnl, rate)
	}
}

func TestCostBasis(t *testing.T) {
	if got := CostBasisOf(300, 100, 300); got != 100 {
		t.Fatalf("cost basis = %d", got)
	}
	if got := CostBasisOf(100, 0, 100); got != 0 {
		t.Fatalf("zero-share cost basis = %d", got)
	}
	if got := CostBasisOf(100, 100, 0); got != 0 {
		t.Fatalf("zero-quantity cost basis = %d", got)
	}
}

func TestFloatingPnlRate(t *testing.T) {
	rate := FloatingPnlRate(-101_828, -480_828)
	if rate == nil || *rate != -21.18 {
		t.Fatalf("floating rate = %v", rate)
	}
	if rate := FloatingPnlRate(100, 0); rate != nil {
		t.Fatalf("zero cost rate = %v", rate)
	}
}

func TestTradeTypeHelpers(t *testing.T) {
	if !IsBuy(TradeOpen) || !IsBuy(TradeAdd) || IsBuy(TradeClose) {
		t.Fatal("IsBuy is wrong")
	}
	if !IsSell(TradeReduce) || !IsSell(TradeClose) || IsSell(TradeOpen) {
		t.Fatal("IsSell is wrong")
	}
	if got := TradeTypeLabel(TradeReduce); got != "减仓" {
		t.Fatalf("label = %q", got)
	}
	if got := EffectivePositionTag(""); got != DefaultStockTradeTag {
		t.Fatalf("effective tag = %q", got)
	}
	if got := EffectivePositionTag("打板"); got != "打板" {
		t.Fatalf("effective tag = %q", got)
	}
}

func TestQuoteChangePercent(t *testing.T) {
	value := QuoteChangePercent(11_000, 10_000)
	if value == nil || *value != 10 {
		t.Fatalf("quote change = %v", value)
	}
	if value := QuoteChangePercent(11_000, 0); value != nil {
		t.Fatalf("zero prev close = %v", value)
	}
}

// TestSettledRoundPnlIgnoresAnOpenReduction pins the two P&L concepts: a
// reduction that has not closed the round contributes nothing to the settled
// total, while the round's own current P&L already counts its proceeds.
func TestSettledRoundPnlIgnoresAnOpenReduction(t *testing.T) {
	trades := []StockTrade{
		{TradeType: TradeOpen, Shares: 100, AmountCents: 100000, FeeCents: 10},
		{TradeType: TradeReduce, Shares: 40, AmountCents: 48000, FeeCents: 5},
	}
	if got := SettledRoundPnl(trades); got != 0 {
		t.Fatalf("settled pnl = %d, want 0 while the round is open", got)
	}
	// The per-sale concept already counts this reduction: net proceeds minus
	// the 40 shares' share of the 100010 cost.
	if got := SellRealizedCents(CostBasisOf(100010, 40, 100), 48000, 5); got != 7991 {
		t.Fatalf("sell realized = %d, want 7991", got)
	}
}

func TestSettledRoundPnlDoesNotDependOnOrder(t *testing.T) {
	open := StockTrade{RoundID: "closed", TradeType: TradeOpen, AmountCents: 100000, FeeCents: 10}
	close := StockTrade{RoundID: "closed", TradeType: TradeClose, AmountCents: 120000, FeeCents: 5}
	unclosed := StockTrade{RoundID: "open", TradeType: TradeOpen, AmountCents: 50000, FeeCents: 5}

	if got := SettledRoundPnl([]StockTrade{open, unclosed, close}); got != 19985 {
		t.Fatalf("forward settled = %d, want 19985", got)
	}
	if got := SettledRoundPnl([]StockTrade{close, unclosed, open}); got != 19985 {
		t.Fatalf("reverse settled = %d, want 19985", got)
	}
}

func TestLedgerNumbersOfFoldsTheFiveNumbers(t *testing.T) {
	trades := []StockTrade{
		{TradeType: TradeOpen, Shares: 100, AmountCents: 100000, FeeCents: 10},
		{TradeType: TradeReduce, Shares: 40, AmountCents: 48000, FeeCents: 5},
		// A 0-share marker must not change the fold.
		{TradeType: TradeReduce, Shares: 0, AmountCents: 0, FeeCents: 0},
	}
	numbers := LedgerNumbersOf(trades)
	if numbers.BuyPriceMilli != 10000 || numbers.BuyCostCents != 100010 {
		t.Fatalf("buy = %d / %d", numbers.BuyPriceMilli, numbers.BuyCostCents)
	}
	if numbers.SellPriceMilli == nil || *numbers.SellPriceMilli != 12000 {
		t.Fatalf("sell price = %v", numbers.SellPriceMilli)
	}
	if numbers.SellNetCents == nil || *numbers.SellNetCents != 47995 {
		t.Fatalf("sell net = %v", numbers.SellNetCents)
	}
	if numbers.NetPnlCents == nil || *numbers.NetPnlCents != -52015 {
		t.Fatalf("net pnl = %v", numbers.NetPnlCents)
	}
}

func TestLedgerNumbersOfWithoutASaleHasNoSellNumbers(t *testing.T) {
	numbers := LedgerNumbersOf([]StockTrade{
		{TradeType: TradeOpen, Shares: 100, AmountCents: 100000, FeeCents: 10},
	})
	if numbers.BuyCostCents != 100010 {
		t.Fatalf("buy cost = %d", numbers.BuyCostCents)
	}
	if numbers.SellPriceMilli != nil || numbers.SellNetCents != nil || numbers.NetPnlCents != nil {
		t.Fatalf("sell numbers appeared before a sale: %+v", numbers)
	}
}

func TestTradeOrderIsTheOneOrderRoundsRead(t *testing.T) {
	// 同一刻录入的三笔：id 与类型次序都比时间晚，排序后买入仍在前、清仓仍在后。
	trades := []StockTrade{
		{ID: "c", TradeType: TradeClose, TradeTime: 100, CreatedAt: 3},
		{ID: "b", TradeType: TradeReduce, TradeTime: 100, CreatedAt: 2},
		{ID: "a", TradeType: TradeAdd, TradeTime: 100, CreatedAt: 1},
	}
	SortTrades(trades)
	if got := trades[0].ID + trades[1].ID + trades[2].ID; got != "abc" {
		t.Fatalf("order = %s", got)
	}

	// 乱序输入：排序后当前轮与「是否还在轮内」都只看最后一段。
	trades = []StockTrade{
		{ID: "4", TradeType: TradeOpen, TradeTime: 40},
		{ID: "1", TradeType: TradeOpen, TradeTime: 10},
		{ID: "3", TradeType: TradeClose, TradeTime: 30},
		{ID: "2", TradeType: TradeReduce, TradeTime: 20},
	}
	SortTrades(trades)
	current := CurrentRoundTrades(trades)
	if len(current) != 1 || current[0].ID != "4" {
		t.Fatalf("current = %+v", current)
	}
	if !HasOpenRound(trades) {
		t.Fatal("trades after a close keep the round open")
	}
	if HasOpenRound(nil) {
		t.Fatal("no trades means no open round")
	}

	// 减仓到 0 手不结束轮次；清仓才结束。
	trades = []StockTrade{
		{ID: "1", TradeType: TradeOpen, TradeTime: 10},
		{ID: "2", TradeType: TradeReduce, TradeTime: 20},
	}
	SortTrades(trades)
	if !HasOpenRound(trades) {
		t.Fatal("a round sold down to zero shares is still open")
	}
	trades = append(trades, StockTrade{ID: "3", TradeType: TradeClose, TradeTime: 30})
	SortTrades(trades)
	if HasOpenRound(trades) {
		t.Fatal("a close ends the round")
	}
}
