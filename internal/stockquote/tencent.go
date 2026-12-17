package stockquote

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"

	"transactions/internal/domain"
)

// TencentFetcher reads A-share quotes from the Tencent quote endpoint
// (qt.gtimg.cn). The response is GBK, split into one v_<market><code>="..."
// segment per stock; fields are separated by '~'.
//
// Quotes are temporary external data: every network, HTTP, decoding or parsing
// failure is an empty result, never an error a page would show.
type TencentFetcher struct {
	// Client overrides the HTTP client (tests point it at an httptest server).
	// A nil client uses a three-second client.
	Client *http.Client
	// BaseURL overrides the endpoint; a trailing slash is allowed.
	BaseURL string
	// SearchBaseURL overrides the name-search endpoint; a trailing slash is
	// allowed. The default is the smartbox host the quote host redirects to.
	SearchBaseURL string
	// KlineBaseURL overrides the daily K-line endpoint; a trailing slash is
	// allowed.
	KlineBaseURL string
	// Now supplies the fallback quote time when field 30 is missing or invalid.
	Now func() time.Time
}

var _ Fetcher = (*TencentFetcher)(nil)
var _ CloseFetcher = (*TencentFetcher)(nil)

const (
	tencentBaseURL = "http://qt.gtimg.cn"
	// tencentSearchBaseURL is the name search's host. The plain-http one answers
	// with a redirect to this, so the client goes straight here.
	tencentSearchBaseURL = "https://smartbox.gtimg.cn"
	tencentKlineBaseURL  = "https://web.ifzq.gtimg.cn"
	quoteTimeout         = 3 * time.Second
	// searchLimit caps one search. A dialog fills one code from the best match;
	// the rest is only kept so a later screen could offer a choice.
	searchLimit = 10
	// Field indexes in the Tencent payload, matching the project.
	fieldName      = 1
	fieldCode      = 2
	fieldLatest    = 3
	fieldPrevClose = 4
	fieldOpen      = 5
	fieldQuoteTime = 30
	// klineLookbackDays covers a long exchange holiday before the wanted day;
	// klinePageSize is how many bars the fetch asks for.
	klineLookbackDays = 15
	klinePageSize     = 20
)

var decimalPattern = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

// NewTencentFetcher returns the production quote source.
func NewTencentFetcher() *TencentFetcher { return &TencentFetcher{} }

// Quotes fetches the requested codes in one request. Unknown or malformed codes
// are dropped before the request; a failed request returns an empty map.
func (f *TencentFetcher) Quotes(ctx context.Context, codes []string) (map[string]domain.StockQuote, error) {
	result := make(map[string]domain.StockQuote)
	requested := make([]string, 0, len(codes))
	query := make([]string, 0, len(codes))
	seen := make(map[string]bool, len(codes))
	for _, raw := range codes {
		code := strings.TrimSpace(raw)
		instrument, ok := domain.InstrumentOf(code)
		if !ok || seen[code] {
			continue
		}
		seen[code] = true
		requested = append(requested, code)
		query = append(query, marketPrefix(instrument)+code)
	}
	if len(query) == 0 {
		return result, nil
	}
	payload, err := f.fetch(ctx, f.baseURL()+"/q="+strings.Join(query, ","))
	if err != nil {
		return result, nil
	}
	parsed := parseTencentQuotes(payload, f.now().Unix())
	for _, code := range requested {
		if quote, ok := parsed[code]; ok {
			result[code] = quote
		}
	}
	return result, nil
}

// Name returns the name in the first quoted segment, or "" when the request or
// the payload gave none.
func (f *TencentFetcher) Name(ctx context.Context, code string) (string, error) {
	code = strings.TrimSpace(code)
	instrument, ok := domain.InstrumentOf(code)
	if !ok {
		return "", nil
	}
	payload, err := f.fetch(ctx, f.baseURL()+"/q="+marketPrefix(instrument)+code)
	if err != nil {
		return "", nil
	}
	fields := allQuoteFields(payload)
	if len(fields) == 0 || len(fields[0]) <= fieldName {
		return "", nil
	}
	return strings.TrimSpace(fields[0][fieldName]), nil
}

// Search asks the name endpoint which stocks match name. The reply ranks them,
// so the first match is the one the source considers closest; names arrive as
// \uXXXX escapes because the endpoint prints them for a script to read.
func (f *TencentFetcher) Search(ctx context.Context, name string) ([]Match, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil
	}
	payload, err := f.fetch(ctx, f.searchBaseURL()+"/s3/?v=2&q="+url.QueryEscape(name)+"&t=all")
	if err != nil {
		return nil, nil
	}
	return parseTencentMatches(payload), nil
}

