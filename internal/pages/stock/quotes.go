package stock

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/ui"

	"transactions/internal/domain"
	"transactions/internal/stockquote"
)

// quoteRequest is one keyed basket fetch; the key carries the account, the
// sorted codes and the section's invalidation revision.
type quoteRequest struct {
	Key   string
	Codes string
}

// quoteResult is a fetch's answer: whatever the source resolved, and whether it
// failed. A failed fetch keeps the page on cost; it is not a page error.
type quoteResult struct {
	Quotes map[string]domain.StockQuote
	Failed bool
}

// quoteFeed is the 股票 section's market data: one basket for the active
// account (the union of the codes the 账户, 持仓 and 记录 screens show), one
// keyed fetch, one cache and one failure state. The section ensures the basket
// before it paints the screens; a screen asks for a code.
type quoteFeed struct {
	fetcher     stockquote.Fetcher
	effect      *ui.EffectState[quoteResult, quoteRequest]
	key         string
	revision    int
	quotes      map[string]domain.StockQuote
	fetchFailed bool
}

// newQuoteFeed returns the section's feed over fetcher. A nil fetcher is valid:
// no quotes are fetched and every lookup misses, as before.
func newQuoteFeed(fetcher stockquote.Fetcher) *quoteFeed {
	feed := &quoteFeed{fetcher: fetcher, quotes: map[string]domain.StockQuote{}}
	feed.effect = ui.NewEffectKeyed(func(ctx context.Context, request quoteRequest) (quoteResult, error) {
		result := quoteResult{Quotes: map[string]domain.StockQuote{}}
		if feed.fetcher == nil {
			return result, nil
		}
		codes := strings.Split(request.Codes, ",")
		if len(codes) == 0 || (len(codes) == 1 && codes[0] == "") {
			return result, nil
		}
		quotes, err := feed.fetcher.Quotes(ctx, codes)
		if quotes != nil {
			result.Quotes = quotes
		}
		result.Failed = err != nil
		return result, nil
	}).Sequential()
	return feed
}

// ensure declares the active account's basket when it changed and takes the
// previous fetch's result. The section calls it once per paint, before the
// screens read Quotes.
func (f *quoteFeed) ensure(c ui.C, accountID string, codes []string) {
	sort.Strings(codes)
	unique := codes[:0]
	for _, code := range codes {
		if len(unique) == 0 || unique[len(unique)-1] != code {
			unique = append(unique, code)
		}
	}
	codes = unique
	if len(codes) == 0 {
		f.key = ""
		f.quotes = map[string]domain.StockQuote{}
		f.fetchFailed = false
		return
	}
	key := accountID + "|" + strings.Join(codes, ",") + "|" + strconv.Itoa(f.revision)
	if key == f.key {
		return
	}
	ui.Effect(c, f.effect, quoteRequest{Key: key, Codes: strings.Join(codes, ",")})
	if result, _, ok := f.effect.Take(); ok {
		f.key = key
		f.quotes = result.Quotes
		if f.quotes == nil {
			f.quotes = map[string]domain.StockQuote{}
		}
		f.fetchFailed = result.Failed
	}
}

// invalidate makes the next ensure fetch again with the same basket, after a
// section reload or a write that can move the prices.
func (f *quoteFeed) invalidate() { f.revision++ }

// quote is the cached latest quote for a code, or false when the basket did not
// resolve it.
func (f *quoteFeed) quote(code string) (domain.StockQuote, bool) {
	quote, ok := f.quotes[code]
	return quote, ok
}

// failed says the last completed fetch failed.
func (f *quoteFeed) failed() bool { return f.fetchFailed }

// available says a quote source is wired.
func (f *quoteFeed) available() bool { return f.fetcher != nil }

// closeOn reads the daily close the gain-start dialog anchors on. A source
// that does not implement CloseFetcher simply has no history.
func (f *quoteFeed) closeOn(ctx context.Context, code, date string) (stockquote.DayClose, bool) {
	closer, ok := f.fetcher.(stockquote.CloseFetcher)
	if !ok {
		return stockquote.DayClose{}, false
	}
	return closer.CloseOn(ctx, code, date)
}

// name looks up a stock's display name; a nil source answers empty.
func (f *quoteFeed) name(ctx context.Context, code string) (string, error) {
	if f.fetcher == nil {
		return "", nil
	}
	return f.fetcher.Name(ctx, code)
}

// search asks the source which stocks a typed name names; a nil source answers
// none.
func (f *quoteFeed) search(ctx context.Context, name string) ([]stockquote.Match, error) {
	if f.fetcher == nil {
		return nil, nil
	}
	return f.fetcher.Search(ctx, name)
}

// nameSearchResult is one search's answer. Failed keeps the page quiet: a source
// that could not answer leaves the code as it was instead of reporting an error.
type nameSearchResult struct {
	Matches []stockquote.Match
	Failed  bool
}

// newNameSearchEffect returns the effect that resolves a typed name to stocks,
// the other direction of name(). Each spelling is its own key, so an answer for
// a name the person has already changed is dropped.
func (f *quoteFeed) newNameSearchEffect() *ui.EffectState[nameSearchResult, string] {
	return ui.NewEffectKeyed(func(ctx context.Context, name string) (nameSearchResult, error) {
		matches, err := f.search(ctx, name)
		return nameSearchResult{Matches: matches, Failed: err != nil}, nil
	})
}

// stockNameQuery says text reads as a stock name worth searching: at least two
// characters, because one character names many stocks, and something other than
// digits, which belong in the code field.
func stockNameQuery(text string) bool {
	if utf8.RuneCountInString(text) < 2 {
		return false
	}
	for _, r := range text {
		if r < '0' || r > '9' {
			return true
		}
	}
	return false
}

// heldPositions are the positions a list still holds: shares, or an open round
// that has left zero shares.
func heldPositions(positions []domain.StockPosition, tradesByCode map[string][]domain.StockTrade) []domain.StockPosition {
	held := make([]domain.StockPosition, 0, len(positions))
	for _, position := range positions {
		if position.Quantity > 0 || domain.HasOpenRound(tradesByCode[position.StockCode]) {
			held = append(held, position)
		}
	}
	return held
}

// heldQuoteCodes are the stocks those positions need prices for.
func heldQuoteCodes(positions []domain.StockPosition, tradesByCode map[string][]domain.StockTrade) []string {
	held := heldPositions(positions, tradesByCode)
	codes := make([]string, 0, len(held))
	for _, position := range held {
		codes = append(codes, position.StockCode)
	}
	return codes
}
