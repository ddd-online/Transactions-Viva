package stock

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/domain"
	"transactions/internal/stockquote"
)

// countingQuotes is a Fetcher that counts basket fetches.
type countingQuotes struct {
	calls  atomic.Int64
	mu     sync.Mutex
	last   []string
	quotes map[string]domain.StockQuote
	fail   bool
}

func (c *countingQuotes) Quotes(_ context.Context, codes []string) (map[string]domain.StockQuote, error) {
	c.calls.Add(1)
	c.mu.Lock()
	c.last = append([]string(nil), codes...)
	c.mu.Unlock()
	if c.fail {
		return nil, errors.New("行情不可用")
	}
	return c.quotes, nil
}

func (c *countingQuotes) lastRequest() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.last...)
}

func (c *countingQuotes) Name(context.Context, string) (string, error) { return "", nil }

func (c *countingQuotes) Search(context.Context, string) ([]stockquote.Match, error) {
	return nil, nil
}

// feedDriver drives a page that only ensures the feed for the account and codes
// the closures return. One driver per test: an EffectState belongs to one page.
func feedDriver(t *testing.T, feed *quoteFeed, account func() string, codes func() []string) *app.Driver {
	t.Helper()
	view := func() { feed.ensure(account(), codes()) }
	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: view, Theme: &theme})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 400, Height: 200}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	return driver
}

// settleFeed paints and advances until done, so a background fetch and the take
// that reads it are both given a frame.
func settleFeed(t *testing.T, driver *app.Driver, done func() bool) {
	t.Helper()
	for i := 0; i < 100 && !done(); i++ {
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if err := driver.Advance(10 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	if !done() {
		t.Fatal("the quote feed did not settle")
	}
}

func TestQuoteFeedFetchesTheBasketOnce(t *testing.T) {
	fetcher := &countingQuotes{quotes: map[string]domain.StockQuote{
		"600519": {LatestPrice: 1234},
	}}
	feed := newQuoteFeed(fetcher)
	driver := feedDriver(t, feed,
		func() string { return "acc" },
		func() []string { return []string{"600519", "000001"} })
	settleFeed(t, driver, func() bool { _, ok := feed.quote("600519"); return ok })

	if fetcher.calls.Load() != 1 {
		t.Fatalf("basket fetches = %d, want 1", fetcher.calls.Load())
	}
	quote, ok := feed.quote("600519")
	if !ok || quote.LatestPrice != 1234 {
		t.Fatalf("quote = %+v, %v", quote, ok)
	}
	if _, ok := feed.quote("000001"); ok {
		t.Fatal("an unresolved code reported a quote")
	}
}

func TestQuoteFeedRefetchesAfterInvalidationOrAccountSwitch(t *testing.T) {
	fetcher := &countingQuotes{quotes: map[string]domain.StockQuote{
		"600519": {LatestPrice: 1234},
	}}
	feed := newQuoteFeed(fetcher)
	account, codes := "acc", []string{"600519"}
	driver := feedDriver(t, feed, func() string { return account }, func() []string { return codes })
	settleFeed(t, driver, func() bool { return fetcher.calls.Load() >= 1 })
	if fetcher.calls.Load() != 1 {
		t.Fatalf("fetches = %d, want 1", fetcher.calls.Load())
	}

	feed.invalidate()
	settleFeed(t, driver, func() bool { return fetcher.calls.Load() >= 2 })
	if fetcher.calls.Load() != 2 {
		t.Fatalf("fetches after invalidate = %d, want 2", fetcher.calls.Load())
	}

	account = "other"
	settleFeed(t, driver, func() bool { return fetcher.calls.Load() >= 3 })
	if fetcher.calls.Load() != 3 {
		t.Fatalf("fetches after account switch = %d, want 3", fetcher.calls.Load())
	}
}

func TestQuoteFeedKeepsCostWhenTheFetchFails(t *testing.T) {
	fetcher := &countingQuotes{fail: true}
	feed := newQuoteFeed(fetcher)
	driver := feedDriver(t, feed,
		func() string { return "acc" },
		func() []string { return []string{"600519"} })
	settleFeed(t, driver, feed.failed)
	if !feed.failed() {
		t.Fatal("a failed fetch did not mark the feed")
	}
	if _, ok := feed.quote("600519"); ok {
		t.Fatal("a failed fetch kept a quote")
	}
}

func TestQuoteFeedFetchesAUniqueBasket(t *testing.T) {
	fetcher := &countingQuotes{quotes: map[string]domain.StockQuote{
		"600519": {LatestPrice: 1234},
		"000001": {LatestPrice: 1000},
	}}
	feed := newQuoteFeed(fetcher)
	driver := feedDriver(t, feed,
		func() string { return "acc" },
		func() []string { return []string{"600519", "000001", "600519"} })
	settleFeed(t, driver, func() bool { _, ok := feed.quote("600519"); return ok })

	if got := fetcher.lastRequest(); !slices.Equal(got, []string{"000001", "600519"}) {
		t.Fatalf("basket = %v, want each code once", got)
	}
	if fetcher.calls.Load() != 1 {
		t.Fatalf("fetches = %d, want 1", fetcher.calls.Load())
	}
}

func TestSectionBasketUnitesTheThreeScreens(t *testing.T) {
	m := New(nil)
	m.positions.positions = []domain.StockPosition{{StockCode: "600519", Quantity: 100}}
	m.records.histories = []domain.StockHistoryItem{{
		History: domain.StockTradeHistory{StockCode: "000001"},
	}}
	codes := m.quoteCodes()
	if !slices.Contains(codes, "600519") || !slices.Contains(codes, "000001") {
		t.Fatalf("section basket = %v", codes)
	}
}

func TestAccountOverviewCountsQuoteLessPositions(t *testing.T) {
	feed := newQuoteFeed(nil)
	p := newAccountPanel(newAccountStore(), feed)
	p.summary = domain.StockAccountSummary{Principal: 100000, AvailableCash: 100000}
	p.positions = []domain.StockPosition{{
		StockCode: "600519", Quantity: 100, TotalCostCents: 50000,
	}}
	if got := p.overview().QuoteFailedCount; got != 1 {
		t.Fatalf("quote-less positions = %d, want 1", got)
	}
	feed.quotes["600519"] = domain.StockQuote{LatestPrice: 1000}
	if got := p.overview().QuoteFailedCount; got != 0 {
		t.Fatalf("quote-less positions with a quote = %d, want 0", got)
	}
}

// TestStockNameQueryKeepsCodesOutOfTheSearch: a name worth searching has at
// least two characters and is not a code, which belongs in the code field.
func TestStockNameQueryKeepsCodesOutOfTheSearch(t *testing.T) {
	for _, test := range []struct {
		text string
		want bool
	}{
		{text: "茅台", want: true},
		{text: "贵州茅台", want: true},
		{text: "茅", want: false},
		{text: "", want: false},
		{text: "600519", want: false},
	} {
		if got := stockNameQuery(test.text); got != test.want {
			t.Fatalf("stockNameQuery(%q) = %v, want %v", test.text, got, test.want)
		}
	}
}