// CloseOn returns the close on the last trading day on or before date. The
// daily bars are forward-adjusted (前复权), so a split or a dividend between
// that day and today does not read as a gain or a loss. A code, date or
// response the source cannot serve is false, never a page error.
func (f *TencentFetcher) CloseOn(ctx context.Context, code, date string) (DayClose, bool) {
	code = strings.TrimSpace(code)
	instrument, ok := domain.InstrumentOf(code)
	if !ok {
		return DayClose{}, false
	}
	day, ok := domain.ParseDiaryDate(date)
	if !ok || date > f.now().Format(domain.DiaryDateLayout) {
		return DayClose{}, false
	}
	symbol := marketPrefix(instrument) + code
	start := day.AddDate(0, 0, -klineLookbackDays).Format(domain.DiaryDateLayout)
	param := symbol + ",day," + start + "," + date + "," + strconv.Itoa(klinePageSize) + ",qfq"
	target := f.klineBaseURL() + "/appstock/app/fqkline/get?param=" + param
	body, err := f.fetchBody(ctx, target)
	if err != nil {
		return DayClose{}, false
	}
	return parseTencentClose(body, symbol, date)
}

func (f *TencentFetcher) searchBaseURL() string {
	base := strings.TrimSpace(f.SearchBaseURL)
	if base == "" {
		return tencentSearchBaseURL
	}
	return strings.TrimRight(base, "/")
}

func (f *TencentFetcher) klineBaseURL() string {
	base := strings.TrimSpace(f.KlineBaseURL)
	if base == "" {
		return tencentKlineBaseURL
	}
	return strings.TrimRight(base, "/")
}

func (f *TencentFetcher) baseURL() string {
	base := strings.TrimSpace(f.BaseURL)
	if base == "" {
		return tencentBaseURL
	}
	return strings.TrimRight(base, "/")
}

func (f *TencentFetcher) client() *http.Client {
	if f.Client != nil {
		return f.Client
	}
	return &http.Client{Timeout: quoteTimeout}
}

func (f *TencentFetcher) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

// fetch performs one request and decodes the GBK body. Any failure is returned
// to the caller, which turns it into the empty result the interface promises.
func (f *TencentFetcher) fetch(ctx context.Context, target string) (string, error) {
	body, err := f.fetchBody(ctx, target)
	if err != nil {
		return "", err
	}
	text, err := simplifiedchinese.GBK.NewDecoder().Bytes(body)
	if err != nil {
		// A malformed byte should not hide the rest of the payload; fall back to
		// UTF-8 and keep the (possibly garbled) names.
		return string(body), nil
	}
	return string(text), nil
}

// fetchBody performs one request and returns the raw response bytes. The quote
// endpoints are GBK; the K-line endpoint is UTF-8 JSON.
func (f *TencentFetcher) fetchBody(ctx context.Context, target string) ([]byte, error) {
	requestCtx, cancel := context.WithTimeout(ctx, quoteTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
	response, err := f.client().Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("腾讯行情返回 HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	return body, nil
}

type tencentKlinePayload struct {
	Data map[string]struct {
		QfqDay [][]json.RawMessage `json:"qfqday"`
		Day    [][]json.RawMessage `json:"day"`
	} `json:"data"`
}

// parseTencentClose picks the newest bar on or before date out of a K-line
// response. Forward-adjusted rows are preferred; a source that answers with
// raw days still works.
func parseTencentClose(body []byte, symbol, date string) (DayClose, bool) {
	var payload tencentKlinePayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return DayClose{}, false
	}
	item, ok := payload.Data[symbol]
	if !ok {
		return DayClose{}, false
	}
	rows := item.QfqDay
	if len(rows) == 0 {
		rows = item.Day
	}
	best := DayClose{}
	for _, row := range rows {
		if len(row) < 3 {
			continue
		}
		day := rawKlineText(row[0])
		if _, ok := domain.ParseDiaryDate(day); !ok || day > date {
			continue
		}
		price, ok := parseDecimal(rawKlineText(row[2]))
		if !ok || price <= 0 {
			continue
		}
		if best.Date == "" || day > best.Date {
			best = DayClose{Date: day, PriceMilli: domain.PriceYuanToMilli(price)}
		}
	}
	if best.Date == "" {
		return DayClose{}, false
	}
	return best, true
}

// rawKlineText reads one K-line cell, which Tencent sends as a string but may
// send as a bare number.
func rawKlineText(raw json.RawMessage) string {
	text := strings.TrimSpace(string(raw))
	if len(text) > 1 && text[0] == '"' {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return ""
		}
		return strings.TrimSpace(value)
	}
	return text
}

func marketPrefix(instrument domain.Instrument) string {
	switch instrument {
	case domain.InstrumentShanghaiStock, domain.InstrumentShanghaiFund:
		return "sh"
	default:
		return "sz"
	}
}

// allQuoteFields scans every v_xxx="..." segment in a payload. A batch reply is
// several lines; scanning (instead of a regexp) keeps malformed segments from
// swallowing the rest.
func allQuoteFields(payload string) [][]string {
	var result [][]string
	rest := payload
	for {
		start := strings.Index(rest, "v_")
		if start < 0 {
			break
		}
		candidate := rest[start+2:]
		equal := strings.IndexByte(candidate, '=')
		if equal < 0 {
			break
		}
		after := candidate[equal+1:]
		if len(after) == 0 || after[0] != '"' {
			rest = candidate
			continue
		}
		body := after[1:]
		end := strings.IndexByte(body, '"')
		if end < 0 {
			break
		}
		result = append(result, strings.Split(body[:end], "~"))
		rest = body[end+1:]
	}
	return result
}

