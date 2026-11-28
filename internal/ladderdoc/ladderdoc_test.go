package ladderdoc

import (
	"os"
	"strings"
	"testing"

	"transactions/internal/domain"
)

func fixture() domain.StockLimitLadder {
	pct := func(v float64) *float64 { return &v }
	count := func(v int) *int { return &v }
	price := func(v int64) *int64 { return &v }
	return domain.StockLimitLadder{
		Date: "2026-11-28", PreviousDate: "2026-11-27",
		Status: domain.StockLimitOK, FetchedAt: 1_764_300_000,
		Metrics: domain.StockLimitMetrics{
			LimitCount: 45, PreviousCount: count(40), MaxLevel: count(5),
			PromotedCount: count(12), Rate: pct(30), BrokenCount: count(8),
		},
		Rungs: []domain.StockLimitRung{
			{Level: 5, Rate: pct(60), Entries: []domain.StockLimitEntry{
				{StockCode: "600519", StockName: "贵州茅台", PriceMilli: 1_680_000, FirstSeal: 93500, Industry: "白酒", OpenPct: pct(1.2)},
				{StockCode: "000001", StockName: "平安银行", PriceMilli: 12_340, FirstSeal: 94100, Industry: "银行", BrokenCount: 2},
			}, Broken: []domain.StockLimitBrokenEntry{
				{StockLimitEntry: domain.StockLimitEntry{StockCode: "300750", StockName: "宁德时代", Industry: "电池"}, TodayPct: pct(-3.4), TodayPrice: price(18_200)},
			}},
			{Level: 3, Rate: pct(50), Entries: []domain.StockLimitEntry{
				{StockCode: "002594", StockName: "比亚迪", PriceMilli: 25_600, FirstSeal: 93000, Industry: "汽车"},
			}},
			{Level: 1, Entries: []domain.StockLimitEntry{
				{StockCode: "601318", StockName: "中国平安", PriceMilli: 5_600, FirstSeal: 92500, Industry: "保险"},
			}},
		},
	}
}

// TestHTMLMatchesTheOldExportedPage pins the exported HTML byte for byte: the
// document model moved, the browser-visible page did not.
func TestHTMLMatchesTheOldExportedPage(t *testing.T) {
	want, err := os.ReadFile("testdata/ladder.golden.html")
	if err != nil {
		t.Fatal(err)
	}
	if got := Build(fixture()).HTML(); got != string(want) {
		t.Fatalf("HTML changed (%d bytes, want %d)", len(got), len(want))
	}
}

func TestSummaryReadsTheSameNumbers(t *testing.T) {
	doc := Build(fixture())
	if doc.Summary.Limit != "45" || doc.Summary.MaxLevel != "5 板" ||
		doc.Summary.TopName != "贵州茅台" || doc.Summary.Rate != "30%" ||
		doc.Summary.Promoted != "12/40" || doc.Summary.Broken != "8" {
		t.Fatalf("summary = %+v", doc.Summary)
	}
	if len(doc.Boards) == 0 || len(doc.Rungs) != 3 || doc.Rungs[0].Level != 5 {
		t.Fatalf("boards/rungs = %+v / %+v", doc.Boards, doc.Rungs)
	}
	if doc.Rungs[0].Rows[1].Name != "平安银行" || doc.Rungs[0].Rows[1].Broken {
		t.Fatalf("row = %+v", doc.Rungs[0].Rows[1])
	}
}

func TestEmptyCopyAndStatus(t *testing.T) {
	ladder := domain.StockLimitLadder{Status: domain.StockLimitOffday}
	if doc := Build(ladder); doc.StatusText != "周末休市 · 没有当天的涨停数据" {
		t.Fatalf("status = %q", doc.StatusText)
	}
	title, _ := EmptyCopy(ladder)
	if title != "周末休市" {
		t.Fatalf("empty title = %q", title)
	}
}

func TestHTMLWithoutAPreviousDayShowsTheHint(t *testing.T) {
	ladder := fixture()
	ladder.PreviousDate = ""
	if !strings.Contains(Build(ladder).HTML(), "缺少前一交易日数据") {
		t.Fatal("the export lost its missing-previous-day hint")
	}
}
