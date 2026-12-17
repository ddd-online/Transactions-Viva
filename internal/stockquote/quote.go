// Package stockquote fetches live quotes and stock names. The page depends on
// Fetcher; the concrete Tencent client lives in this package and is wired by the
// shell. A nil fetcher is valid: quotes are simply absent.
package stockquote

import (
	"context"

	"transactions/internal/domain"
)

// Match is one stock a name search resolved: the code the workspace stores and
// the name the source prints for it.
type Match struct {
	Code string
	Name string
}

// Fetcher is the quote source. Quotes returns only the codes it could resolve;
// a network failure is an empty map, not a page error. Name returns an empty
// string when the name is unknown or the request failed. Search resolves a
// typed name (or part of one) to the stocks the source knows, best match first;
// nothing found is no matches, never an error.
type Fetcher interface {
	Quotes(ctx context.Context, codes []string) (map[string]domain.StockQuote, error)
	Name(ctx context.Context, code string) (string, error)
	Search(ctx context.Context, name string) ([]Match, error)
}

// DayClose is one stock's closing price on one local trading day.
type DayClose struct {
	Date       string
	PriceMilli int64
}

// CloseFetcher is the optional history capability: the close on the last
// trading day on or before a local date. A source that cannot answer, or has no
// bar on or before the date, returns false the way Quotes returns an empty map.
type CloseFetcher interface {
	CloseOn(ctx context.Context, code, date string) (DayClose, bool)
}
