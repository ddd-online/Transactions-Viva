package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	"transactions/internal/domain"
	"transactions/internal/repository"
)

func seedStockCash(t *testing.T, workspace *Workspace, accountID string, cents int64) {
	t.Helper()
	if err := workspace.AddStockPrincipal(context.Background(), accountID, cents, ""); err != nil {
		t.Fatalf("AddStockPrincipal: %v", err)
	}
}

func TestCreateStockOrderBuyCloseAndRound(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	seedStockCash(t, workspace, account.ID, 100_000)

	trades, err := workspace.CreateStockOrder(ctx, repository.StockOrderRequest{
		AccountID: account.ID, StockCode: "600000", StockName: "浦发银行",
		TradeType: domain.TradeOpen, Tag: "打板",
		Fills: []repository.StockFill{{PriceMilli: 5_000, Lots: 1}},
	})
	if err != nil {
		t.Fatalf("CreateStockOrder open: %v", err)
	}
	if len(trades) != 1 || trades[0].AmountCents != 50_000 || trades[0].FeeCents != 501 {
		t.Fatalf("open trades = %+v", trades)
	}
	summary, _ := workspace.StockAccountSummary(ctx, account.ID)
	if summary.PositionCost != 50_501 || summary.AvailableCash != 49_499 {
		t.Fatalf("summary after open = %+v", summary)
	}

	trades, err = workspace.CreateStockOrder(ctx, repository.StockOrderRequest{
		AccountID: account.ID, StockCode: "600000", StockName: "浦发银行",
		TradeType: domain.TradeClose, Tag: "打板",
		Fills: []repository.StockFill{{PriceMilli: 6_000, Lots: 1}},
	})
	if err != nil {
		t.Fatalf("CreateStockOrder close: %v", err)
	}
	if len(trades) != 1 || trades[0].SellRealizedPnlCents == nil || *trades[0].SellRealizedPnlCents != 8_968 {
		t.Fatalf("close trades = %+v", trades)
	}
	summary, _ = workspace.StockAccountSummary(ctx, account.ID)
	if summary.PositionCost != 0 || summary.AvailableCash != 108_968 {
		t.Fatalf("summary after close = %+v", summary)
	}

	var rounds int
	var roundTag string
	var roundReview string
	db, _ := workspace.dbHandle()
	if err := db.QueryRowContext(ctx,
		"SELECT COUNT(*), COALESCE(MAX(tag), ''), COALESCE(MAX(review), '') FROM stock_trade_round WHERE account_id = ?",
		account.ID).Scan(&rounds, &roundTag, &roundReview); err != nil {
		t.Fatal(err)
	}
	if rounds != 1 || roundTag != "打板" || roundReview != "" {
		t.Fatalf("round = %d tag=%q review=%q", rounds, roundTag, roundReview)
	}
	var positionTag string
	if err := db.QueryRowContext(ctx, "SELECT tag FROM stock_position WHERE account_id = ? AND stock_code = '600000'", account.ID).Scan(&positionTag); err != nil {
		t.Fatal(err)
	}
	if positionTag != "" {
		t.Fatalf("position tag after close = %q", positionTag)
	}
}

