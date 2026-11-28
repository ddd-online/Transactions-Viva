// Package ladderdoc turns a 连板天梯 into the document both the page and the
// exported HTML read: the summary numbers, the status sentences, the boards,
// the rungs and each card's texts and tones. It is pure Go: no window, no file
// writing.
package ladderdoc

import (
	"strconv"
	"time"

	"transactions/internal/domain"
)

// Document is one day's ladder, read the same way by the page and the export.
type Document struct {
	Ladder          domain.StockLimitLadder
	Freshness       Freshness
	StatusText      string // the page's long sentence
	StatusShort     string // the exported page's short sentence
	Summary         Summary
	Boards          []Board
	Rungs           []Rung
	PreviousMissing bool
}

// Freshness is the one switch both renderers and the footer read: the page and
// the export word it differently, but they agree on which state it is.
type Freshness int

const (
	FreshFinal Freshness = iota
	FreshTemporary
	FreshStale
	FreshCache
)

// Summary is the four readings at the top: the settled strings, not the raw
// pointers, so both renderers print the same numbers.
type Summary struct {
	Limit    string
	Previous string
	MaxLevel string
	TopName  string
	Rate     string
	Promoted string
	Broken   string
}

// Board is one 板块 reading.
type Board struct {
	Name  string
	Count int
}

// Rung is one level of the ladder.
type Rung struct {
	Level       int
	Count       int
	Top         bool
	RateLabel   string // "晋级 60%"; empty at the first board or without a rate
	BrokenCount int
	Rows        []Row
}

// RateText is what the page's rung header shows: 首板, a promotion rate, or a
// dash.
func (r Rung) RateText() string {
	if r.Level == 1 {
		return "首板"
	}
	if r.RateLabel == "" {
		return "—"
	}
	return r.RateLabel
}

// Row is one stock card: its texts and the tags both renderers paint.
type Row struct {
	Name        string
	Code        string
	Price       string
	Seal        string
	Board       string
	Broken      bool
	OneWord     bool
	BrokenCount int
	OpenPct     *float64
	TodayPct    *float64
}

// TagKind names a tag's meaning; both renderers ask Style for its class, tone
// and typeface.
type TagKind int

const (
	TagWord TagKind = iota
	TagHot
	TagOff
	TagOpenUp
	TagOpenDown
	TagOpenFlat
	TagCloseUp
	TagCloseDown
	TagCloseFlat
)

// Tag is one painted tag.
type Tag struct {
	Text string
	Kind TagKind
}

// TagTone is the shared semantic color: the page maps it to theme colors, the
// HTML to CSS variables.
type TagTone int

const (
	ToneWord TagTone = iota
	ToneHot
	ToneOff
	ToneUp
	ToneDown
	ToneFlat
)

// TagStyle is one tag's presentation, read by both renderers.
type TagStyle struct {
	Class string
	Tone  TagTone
	Mono  bool
}

// Style is the one place a tag's kind becomes a class and a tone.
func (k TagKind) Style() TagStyle {
	switch k {
	case TagWord:
		return TagStyle{Class: "word", Tone: ToneWord}
	case TagHot:
		return TagStyle{Class: "hot", Tone: ToneHot}
	case TagOff:
		return TagStyle{Class: "off", Tone: ToneOff}
	case TagOpenUp, TagCloseUp:
		return TagStyle{Class: "up", Tone: ToneUp, Mono: true}
	case TagOpenDown, TagCloseDown:
		return TagStyle{Class: "down", Tone: ToneDown, Mono: true}
	}
	return TagStyle{Class: "flat", Tone: ToneFlat, Mono: true}
}

