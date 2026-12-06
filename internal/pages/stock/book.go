package stock

import (
	"context"

	"transactions/internal/domain"
)

// stockBook is the account picture one change loads: every table more than one
// screen reads, plus the two derivations the screens already need — the
// positions still held, and the trades keyed by stock.
type stockBook struct {
	accountID string

	// positions is every row the account has; held is what the 持仓 screen
	// lists: shares, or a 0-share round that is still open.
	positions    []domain.StockPosition
	held         []domain.StockPosition
	trades       []domain.StockTrade
	tradesByCode map[string][]domain.StockTrade

	rounds     []domain.StockTradeRound
	histories  []domain.StockTradeHistory
	dayReviews []domain.StockDayReview
	tags       []string
	fee        domain.StockFeeSetting
	templates  domain.StockReviewSetting
}

// stockBookSource is the reads one book load may use. A nil read is a table the
// caller does not have — a screen driven alone over its narrow repository — and
// the book leaves that table empty.
type stockBookSource struct {
	positions  func(context.Context, string) ([]domain.StockPosition, error)
	trades     func(context.Context, string) ([]domain.StockTrade, error)
	rounds     func(context.Context, string) ([]domain.StockTradeRound, error)
	histories  func(context.Context, string) ([]domain.StockTradeHistory, error)
	dayReviews func(context.Context, string) ([]domain.StockDayReview, error)
	tags       func(context.Context, string) ([]string, error)
	fee        func(context.Context, string) (domain.StockFeeSetting, error)
	templates  func(context.Context, string) (domain.StockReviewSetting, error)
}

// loadStockBook reads the account picture once. The first failed read is the
// error: the store wraps it with the table it was reading.
func loadStockBook(ctx context.Context, accountID string, source stockBookSource) (*stockBook, error) {
	book := &stockBook{accountID: accountID, tradesByCode: map[string][]domain.StockTrade{}}
	var err error
	if source.positions != nil {
		if book.positions, err = source.positions(ctx, accountID); err != nil {
			return nil, err
		}
	}
	if source.trades != nil {
		if book.trades, err = source.trades(ctx, accountID); err != nil {
			return nil, err
		}
	}
	if source.dayReviews != nil {
		if book.dayReviews, err = source.dayReviews(ctx, accountID); err != nil {
			return nil, err
		}
	}
	if source.tags != nil {
		if book.tags, err = source.tags(ctx, accountID); err != nil {
			return nil, err
		}
	}
	if source.fee != nil {
		if book.fee, err = source.fee(ctx, accountID); err != nil {
			return nil, err
		}
	}
	if source.templates != nil {
		if book.templates, err = source.templates(ctx, accountID); err != nil {
			return nil, err
		}
	}
	if source.rounds != nil {
		if book.rounds, err = source.rounds(ctx, accountID); err != nil {
			return nil, err
		}
	}
	if source.histories != nil {
		if book.histories, err = source.histories(ctx, accountID); err != nil {
			return nil, err
		}
	}
	for _, trade := range book.trades {
		book.tradesByCode[trade.StockCode] = append(book.tradesByCode[trade.StockCode], trade)
	}
	book.held = heldPositions(book.positions, book.tradesByCode)
	return book, nil
}