func TestCreateStockOrderRejectsOversell(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	seedStockCash(t, workspace, account.ID, 100_000)
	if _, err := workspace.CreateStockOrder(ctx, repository.StockOrderRequest{
		AccountID: account.ID, StockCode: "600000", StockName: "浦发银行", TradeType: domain.TradeOpen,
		Fills: []repository.StockFill{{PriceMilli: 5_000, Lots: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	_, err := workspace.CreateStockOrder(ctx, repository.StockOrderRequest{
		AccountID: account.ID, StockCode: "600000", StockName: "浦发银行", TradeType: domain.TradeReduce,
		Fills: []repository.StockFill{{PriceMilli: 6_000, Lots: 2}},
	})
	if !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("oversell error = %v", err)
	}
	if _, err := workspace.CreateStockOrder(ctx, repository.StockOrderRequest{
		AccountID: account.ID, StockCode: "600000", StockName: "浦发银行", TradeType: domain.TradeClose,
		Fills: []repository.StockFill{{PriceMilli: 6_000, Lots: 1}},
	}); err != nil {
		t.Fatalf("close after failed reduce: %v", err)
	}
}

func TestCreateStockOrderArchiveOnly(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	seedStockCash(t, workspace, account.ID, 100_000)
	if _, err := workspace.CreateStockOrder(ctx, repository.StockOrderRequest{
		AccountID: account.ID, StockCode: "000001", StockName: "平安银行", TradeType: domain.TradeOpen,
		Fills: []repository.StockFill{{PriceMilli: 5_000, Lots: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	// Reduce all shares without closing: the round stays open at 0 shares.
	if _, err := workspace.CreateStockOrder(ctx, repository.StockOrderRequest{
		AccountID: account.ID, StockCode: "000001", StockName: "平安银行", TradeType: domain.TradeReduce,
		Fills: []repository.StockFill{{PriceMilli: 5_000, Lots: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	trades, err := workspace.CreateStockOrder(ctx, repository.StockOrderRequest{
		AccountID: account.ID, StockCode: "000001", StockName: "平安银行", TradeType: domain.TradeClose,
	})
	if err != nil {
		t.Fatalf("archive-only close: %v", err)
	}
	if len(trades) != 1 || trades[0].Shares != 0 || trades[0].AmountCents != 0 {
		t.Fatalf("archive marker = %+v", trades)
	}
	var rounds int
	db, _ := workspace.dbHandle()
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM stock_trade_round WHERE account_id = ?", account.ID).Scan(&rounds); err != nil {
		t.Fatal(err)
	}
	if rounds != 1 {
		t.Fatalf("rounds = %d", rounds)
	}
}

// TestStockTradesKeepTheirOrder: the trades of one round are recorded in one
// wall-clock second (the dialog only asks for the day), so created_at is what
// keeps their order — the 清仓 that closes the round has to read as its last
// trade, or the round still looks open after it was archived.
func TestStockTradesKeepTheirOrder(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	seedStockCash(t, workspace, account.ID, 100_000)
	order := func(kind string, lots int) {
		t.Helper()
		request := repository.StockOrderRequest{
			AccountID: account.ID, StockCode: "000001", StockName: "平安银行",
			TradeType: kind,
		}
		if lots > 0 {
			request.Fills = []repository.StockFill{{PriceMilli: 5_000, Lots: lots}}
		}
		if _, err := workspace.CreateStockOrder(ctx, request); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	order(domain.TradeOpen, 2)
	order(domain.TradeReduce, 2)
	order(domain.TradeClose, 0)

	trades, err := workspace.StockTrades(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	kinds := make([]string, 0, len(trades))
	for _, trade := range trades {
		kinds = append(kinds, trade.TradeType)
	}
	if got, want := strings.Join(kinds, " "), "open reduce close"; got != want {
		t.Fatalf("trades read back as %q, want %q", got, want)
	}
	if current := domain.CurrentRoundTrades(trades); len(current) != 0 {
		t.Fatalf("the archived round still reads as open: %+v", current)
	}
}

// TestSettleStockTradeIsTheOneCostRule locks the arithmetic both the order
// write and the rebuild settle through: a buy adds cost, a sell takes the cost
// basis of its shares, and the last sell leaves no cost behind.
func TestSettleStockTradeIsTheOneCostRule(t *testing.T) {
	position := domain.StockPosition{}
	buy := domain.StockTrade{
		TradeType: domain.TradeOpen, Shares: 200, AmountCents: 20_000, FeeCents: 5,
	}
	if err := settleStockTrade(&position, &buy); err != nil {
		t.Fatal(err)
	}
	if position.Quantity != 200 || position.TotalCostCents != 20_005 {
		t.Fatalf("after buy: quantity=%d cost=%d", position.Quantity, position.TotalCostCents)
	}

	sell := domain.StockTrade{
		TradeType: domain.TradeReduce, Shares: 100, AmountCents: 11_000, FeeCents: 5,
	}
	if err := settleStockTrade(&position, &sell); err != nil {
		t.Fatal(err)
	}
	if sell.SellRealizedPnlCents == nil || *sell.SellRealizedPnlCents != 992 {
		t.Fatalf("realized = %v, want 992", sell.SellRealizedPnlCents)
	}
	if position.Quantity != 100 || position.TotalCostCents != 10_002 {
		t.Fatalf("after half sell: quantity=%d cost=%d", position.Quantity, position.TotalCostCents)
	}

	last := domain.StockTrade{
		TradeType: domain.TradeClose, Shares: 100, AmountCents: 11_000, FeeCents: 5,
	}
	if err := settleStockTrade(&position, &last); err != nil {
		t.Fatal(err)
	}
	if position.Quantity != 0 || position.TotalCostCents != 0 {
		t.Fatalf("after close: quantity=%d cost=%d", position.Quantity, position.TotalCostCents)
	}

	// A close at 0 手 is a marker with no fill: it books nothing.
	marker := domain.StockTrade{TradeType: domain.TradeClose}
	if err := settleStockTrade(&position, &marker); err != nil {
		t.Fatal(err)
	}
	if marker.SellRealizedPnlCents == nil || *marker.SellRealizedPnlCents != 0 {
		t.Fatalf("0 手 close realized = %v", marker.SellRealizedPnlCents)
	}

	// Selling more than the position holds is refused, as both paths need.
	if err := settleStockTrade(&position, &domain.StockTrade{TradeType: domain.TradeReduce, Shares: 100}); err == nil {
		t.Fatal("selling more than the position holds was accepted")
	}

	position.Quantity, position.TotalCostCents = 0, 0
	position.Review, position.Tag = "复盘", "尾盘"
	clearClosedPosition(&position)
	if position.Review != "" || position.Tag != "" {
		t.Fatalf("a closed round kept its drafts: %+v", position)
	}
}

// TestArchivingARoundAdoptsItsDrafts is the one-round rule: the order path
// closes a round through the archivist, which moves the open round's day review
// and ledger onto it, and a rebuild that removes the round takes them with it.
func TestArchivingARoundAdoptsItsDrafts(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	seedStockCash(t, workspace, account.ID, 100_000)
	order := func(kind string, lots int) []domain.StockTrade {
		t.Helper()
		request := repository.StockOrderRequest{
			AccountID: account.ID, StockCode: "000001", StockName: "平安银行",
			TradeType: kind, TradeTime: 1_796_529_600,
		}
		if lots > 0 {
			request.Fills = []repository.StockFill{{PriceMilli: 5_000, Lots: lots}}
		}
		trades, err := workspace.CreateStockOrder(ctx, request)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		return trades
	}
	order(domain.TradeOpen, 1)
	if _, err := workspace.SaveStockLedger(ctx, domain.StockLedgerEntry{
		AccountID: account.ID, StockCode: "000001", WhyBuy: "突破",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.UpdateStockDayReview(ctx, account.ID, "000001", domain.Today(), "放量"); err != nil {
		t.Fatal(err)
	}
	closing := order(domain.TradeClose, 1)

	rounds, err := workspace.StockRounds(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rounds) != 1 {
		t.Fatalf("rounds = %+v", rounds)
	}
	entries, err := workspace.StockLedgerEntries(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].RoundID != rounds[0].ID {
		t.Fatalf("the ledger did not follow its round: %+v", entries)
	}
	reviews, err := workspace.StockDayReviews(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(reviews) != 1 || reviews[0].RoundID != rounds[0].ID {
		t.Fatalf("the day review did not follow its round: %+v", reviews)
	}

	// Deleting the close fill reopens the cycle: the rebuilt account has no
	// round, and neither the review nor the ledger may point at a gone round.
	if len(closing) == 0 {
		t.Fatal("the close order wrote no trade")
	}
	if err := workspace.DeleteStockOrder(ctx, account.ID, closing[0].OrderID); err != nil {
		t.Fatal(err)
	}
	if rounds, err = workspace.StockRounds(ctx, account.ID); err != nil {
		t.Fatal(err)
	}
	if len(rounds) != 0 {
		t.Fatalf("rounds after the rebuild = %+v", rounds)
	}
	if entries, err = workspace.StockLedgerEntries(ctx, account.ID); err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.RoundID != "" {
			t.Fatalf("a ledger survived its deleted round: %+v", entry)
		}
	}
}