// Tags are the card's tags, in the order both renderers paint them.
func (r Row) Tags() []Tag {
	var tags []Tag
	if r.OneWord {
		tags = append(tags, Tag{Text: "一字", Kind: TagWord})
	}
	if !r.Broken && r.BrokenCount > 0 {
		tags = append(tags, Tag{Text: "炸 " + strconv.Itoa(r.BrokenCount), Kind: TagHot})
	}
	if r.Broken {
		tags = append(tags, Tag{Text: "断", Kind: TagOff})
	}
	if r.OpenPct != nil {
		tags = append(tags, Tag{Text: "开 " + pctText(*r.OpenPct), Kind: pctKind(*r.OpenPct, TagOpenUp, TagOpenDown, TagOpenFlat)})
	}
	if r.Broken && r.TodayPct != nil {
		tags = append(tags, Tag{Text: "收 " + pctText(*r.TodayPct), Kind: pctKind(*r.TodayPct, TagCloseUp, TagCloseDown, TagCloseFlat)})
	}
	return tags
}

func pctKind(value float64, up, down, flat TagKind) TagKind {
	switch {
	case value > 0:
		return up
	case value < 0:
		return down
	}
	return flat
}

// Build reads one ladder into the shared document.
func Build(ladder domain.StockLimitLadder) Document {
	freshness := FreshFinal
	switch {
	case ladder.Temporary:
		freshness = FreshTemporary
	case ladder.Stale:
		freshness = FreshStale
	case ladder.FromCache:
		freshness = FreshCache
	}
	doc := Document{
		Ladder:          ladder,
		Freshness:       freshness,
		StatusText:      statusText(ladder, freshness),
		StatusShort:     statusShort(freshness),
		Summary:         summary(ladder),
		Boards:          boards(ladder),
		Rungs:           rungs(ladder),
		PreviousMissing: ladder.PreviousDate == "",
	}
	return doc
}

// Rung returns the rung at a level; the page keeps its own rung order.
func (d Document) Rung(level int) (Rung, bool) {
	for _, rung := range d.Rungs {
		if rung.Level == level {
			return rung, true
		}
	}
	return Rung{}, false
}

func statusText(ladder domain.StockLimitLadder, freshness Freshness) string {
	switch {
	case ladder.Status == domain.StockLimitOffday:
		return "周末休市 · 没有当天的涨停数据"
	case ladder.Status == domain.StockLimitPreopen:
		return "开盘前 · 09:30 后才有当天数据"
	case freshness == FreshTemporary:
		return "盘中临时数据 · 15:00 收盘后写入本地"
	case freshness == FreshStale:
		return "刷新失败，显示 " + fetchedText(ladder.FetchedAt) + " 的本地缓存"
	case freshness == FreshCache:
		return fetchedText(ladder.FetchedAt) + " 抓取 · 本地缓存"
	case ladder.Status == domain.StockLimitUnavailable:
		return "数据源未收录这一天，本地也没有缓存"
	}
	return fetchedText(ladder.FetchedAt) + " 抓取 · 已写入本地"
}

func statusShort(freshness Freshness) string {
	switch freshness {
	case FreshTemporary:
		return "盘中快照"
	case FreshStale:
		return "刷新失败 · 本地缓存"
	case FreshCache:
		return "本地缓存"
	}
	return "收盘后定稿"
}

func summary(ladder domain.StockLimitLadder) Summary {
	metrics := ladder.Metrics
	out := Summary{
		Limit:    strconv.Itoa(metrics.LimitCount),
		Previous: "昨 —",
		MaxLevel: "—",
		Rate:     "—",
		Promoted: "—",
		Broken:   "—",
	}
	if metrics.PreviousCount != nil {
		out.Previous = "昨 " + strconv.Itoa(*metrics.PreviousCount)
	}
	if metrics.MaxLevel != nil {
		out.MaxLevel = strconv.Itoa(*metrics.MaxLevel) + " 板"
		for _, rung := range ladder.Rungs {
			if rung.Level == *metrics.MaxLevel && len(rung.Entries) > 0 {
				out.TopName = rung.Entries[0].StockName
				break
			}
		}
	}
	if metrics.Rate != nil {
		out.Rate = strconv.FormatFloat(*metrics.Rate, 'f', 0, 64) + "%"
	}
	if metrics.PromotedCount != nil && metrics.PreviousCount != nil {
		out.Promoted = strconv.Itoa(*metrics.PromotedCount) + "/" + strconv.Itoa(*metrics.PreviousCount)
	}
	if metrics.BrokenCount != nil {
		out.Broken = strconv.Itoa(*metrics.BrokenCount)
	}
	return out
}

