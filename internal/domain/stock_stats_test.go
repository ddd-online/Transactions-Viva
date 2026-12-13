package domain

import (
	"testing"
	"time"
)

func TestStockStatisticsMetrics(t *testing.T) {
	point := StockStatisticsPoint{
		TotalPnl:       1_234,
		WinRate:        66.67,
		AvgWin:         500,
		AvgLoss:        200,
		PnlRatio:       floatPtr(2.5),
		Expectancy:     300,
		MaxDrawdownPct: 12.34,
	}
	if got := MetricValue(MetricAvgLoss, point); got != -200 {
		t.Fatalf("avg loss curve = %v", got)
	}
	if got := MetricValue(MetricTotalPnl, point); got != 1_234 {
		t.Fatalf("total pnl = %v", got)
	}
	if got := MetricLabelIn(MetricTotalPnl, StockStatisticsGrouped); got != "分组盈亏" {
		t.Fatalf("grouped label = %q", got)
	}
	if got := MetricLabelIn(MetricTotalPnl, StockStatisticsCumulative); got != "累计盈亏" {
		t.Fatalf("cumulative label = %q", got)
	}
	if got := MetricKind(MetricPnlRatio); got != ChartValueRatio {
		t.Fatalf("ratio kind = %q", got)
	}
	if bounds := MetricYBounds(MetricWinRate, []float64{10, 20}); bounds == nil || *bounds != [2]float64{0, 100} {
		t.Fatalf("win-rate bounds = %v", bounds)
	}
	if bounds := MetricYBounds(MetricWinRate, []float64{-10, 20}); bounds == nil || *bounds != [2]float64{-100, 100} {
		t.Fatalf("negative win-rate bounds = %v", bounds)
	}
	if !MetricHasReference(MetricExpectancy) {
		t.Fatal("expectancy should have a zero reference")
	}
	if got := PointSpanLabel(StockStatisticsGrouped, 10, 5); got != "第6-10笔" {
		t.Fatalf("span label = %q", got)
	}
	if got := PointSpanLabel(StockStatisticsCumulative, 10, 10); got != "第10笔" {
		t.Fatalf("span label = %q", got)
	}
}

// TestWeeklyTradeCountsFillsQuietWeeks: the weekly curve is a calendar, not a
// list of active weeks. A trade on Sunday belongs to the week that opened the
// previous Monday, and a week with no trade stays in the series as zero.
func TestWeeklyTradeCountsFillsQuietWeeks(t *testing.T) {
	day := func(month time.Month, date, hour int) int64 {
		return time.Date(2026, month, date, hour, 0, 0, 0, time.Local).Unix()
	}
	trades := []StockTrade{
		{TradeTime: day(time.March, 2, 9), Shares: 100},   // Monday, week 1
		{TradeTime: day(time.March, 8, 15), Shares: 100},  // Sunday, still week 1
		{TradeTime: day(time.March, 9, 10), Shares: 100},  // Monday, week 2
		{TradeTime: day(time.March, 9, 11), Shares: 0},    // a 0-lot marker, not a trade
		{TradeTime: day(time.March, 30, 10), Shares: 100}, // two quiet weeks between
	}
	weeks := WeeklyTradeCounts(trades)
	want := []StockTradeWeek{
		{Start: "2026-03-02", Count: 2},
		{Start: "2026-03-09", Count: 1},
		{Start: "2026-03-16", Count: 0},
		{Start: "2026-03-23", Count: 0},
		{Start: "2026-03-30", Count: 1},
	}
	if len(weeks) != len(want) {
		t.Fatalf("weeks = %+v, want %+v", weeks, want)
	}
	for index := range want {
		if weeks[index] != want[index] {
			t.Fatalf("week %d = %+v, want %+v", index, weeks[index], want[index])
		}
	}
	if weeks := WeeklyTradeCounts(nil); weeks != nil {
		t.Fatalf("no trades = %+v, want nil", weeks)
	}
	if weeks := WeeklyTradeCounts([]StockTrade{{TradeTime: day(time.March, 2, 9), Shares: 0}}); weeks != nil {
		t.Fatalf("0-lot markers = %+v, want nil", weeks)
	}
}

func TestKellyPercent(t *testing.T) {
	ratio := 2.0
	value := KellyPercent(10, 6, &ratio)
	if value == nil || *value != 40 {
		t.Fatalf("kelly = %v", value)
	}
	if value := KellyPercent(10, 6, nil); value != nil {
		t.Fatalf("kelly without ratio = %v", value)
	}
	if value := KellyPercent(0, 0, &ratio); value != nil {
		t.Fatalf("kelly without samples = %v", value)
	}
}

func floatPtr(value float64) *float64 { return &value }

func intPtr(value int) *int { return &value }
