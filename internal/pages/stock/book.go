package stock

import (
	"context"

	"transactions/internal/domain"
)

// stockBook is the account picture one change loads: every table more than one
// screen reads, plus the two derivations the screens already need — the
// positions still held, and the trades keyed by stock.
type stockBook struct {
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
	book := &stockBook{tradesByCode: map[string][]domain.StockTrade{}}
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
	// The round rules read the stream's order, so the book guarantees it however
	// the source answered.
	domain.SortTrades(book.trades)
	for _, trade := range book.trades {
		book.tradesByCode[trade.StockCode] = append(book.tradesByCode[trade.StockCode], trade)
	}
	book.held = heldPositions(book.positions, book.tradesByCode)
	return book, nil
}

// assetBookSource is 账户's picture: the positions and trades it values.
func assetBookSource(repo accountRepository) stockBookSource {
	return stockBookSource{positions: repo.StockPositions, trades: repo.StockTrades}
}

// positionBookSource is 持仓's picture.
func positionBookSource(repo positionsRepository) stockBookSource {
	return stockBookSource{
		positions:  repo.StockPositions,
		trades:     repo.StockTrades,
		dayReviews: repo.StockDayReviews,
		tags:       repo.StockTradeTags,
		fee:        repo.StockFeeSetting,
		templates:  repo.StockReviewTemplates,
	}
}

// recordBookSource is 记录's picture.
func recordBookSource(repo recordsRepository) stockBookSource {
	return stockBookSource{
		trades:     repo.StockTrades,
		rounds:     repo.StockRounds,
		histories:  repo.StockHistories,
		dayReviews: repo.StockDayReviews,
		tags:       repo.StockTradeTags,
		templates:  repo.StockReviewTemplates,
	}
}

// sectionBookSource is the whole account picture over the workspace the shell
// bound: the 记录 seam carries most of the tables, the 持仓 seam fills the rest,
// and the 账户 seam supplies the positions when only it was passed.
func sectionBookSource(sections Sources) stockBookSource {
	source := stockBookSource{}
	if sections.Records != nil {
		source = recordBookSource(sections.Records)
	}
	if sections.Positions != nil {
		positions := positionBookSource(sections.Positions)
		if source.trades == nil {
			source.trades = positions.trades
		}
		source.positions = positions.positions
		source.dayReviews = positions.dayReviews
		if source.tags == nil {
			source.tags = positions.tags
		}
		if source.fee == nil {
			source.fee = positions.fee
		}
		if source.templates == nil {
			source.templates = positions.templates
		}
	}
	if source.positions == nil && sections.AccountScreen != nil {
		source.positions = sections.AccountScreen.StockPositions
	}
	if source.trades == nil && sections.AccountScreen != nil {
		source.trades = sections.AccountScreen.StockTrades
	}
	return source
}