func boards(ladder domain.StockLimitLadder) []Board {
	var entries []domain.StockLimitEntry
	for _, rung := range ladder.Rungs {
		entries = append(entries, rung.Entries...)
	}
	counts := domain.BoardCounts(entries)
	out := make([]Board, 0, len(counts))
	for _, count := range counts {
		out = append(out, Board{Name: count.Board, Count: count.Count})
	}
	return out
}

func rungs(ladder domain.StockLimitLadder) []Rung {
	sorted := append([]domain.StockLimitRung(nil), ladder.Rungs...)
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j].Level > sorted[i].Level {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	out := make([]Rung, 0, len(sorted))
	for _, rung := range sorted {
		info := Rung{
			Level:       rung.Level,
			Count:       len(rung.Entries),
			BrokenCount: len(rung.Broken),
		}
		if ladder.Metrics.MaxLevel != nil && rung.Level == *ladder.Metrics.MaxLevel {
			info.Top = true
		}
		if rung.Level > 1 && rung.Rate != nil {
			info.RateLabel = "晋级 " + strconv.FormatFloat(*rung.Rate, 'f', 0, 64) + "%"
		}
		for _, row := range domain.LadderRows(rung) {
			info.Rows = append(info.Rows, rowOf(row))
		}
		out = append(out, info)
	}
	return out
}

func rowOf(row domain.LadderRow) Row {
	broken := row.Broken != nil
	info := Row{
		Name:        row.Entry.StockName,
		Code:        row.Entry.StockCode,
		Price:       priceOf(row),
		Seal:        domain.LadderSealTime(row.Entry.FirstSeal),
		Board:       domain.BoardOf(row.Entry),
		Broken:      broken,
		OneWord:     !broken && domain.IsOneWordBoard(row.Entry),
		BrokenCount: row.Entry.BrokenCount,
		OpenPct:     row.Entry.OpenPct,
	}
	if broken {
		info.Seal = "昨" + info.Seal
		if row.Broken.TodayPct != nil {
			info.TodayPct = row.Broken.TodayPct
		}
	}
	return info
}

func priceOf(row domain.LadderRow) string {
	milli := row.Entry.PriceMilli
	if row.Broken != nil {
		if row.Broken.TodayPrice == nil {
			return ""
		}
		milli = *row.Broken.TodayPrice
	}
	if milli <= 0 {
		return ""
	}
	return domain.MilliToYuan(milli)
}

// pctText is the signed two-decimal percentage both renderers print.
func pctText(value float64) string {
	text := strconv.FormatFloat(value, 'f', 2, 64) + "%"
	if value > 0 {
		return "+" + text
	}
	return text
}

func fetchedText(seconds int64) string {
	if seconds <= 0 {
		return "—"
	}
	return time.Unix(seconds, 0).Format("15:04")
}

// weekday is the Chinese weekday for a date, or empty when it cannot be read.
func weekday(date string) string {
	day, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return ""
	}
	return [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[day.Weekday()]
}

// EmptyCopy is the empty state's title and description.
func EmptyCopy(ladder domain.StockLimitLadder) (string, string) {
	if ladder.Status == domain.StockLimitOffday {
		return "周末休市", "A 股周末不开盘，没有当天的涨停数据；左右箭头可以翻到最近的交易日。"
	}
	if ladder.Status == domain.StockLimitUnavailable {
		return "数据源没有收录这一天", "数据源只保留最近一个多月；更早的日期要当时已经存到本地。"
	}
	if ladder.Status == domain.StockLimitPreopen {
		return "还没开盘", "09:30 开盘后才有当天的涨停数据；现在可以先看前一交易日。"
	}
	if ladder.Temporary {
		return "今天还没有涨停数据", "刚开盘或盘中还没有涨停股，刷新看看。"
	}
	return "这一天没有涨停", "非交易日，或当天确实没有涨停股。"
}
