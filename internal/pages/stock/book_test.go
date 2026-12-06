package stock

import (
	"context"
	"testing"

	"transactions/internal/domain"
)

// Book test account: one stock still open at 0 手, one closed, and the tables a
// screen joins.
func TestStockBookDerivesHeldPositionsAndSaysWhichTableFailed(t *testing.T) {
	ctx := context.Background()
	reads := map[string]int{}
	count := func(name string) func(context.Context, string) error {
		return func(context.Context, string) error {
			reads[name]++
			return nil
		}
	}
	var source stockBookSource
	source.positions = func(context.Context, string) ([]domain.StockPosition, error) {
		count("positions")(ctx, "")
		return []domain.StockPosition{
			{StockCode: "600000", StockName: "浦发银行", Quantity: 0},
			{StockCode: "000001", StockName: "平安银行", Quantity: 0},
			{StockCode: "600519", StockName: "贵州茅台", Quantity: 100},
		}, nil
	}
	source.trades = func(context.Context, string) ([]domain.StockTrade, error) {
		count("trades")(ctx, "")
		return []domain.StockTrade{
			{ID: "a", StockCode: "600000", TradeType: domain.TradeOpen, TradeTime: 10},
			{ID: "b", StockCode: "600000", TradeType: domain.TradeReduce, TradeTime: 20},
			{ID: "c", StockCode: "000001", TradeType: domain.TradeOpen, TradeTime: 10},
			{ID: "d", StockCode: "000001", TradeType: domain.TradeClose, TradeTime: 30},
		}, nil
	}
	source.rounds = func(context.Context, string) ([]domain.StockTradeRound, error) {
		count("rounds")(ctx, "")
		return nil, nil
	}
	source.histories = func(context.Context, string) ([]domain.StockTradeHistory, error) {
		count("histories")(ctx, "")
		return nil, nil
	}
	source.dayReviews = func(context.Context, string) ([]domain.StockDayReview, error) {
		count("dayReviews")(ctx, "")
		return nil, nil
	}
	source.tags = func(context.Context, string) ([]string, error) {
		count("tags")(ctx, "")
		return []string{"分析"}, nil
	}
	source.fee = func(context.Context, string) (domain.StockFeeSetting, error) {
		count("fee")(ctx, "")
		return domain.DefaultStockFeeSetting(), nil
	}
	source.templates = func(context.Context, string) (domain.StockReviewSetting, error) {
		count("templates")(ctx, "")
		return domain.StockReviewSetting{}, nil
	}

	book, err := loadStockBook(ctx, "acc", source)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{
		"positions": 1, "trades": 1, "rounds": 1, "histories": 1,
		"dayReviews": 1, "tags": 1, "fee": 1, "templates": 1,
	} {
		if reads[name] != want {
			t.Fatalf("%s read %d times, want %d", name, reads[name], want)
		}
	}

	// 减仓到 0 手 still belongs to 持仓; a closed round does not.
	if len(book.held) != 2 {
		t.Fatalf("held = %+v", book.held)
	}
	if book.held[0].StockCode != "600000" || book.held[1].StockCode != "600519" {
		t.Fatalf("held = %+v", book.held)
	}
	if len(book.tradesByCode["600000"]) != 2 {
		t.Fatalf("trades by code = %+v", book.tradesByCode)
	}
	if book.fee != domain.DefaultStockFeeSetting() || len(book.tags) != 1 {
		t.Fatalf("book did not carry the settings: %+v", book)
	}
}

// TestStockBookLeavesTablesTheSourceDoesNotHaveEmpty is the test-only shape: a
// screen driven alone has a narrow repository, and the book only carries the
// reads it was given.
func TestStockBookLeavesTablesTheSourceDoesNotHaveEmpty(t *testing.T) {
	book, err := loadStockBook(context.Background(), "acc", stockBookSource{
		trades: func(context.Context, string) ([]domain.StockTrade, error) {
			return []domain.StockTrade{{StockCode: "600000", TradeType: domain.TradeOpen, TradeTime: 1}}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(book.trades) != 1 || len(book.positions) != 0 || len(book.tags) != 0 {
		t.Fatalf("book = %+v", book)
	}
	if len(book.tradesByCode["600000"]) != 1 {
		t.Fatalf("trades by code = %+v", book.tradesByCode)
	}
}