// parseTencentQuotes parses every valid A-share quote. A stopped stock (latest
// price 0) or an illegal price is silently skipped. A missing open stays 0; a
// missing or invalid quote time falls back to now and leaves QuoteDate empty.
func parseTencentQuotes(payload string, now int64) map[string]domain.StockQuote {
	result := make(map[string]domain.StockQuote)
	for _, parts := range allQuoteFields(payload) {
		if len(parts) <= fieldPrevClose {
			continue
		}
		code := strings.TrimSpace(parts[fieldCode])
		if _, ok := domain.InstrumentOf(code); !ok {
			continue
		}
		latest, ok := parseDecimal(parts[fieldLatest])
		if !ok || latest <= 0 {
			continue
		}
		prevClose, ok := parseDecimal(parts[fieldPrevClose])
		if !ok || prevClose <= 0 {
			continue
		}
		var open float64
		if len(parts) > fieldOpen {
			if value, ok := parseDecimal(parts[fieldOpen]); ok && value > 0 {
				open = value
			}
		}
		quoteTime := now
		quoteDate := ""
		if len(parts) > fieldQuoteTime {
			raw := strings.TrimSpace(parts[fieldQuoteTime])
			if parsed, ok := parseQuoteTime(raw); ok {
				quoteTime = parsed
				if len(raw) == 14 {
					quoteDate = raw[:4] + "-" + raw[4:6] + "-" + raw[6:8]
				}
			}
		}
		result[code] = domain.StockQuote{
			StockCode:   code,
			LatestPrice: domain.PriceYuanToMilli(latest),
			PrevClose:   domain.PriceYuanToMilli(prevClose),
			OpenPrice:   domain.PriceYuanToMilli(open),
			QuoteTime:   quoteTime,
			QuoteDate:   quoteDate,
		}
	}
	return result
}

// parseDecimal accepts only ordinary decimal text: Go's ParseFloat also takes
// hexadecimal floats, which the quote endpoint never sends and which should be
// treated as an invalid price.
func parseDecimal(raw string) (float64, bool) {
	text := strings.TrimSpace(raw)
	if !decimalPattern.MatchString(text) {
		return 0, false
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false
	}
	return value, true
}

// parseTencentMatches parses a smartbox reply into the stocks the app can hold:
//
//	v_hint="sh~600519~\u8d35\u5dde\u8305\u53f0~gzmt~GP-A^sz~000001~..."
//
// One segment per match, best first, fields separated by '~'. A segment whose
// code the app does not trade (a Hong Kong listing, say) is dropped, and so is a
// repeat. "N" is the endpoint's way of saying it found nothing.
func parseTencentMatches(payload string) []Match {
	body, ok := hintBody(payload)
	if !ok || body == "" || body == "N" {
		return nil
	}
	var matches []Match
	seen := make(map[string]bool, 4)
	for _, segment := range strings.Split(body, "^") {
		fields := strings.Split(segment, "~")
		if len(fields) < 3 {
			continue
		}
		code := strings.TrimSpace(fields[1])
		name := strings.TrimSpace(decodeHintText(fields[2]))
		if name == "" || !domain.IsValidStockCode(code) || seen[code] {
			continue
		}
		seen[code] = true
		matches = append(matches, Match{Code: code, Name: name})
		if len(matches) == searchLimit {
			break
		}
	}
	return matches
}

// hintBody is the quoted body of a v_hint reply.
func hintBody(payload string) (string, bool) {
	const marker = `v_hint="`
	start := strings.Index(payload, marker)
	if start < 0 {
		return "", false
	}
	body := payload[start+len(marker):]
	end := strings.IndexByte(body, '"')
	if end < 0 {
		return "", false
	}
	return body[:end], true
}

// decodeHintText expands the \uXXXX escapes the search endpoint prints; every
// other byte is kept as it is, so a name the endpoint sent plainly still reads.
func decodeHintText(raw string) string {
	if !strings.Contains(raw, `\u`) {
		return raw
	}
	var out strings.Builder
	out.Grow(len(raw))
	for i := 0; i < len(raw); {
		if raw[i] == '\\' && i+5 < len(raw) && raw[i+1] == 'u' {
			if value, err := strconv.ParseUint(raw[i+2:i+6], 16, 32); err == nil {
				out.WriteRune(rune(value))
				i += 6
				continue
			}
		}
		out.WriteByte(raw[i])
		i++
	}
	return out.String()
}

// parseQuoteTime parses YYYYMMDDHHMMSS. The implementation read the
// timestamp as UTC (NaiveDateTime::and_utc), and the quote time is only used as
// "when this snapshot was taken", so the same interpretation is kept.
func parseQuoteTime(raw string) (int64, bool) {
	if len(raw) != 14 {
		return 0, false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, false
		}
	}
	value, err := time.Parse("20060102150405", raw)
	if err != nil {
		return 0, false
	}
	return value.Unix(), true
}
