package stock

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	viva "github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/chartanim"
	"transactions/internal/components/datepicker"
	"transactions/internal/components/emptystate"
	"transactions/internal/components/layout"
	"transactions/internal/components/pagination"
	"transactions/internal/components/selectbox"
	"transactions/internal/components/semantic"
	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
)

// statisticsView is the statistics pane's data view: the summary cards and the
// curve, or the per-settlement table. The merged 记录 screen's 统计 and 明细
// panes choose one of them.
type statisticsView uint8

const (
	statisticsSummary statisticsView = iota
	statisticsDetail
)

// statisticsRange is how the settlements are narrowed in time.
type statisticsRange uint8

const (
	statisticsRangeAll statisticsRange = iota
	statisticsRangeTime
	statisticsRangeRecent
)

var (
	statisticsRangeLabels    = [...]string{"全部", "按时间", "最近 N 笔"}
	statisticsRangeValues    = [...]statisticsRange{statisticsRangeAll, statisticsRangeTime, statisticsRangeRecent}
	statisticsStrategyValues = [...]domain.StockStatisticsStrategy{
		domain.StockStatisticsCumulative, domain.StockStatisticsGrouped,
	}
)

// metricTradeCount is the curve's eighth reading: 成交笔数 per calendar week. It
// stays in the page instead of joining domain.StockMetrics because it reads the
// weekly buckets, not a settlement point; domain.MetricValue has no point to
// take it from.
const metricTradeCount domain.StockMetric = "trade_count"

// statisticsMetricValues is the switch's order: the seven settlement metrics,
// then the weekly trade count.
var statisticsMetricValues = [...]domain.StockMetric{
	domain.MetricTotalPnl, domain.MetricWinRate, domain.MetricAvgWin,
	domain.MetricAvgLoss, domain.MetricPnlRatio, domain.MetricExpectancy,
	domain.MetricMaxDrawdown, metricTradeCount,
}

const (
	// statisticsGroupSize is the app's group size: every five settlements.
	statisticsGroupSize = 5
	// statisticsDetailSize is the detail table's page size.
	statisticsDetailSize = 15
	// statisticsChartMinHeight keeps the curve readable when the window is
	// short; otherwise the card takes all the height the summary leaves.
	statisticsChartMinHeight = 220
	// statisticsChartShortHeight is the card's height on a window too short to
	// give the summary its remaining height; the page scrolls then.
	statisticsChartShortHeight = 300
	// statisticsRecentWidth is the 最近 N 笔 field's width.
	statisticsRecentWidth = 90
	// statisticsTagWidth is the tag Select's width.
	statisticsTagWidth = 150
	// statisticsStrategyWidth is the 统计口径 Select's width.
	statisticsStrategyWidth = 130
)

// statisticsRepository is the 统计 screen's data seam: the account's trade tags
// and the aggregate it asks for.
type statisticsRepository interface {
	StockTradeTags(ctx context.Context, accountID string) ([]string, error)
	StockStatistics(ctx context.Context, query domain.StockStatisticsQuery) (domain.StockStatistics, error)
}

// statisticsPanel is the statistics side of the merged 记录 screen: eight
// settlement cards over a switchable seven-metric curve, and the newest-first
// table of every settlement. The screen's 统计 pane shows the summaries, its
// 明细 pane the table.
type statisticsPanel struct {

	// pageScroll is the keyboard's handle on this tab's scroller: PageUp and
	// PageDown move it, so the rows below the fold are reachable without a pointer.
	pageScroll layout.PageScroll
	accounts   *accountStore
	repo       statisticsRepository

	// toaster is the page's toast channel, shared with the stock section; the
	// detail rows' menu announces a copied code through it.
	toaster *ui.Toaster

	// The section wires the jump: a stock name in the detail table opens its
	// round on the 记录 pane.
	onOpenRound func(code, roundID string)
	// watched / addWatch are the 加入观察 command of the detail rows; the section
	// wires them to the 观察 panel, which owns the list.
	watched  func(code string) bool
	addWatch func(code string, name string)

	view statisticsView

	rangeMode  statisticsRange
	rangePick  datepicker.State
	startDate  string
	endDate    string
	recentText string
	recent     int

	strategy   domain.StockStatisticsStrategy
	tag        string
	tagOptions []string

	// strategyPick and tagPick are the two toolbar Selects' values: Viva keys a
	// Select's open list by the address of the value it edits, so the value has
	// to be a field of the screen, not a local of the paint.
	strategyPick domain.StockStatisticsStrategy
	tagPick      string
	// detailSize is the detail table's Select value, fixed at the table's own
	// page size; it is a field for the same reason.
	detailSize int

	metric domain.StockMetric
	page   int

	stats domain.StockStatistics
	// detailRows is stats' points newest first, sorted when the statistics
	// load: the detail table reads it every paint, and sorting there would
	// cost as much as the history is long.
	detailRows   []domain.StockStatisticsPoint
	errorMessage string
	bounds       gfx.Rect

	// The curve is Viva's area chart. The state keeps the hovered point, the
	// plot turns the pointer into a point, and the custom tooltip adds the stock
	// name the chart's tip carried.
	chartState   viva.ChartState
	chartPlot    viva.ChartPlot
	chartHit     gfx.ID
	chartAt      gfx.Point
	chartVersion uint32
	chartAnim    chartanim.State
}

// newStatisticsPanel returns the screen before it has a workspace. The account
// store is shared with every other stock tab.
func newStatisticsPanel(accounts *accountStore) *statisticsPanel {
	return &statisticsPanel{
		accounts:   accounts,
		view:       statisticsSummary,
		rangeMode:  statisticsRangeAll,
		rangePick:  datepicker.NewState(),
		recentText: "5",
		recent:     5,
		strategy:   domain.StockStatisticsCumulative,
		metric:     domain.MetricTotalPnl,
		page:       1,
		detailSize: statisticsDetailSize,
	}
}

// setRepository connects the screen to the workspace, the way the account
// screen does.
func (p *statisticsPanel) setRepository(repo statisticsRepository) {
	p.repo = repo
	p.Reload()
}

func (p *statisticsPanel) active() string {
	if p.accounts == nil {
		return ""
	}
	return p.accounts.activeID()
}

// Reload rereads the account's tag list and its settlement statistics for the
// current filters. It also drops a hover that no longer names a point.
func (p *statisticsPanel) Reload() {
	p.errorMessage = ""
	p.chartState.Clear()
	p.chartHit = gfx.ID{}
	p.chartAt = gfx.Point{}
	p.chartVersion++
	if p.repo == nil || p.active() == "" {
		p.stats = domain.StockStatistics{}
		p.detailRows = nil
		p.tagOptions = nil
		return
	}
	ctx := context.Background()
	tags, err := p.repo.StockTradeTags(ctx, p.active())
	if err != nil {
		// A missing tag list only narrows the filter; the statistics still load.
		tags = nil
	}
	p.tagOptions = tags
	if p.tag != "" && !containsString(tags, p.tag) {
		p.tag = ""
	}
	stats, err := p.repo.StockStatistics(ctx, p.query())
	if err != nil {
		p.errorMessage = "读取统计失败：" + err.Error()
		return
	}
	p.stats = stats
	p.detailRows = domain.DetailRowsNewestFirst(stats.Points)
}

// query is the request the filters add up to. The repository takes whole
// months, so a date range submits only its YYYY-MM halves; an incomplete range
// submits none and reads as 全部.
func (p *statisticsPanel) query() domain.StockStatisticsQuery {
	query := domain.StockStatisticsQuery{
		AccountID: p.active(),
		Tag:       p.tag,
		Strategy:  p.strategy,
		GroupSize: statisticsGroupSize,
	}
	switch p.rangeMode {
	case statisticsRangeTime:
		start, end := monthOf(p.startDate), monthOf(p.endDate)
		if start != "" && end != "" {
			if start > end {
				start, end = end, start
			}
			query.StartMonth, query.EndMonth = start, end
		}
	case statisticsRangeRecent:
		if p.recent > 0 {
			recent := p.recent
			query.Recent = &recent
		}
	}
	return query
}

// monthOf keeps the YYYY-MM half of a date, and treats anything shorter as "not
// picked".
func monthOf(date string) string {
	if len(date) < 7 {
		return ""
	}
	return date[:7]
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func (p *statisticsPanel) filterChanged() {
	p.page = 1
	p.Reload()
}

// CloseOverlays closes the month range's floating panel.
func (p *statisticsPanel) CloseOverlays() { p.rangePick.Open = false }

// Key gives this pane's scroller PageUp and PageDown.
func (p *statisticsPanel) Key(event gfx.KeyEvent) gfx.EventResult {
	return p.pageScroll.Key(event)
}

// body declares the statistics pane under the merged 记录 screen's toolbar: the
// eight settlement cards over the curve, or the detail table, as the screen's
// 统计 / 明细 switch chose.
func (p *statisticsPanel) body(c ui.C) {
	if p.repo == nil || p.active() == "" {
		emptyAccountPage(c)
		return
	}
	if p.errorMessage != "" {
		layout.ErrorBanner(c, p.errorMessage)
	}
	if len(p.stats.Points) == 0 {
		p.empty(c)
		return
	}
	if p.view == statisticsDetail {
		p.detail(c)
		return
	}
	p.summary(c)
}

// clearHover drops the curve's hovered point, as leaving the 统计 pane does.
func (p *statisticsPanel) clearHover() {
	p.chartState.Clear()
	p.chartAt = gfx.Point{}
}

// filters are the pane's own controls on the toolbar's trailing edge: how the
// settlements are narrowed and grouped.
func (p *statisticsPanel) filters(c ui.C) {
	// The account and the switches stay left; the settlement filters sit at the
	// right edge of the toolbar.
	ui.Spacer(c)
	if ui.Choice(c, &p.rangeMode, statisticsRangeValues[:], func(value statisticsRange) string {
		return statisticsRangeLabels[value]
	}).Changed() {
		p.filterChanged()
	}
	switch p.rangeMode {
	case statisticsRangeTime:
		datepicker.Picker(c, &p.rangePick, datepicker.Spec{
			Label: "统计月份范围", Start: p.startDate, End: p.endDate,
			Grain: datepicker.ByMonth, Periods: true, Width: 210,
			Placeholder: "全部月份", Viewport: p.bounds,
			OnRange: func(start, end string) {
				p.startDate, p.endDate = start, end
				p.filterChanged()
			},
		})
	case statisticsRangeRecent:
		if ui.TextField(c, &p.recentText, "最近 N 笔", "N").
			Width(statisticsRecentWidth).Mono().Submitted() {
			p.applyRecent()
		}
	}
	// The two selects wrap together: a narrow toolbar should leave a
	// balanced second row, not one orphaned control at its left edge.
	ui.Row(c).Gap(layout.Gap).Items(ui.Center).Children(func() {
		// The detail table is always per settlement: the grouping only changes
		// the curve, so the control is only shown where it does something.
		if p.view == statisticsSummary {
			p.strategyPick = p.strategy
			if selectbox.Select(c, &p.strategyPick, statisticsStrategyValues[:], func(value domain.StockStatisticsStrategy) string {
				if value == domain.StockStatisticsGrouped {
					return "分组统计"
				}
				return "逐笔累计"
			}).Label("统计口径").Width(statisticsStrategyWidth).Changed() {
				p.strategy = p.strategyPick
				p.filterChanged()
			}
		}
		p.tagPick = p.tag
		choices := append([]string{""}, p.tagOptions...)
		if selectbox.Select(c, &p.tagPick, choices, func(value string) string {
			if value == "" {
				return "全部标签"
			}
			return value
		}).Label("标签").Width(statisticsTagWidth).Changed() {
			p.tag = p.tagPick
			p.filterChanged()
		}
	})
}

// applyRecent is the field's Enter: only a positive whole number becomes the
// new limit; an empty field means no limit, as it did in the page.
func (p *statisticsPanel) applyRecent() {
	text := strings.TrimSpace(p.recentText)
	if text == "" {
		p.recent = 0
		p.filterChanged()
		return
	}
	recent, err := strconv.Atoi(text)
	if err != nil || recent <= 0 {
		p.errorMessage = "最近 N 笔请填正整数"
		return
	}
	p.recent = recent
	p.filterChanged()
}

// empty is the one empty state both panes share; it fills the room below the
// toolbar so the icon and sentence are centered in the page.
func (p *statisticsPanel) empty(c ui.C) {
	emptystate.Page(c, &icons.ChartCandlestick, "暂无已结算的轮次", "", nil)
}

// summary is the cards and the curve, in a page that scrolls when the window
// is shorter than the content.
func (p *statisticsPanel) summary(c ui.C) {
	fill := c.Bounds().Height >= 800
	content := func() {
		typography.Section(c, "结算统计")
		p.cards(c)
		p.chartSection(c, fill)
	}
	if !fill {
		p.pageScroll.Area(ui.Scroll(c).Grow(1)).Children(func() {
			ui.Column(c).FillWidth().PadX(layout.Inset).PadY(layout.BlockGap).
				Gap(layout.GroupGap).Children(content)
		})
		return
	}
	// The chart fills what the cards leave, so a tall window has no blank
	// strip under the curve.
	ui.Column(c).Grow(1).FillWidth().PadX(layout.Inset).PadY(layout.BlockGap).
		Gap(layout.GroupGap).Children(content)
}

// chartPoints are the points the curve reads: the grouped points in 分组统计,
// the per-settlement points in 逐笔累计.
func (p *statisticsPanel) chartPoints() []domain.StockStatisticsPoint {
	if p.strategy == domain.StockStatisticsGrouped && len(p.stats.Groups) > 0 {
		return p.stats.Groups
	}
	return p.stats.Points
}

// latest is the last point of the current pane's series. The 分组统计 cards read
// the latest group; until its first group arrives they keep the cumulative
// point, so the cards never blank out on a switch.
func (p *statisticsPanel) latest() (domain.StockStatisticsPoint, bool) {
	points := p.chartPoints()
	if len(points) == 0 {
		return domain.StockStatisticsPoint{}, false
	}
	return points[len(points)-1], true
}

// cards are the eight readings. All of them read the same point: the last one
// of the selected series, so a range or strategy switch changes all eight
// together.
func (p *statisticsPanel) cards(c ui.C) {
	latest, ok := p.latest()
	if !ok {
		return
	}
	theme := c.Theme()
	pnlLabel := "已实现盈亏"
	if p.strategy == domain.StockStatisticsGrouped {
		pnlLabel = "分组盈亏"
	}
	kelly := domain.KellyPercent(latest.Span, latest.WinCount, latest.PnlRatio)
	avgWinColor := semantic.Expense(*theme)
	avgLossColor := semantic.Income(*theme)
	cards := []struct {
		label, hint, value, caption string
		amount                      bool
		color                       *gfx.Color
	}{
		{pnlLabel, "", money(latest.TotalPnl), statScope(p.strategy, latest.Span),
			false, statColor(*theme, latest.TotalPnl)},
		{"凯利值", "按胜率与盈亏比算出的下注比例", kellyText(kelly), kellyCaption(kelly),
			false, nil},
		{"平均盈利", domain.MetricHint(domain.MetricAvgWin), money(latest.AvgWin),
			strconv.Itoa(latest.WinCount) + " 笔盈利", false, &avgWinColor},
		{"平均亏损", domain.MetricHint(domain.MetricAvgLoss), money(latest.AvgLoss),
			strconv.Itoa(latest.LossCount) + " 笔亏损", false, &avgLossColor},
		{"胜率", domain.MetricHint(domain.MetricWinRate), statPercent(latest.WinRate),
			winLossCaption(latest), false, nil},
		{"盈亏比", domain.MetricHint(domain.MetricPnlRatio), ratioText(latest.PnlRatio),
			"", false, nil},
		{"期望值", domain.MetricHint(domain.MetricExpectancy), money(latest.Expectancy),
			"", false, statColor(*theme, latest.Expectancy)},
		{"最大回撤", domain.MetricHint(domain.MetricMaxDrawdown),
			statPercent(latest.MaxDrawdownPct), "从高点回落 " + money(latest.MaxDrawdown),
			true, nil},
	}
	layout.MetricGrid(c, len(cards), 4, func(c ui.C, index int) {
		card := cards[index]
		p.card(c, card.label, card.hint, card.value, card.caption, card.amount, card.color)
	})
}

// card is one reading: a label with its one-line hint, a mono figure and an
// optional caption. The width is fixed so the Flow can fit four in a row. The
// hint hangs on the card's own pointer region (not on the label): a hint that
// needs no click must not add eight tab stops to the page.
func (p *statisticsPanel) card(c ui.C, label, hint, value, caption string, amount bool, color *gfx.Color) {
	var id gfx.ID
	if hint != "" {
		id = ui.ID(c)
	}
	column := ui.Column(c).Grow(1).Basis(0).Gap(4)
	if hint != "" {
		column = column.HitWith(id, label, gfx.HitOptions{SkipFocus: true}).
			Tooltip(hint)
	}
	column.Children(func() {
		typography.Caption(c, label)
		figure := typography.Figure(c, value).Ellipsis()
		if color != nil {
			figure.Color(*color)
		}
		if caption != "" {
			// A note that carries an amount keeps the money face, so the
			// figure sits in the same face as the card above it.
			if amount {
				typography.CaptionMoney(c, caption).MaxLines(2)
			} else {
				typography.Caption(c, caption).MaxLines(2)
			}
		}
	})
}

// chartSection is the 统计曲线 block: the metric switch above Viva's area chart.
func (p *statisticsPanel) chartSection(c ui.C, fill bool) {
	points := p.chartPoints()
	if len(points) == 0 {
		return
	}
	theme := c.Theme()
	section := ui.Column(c).Gap(layout.BlockGap)
	if fill {
		section = section.Grow(1)
	}
	section.Children(func() {
		ui.Row(c).FillWidth().Gap(layout.Gap).Items(ui.Center).Children(func() {
			typography.Section(c, "统计曲线")
			ui.Spacer(c)
			if ui.Choice(c, &p.metric, statisticsMetricValues[:], func(metric domain.StockMetric) string {
				return statisticsMetricLabel(metric, p.strategy)
			}).Changed() {
				p.chartState.Clear()
				p.chartAt = gfx.Point{}
				p.chartVersion++
			}
		})
		p.chartHit = ui.ID(c)
		card := ui.Row(c).FillWidth()
		if fill {
			// The card takes the height the summary leaves and the whole width;
			// the plot stretches inside it with its own 12 px inset. A time
			// series reads better wide than locked to 16:9, so only a minimum
			// height is fixed, not an aspect ratio.
			card = card.Grow(1).MinHeight(statisticsChartMinHeight)
		} else {
			card = card.Height(statisticsChartShortHeight)
		}
		card.Radius(theme.Metrics.RadiusSurface).Border(1, theme.Border).
			Background(theme.Card).Children(func() {
			ui.Slot(c).Fill().Draw(p.drawChart)
		})
	})
}

// drawChart paints the selected reading through Viva's area chart and then the
// hover mark and tooltip that name the point.
func (p *statisticsPanel) drawChart(d *ui.DrawContext) {
	samples := p.chartSamples()
	if len(samples) == 0 {
		d.Canvas.LabelCenter("暂无数据", statInset(d.Rect, 18),
			gfx.TextStyle{Size: typography.SizeBody, Color: d.Theme.MutedForeground})
		return
	}
	area := statInset(d.Rect, 12)
	progress := p.chartAnim.Progress(d.Canvas,
		"stats:"+strconv.FormatUint(uint64(p.chartVersion), 10), chartanim.Duration)
	p.chartPlot = viva.PaintAreaChart(d.Canvas, *d.Theme, area,
		p.chartHit, p.areaChart(*d.Theme, samples), &p.chartState)
	if progress < 1 {
		// Cover the un-revealed part of the plot instead of clipping the whole
		// chart: the axis labels and the grid's frame stay whole while the
		// data unfolds left to right.
		plot := p.chartPlot.Plot
		d.Canvas.Fill(gfx.Rect{
			X: plot.X + plot.Width*progress, Y: plot.Y,
			Width: plot.Width * (1 - progress), Height: plot.Height,
		}, d.Theme.Card)
	}
	p.drawHover(d, samples)
}

// chartSample is one point of the 统计曲线: the X axis label, the value in the
// curve's unit, and the words the hover tip shows. The seven settlement metrics
// take these from a settlement; 成交笔数 takes them from one calendar week.
type chartSample struct {
	axis  string
	value float32
	title string
	tip   string
}

// chartSamples are the points the selected reading paints. The weekly count
// follows the toolbar's filters: its buckets come from the trades behind the
// filtered settlements, and quiet weeks stay in the series as zero.
func (p *statisticsPanel) chartSamples() []chartSample {
	if p.metric == metricTradeCount {
		weeks := p.stats.Weeks
		samples := make([]chartSample, len(weeks))
		for index, week := range weeks {
			samples[index] = chartSample{
				axis:  statWeekAxisLabel(week.Start),
				value: float32(week.Count),
				title: statWeekRange(week.Start),
				tip:   strconv.Itoa(week.Count) + " 笔",
			}
		}
		return samples
	}
	points := p.chartPoints()
	samples := make([]chartSample, len(points))
	for index, point := range points {
		samples[index] = chartSample{
			axis:  domain.PointSpanLabel(p.strategy, point.Sequence, point.Span),
			value: float32(statChartValue(p.metric, point)),
			title: statTooltipTitle(p.strategy, point),
			tip:   statPointValue(p.metric, point),
		}
	}
	return samples
}

// areaChart is the selected reading as one series, one dot per point, and the
// axis formatting the reading's unit asks for.
func (p *statisticsPanel) areaChart(theme gfx.Theme, samples []chartSample) viva.AreaChart {
	values := make([]float32, len(samples))
	for index := range samples {
		values[index] = samples[index].value
	}
	label := statisticsMetricLabel(p.metric, p.strategy)
	axis := viva.ChartAxis{Format: func(dst []byte, value float32) []byte {
		return statAppendYAxis(dst, p.metric, value)
	}}
	if p.metric == metricTradeCount {
		top, ticks := tradeCountAxis(values)
		axis.Fixed = true
		axis.Min, axis.Max = 0, top
		axis.Ticks = ticks
	} else if bounds := metricYBounds(p.metric, p.chartPoints()); bounds != nil {
		axis.Fixed = true
		axis.Min, axis.Max = float32(bounds[0]), float32(bounds[1])
	}
	return viva.AreaChart{
		Series: []viva.ChartSeries{{
			Key: label, Label: label, Color: p.chartColor(theme),
		}},
		Values: [][]float32{values},
		Curve:  viva.ChartCurveLinear,
		Fill:   viva.ChartFillGradient,
		Dots:   len(samples) <= 80,
		XAxis: viva.ChartAxis{Format: func(dst []byte, value float32) []byte {
			index := int(math.Round(float64(value)))
			if index < 0 || index >= len(samples) {
				return dst
			}
			return append(dst, samples[index].axis...)
		}},
		YAxis:       axis,
		Grid:        viva.ChartGridHorizontal,
		Legend:      viva.ChartLegendNone,
		HideTooltip: true,
		Label:       label + "统计曲线",
		Version:     p.chartVersion,
	}
}

// chartColor uses the primary accent for readings that have no red/green
// meaning: cumulative PnL can be negative without becoming an "error", a win
// rate, PnL ratio or expectancy is just a number, and a weekly trade count is
// activity rather than profit. The three genuinely directional curves keep
// A-share semantics.
func (p *statisticsPanel) chartColor(theme gfx.Theme) gfx.Color {
	switch p.metric {
	case domain.MetricTotalPnl, domain.MetricWinRate, domain.MetricPnlRatio,
		domain.MetricExpectancy, metricTradeCount:
		return theme.Primary
	case domain.MetricAvgWin:
		return semantic.Expense(theme)
	case domain.MetricAvgLoss, domain.MetricMaxDrawdown:
		return semantic.Income(theme)
	}
	return theme.Primary
}

// drawHover paints the crosshair, the point and the tooltip of the hovered
// sample. The component's own tooltip is off because the tip also names the
// settlement or the week, which the axis label has no room for.
func (p *statisticsPanel) drawHover(d *ui.DrawContext, samples []chartSample) {
	index, active := p.chartState.Index()
	if !active || index < 0 || index >= len(samples) || p.chartPlot.Count() == 0 {
		return
	}
	theme := *d.Theme
	plot := p.chartPlot.Plot
	x := p.chartPlot.PointX(index)
	if x < plot.X || x > plot.X+plot.Width {
		return
	}
	d.Canvas.Fill(gfx.Rect{X: x - 0.5, Y: plot.Y, Width: 1, Height: plot.Height}, theme.Border)
	if y := p.chartPlot.ValueY(samples[index].value); y >= plot.Y && y <= plot.Y+plot.Height {
		d.Canvas.Rounded(gfx.Rect{X: x - 6, Y: y - 6, Width: 12, Height: 12}, 6, theme.Background)
		d.Canvas.Rounded(gfx.Rect{X: x - 4, Y: y - 4, Width: 8, Height: 8}, 4, p.chartColor(theme))
	}
	p.drawTooltip(d, samples[index], x)
}

// drawTooltip places the component's tooltip shell beside the pointer, flipped
// to the other side where the card runs out.
func (p *statisticsPanel) drawTooltip(d *ui.DrawContext, sample chartSample, pointX float32) {
	theme := *d.Theme
	label := statisticsMetricLabel(p.metric, p.strategy)
	series := []viva.ChartSeries{{Key: label, Label: label, Color: p.chartColor(theme)}}
	rows := []viva.ChartTooltipRow{{
		Series: 0,
		Value:  sample.tip,
	}}
	options := viva.ChartTooltipOptions{
		Indicator: viva.ChartTooltipDot,
		Layer:     4,
		Label:     sample.title,
	}
	size := viva.ChartTooltipSize(d.Canvas, theme, series, rows, options)
	anchorX, anchorY := p.chartAt.X, p.chartAt.Y
	if anchorX == 0 && anchorY == 0 {
		anchorX, anchorY = pointX, p.chartPlot.Plot.Y+16
	}
	gap := float32(12)
	x, y := anchorX+gap, anchorY+gap
	bounds := statInset(d.Rect, 8)
	if x+size.Width > bounds.X+bounds.Width {
		x = anchorX - size.Width - gap
	}
	if y+size.Height > bounds.Y+bounds.Height {
		y = anchorY - size.Height - gap
	}
	x = max(min(x, bounds.X+bounds.Width-size.Width), bounds.X)
	y = max(min(y, bounds.Y+bounds.Height-size.Height), bounds.Y)
	viva.PaintChartTooltip(d.Canvas, theme, gfx.Rect{X: x, Y: y}, series, rows, options)
}

// Pointer turns the pointer over the curve's plot into its settlement, the way
// the analysis page does. The tooltip follows the pointer, so a move within
// one point repaints too.
func (p *statisticsPanel) Pointer(event gfx.PointerEvent) gfx.EventResult {
	if p.view != statisticsSummary || p.repo == nil {
		return gfx.EventResult{}
	}
	if event.Kind != gfx.PointerMove && event.Kind != gfx.PointerExit {
		return gfx.EventResult{}
	}
	previous, active := p.chartState.Index()
	if event.Kind == gfx.PointerExit || p.chartHit.IsZero() || event.Target != p.chartHit {
		p.chartState.Clear()
		p.chartAt = gfx.Point{}
		return gfx.EventResult{Repaint: active}
	}
	index := p.chartPlot.IndexAt(event.X)
	if index == previous && p.chartAt.X == event.X && p.chartAt.Y == event.Y {
		return gfx.EventResult{Handled: true}
	}
	p.chartAt = gfx.Point{X: event.X, Y: event.Y}
	p.chartState.Hover(index)
	return gfx.EventResult{Handled: true, Repaint: true}
}

// ---------------- 明细 ----------------

var detailWidths = [...]float32{78, 78, 112, 52, 82, 82, 80, 52, 78, 78, 50, 82, 86}

const (
	detailOpened = iota
	detailClosed
	detailStock
	detailTag
	detailPnl
	detailTotal
	detailWinLoss
	detailWinRate
	detailAvgWin
	detailAvgLoss
	detailRatio
	detailExpectancy
	detailDrawdown
	detailColumnCount
)

const (
	detailGap  float32 = 4
	detailPadX float32 = 16
)

// detailTableWidth is the table's minimum width: wider than the 960 px
// window's content column, so the table scrolls sideways instead of squeezing
// numbers, while a wider window stretches the stock column to fill it.
func detailTableWidth() float32 {
	total := detailPadX * 2
	for _, width := range detailWidths {
		total += width
	}
	return total + detailGap*(detailColumnCount-1)
}

// detailTableSize fits the table to the available width. All columns grow by
// the same factor, so the extra room is shared instead of collecting in one
// wide column; below the minimum the table keeps its width and scrolls
// sideways.
func detailTableSize(available float32) (table float32, widths [detailColumnCount]float32) {
	table = detailTableWidth()
	if available > table {
		table = available
	}
	fixed := detailPadX*2 + detailGap*(detailColumnCount-1)
	total := table - fixed
	base := detailTableWidth() - fixed
	scale := total / base
	for index, width := range detailWidths {
		widths[index] = width * scale
	}
	return table, widths
}

// detail is the newest-first table of every settlement, 15 rows a page.
func (p *statisticsPanel) detail(c ui.C) {
	rows := p.detailRows
	pages := max((len(rows)+statisticsDetailSize-1)/statisticsDetailSize, 1)
	page := min(max(p.page, 1), pages)
	start := (page - 1) * statisticsDetailSize
	end := min(start+statisticsDetailSize, len(rows))
	ui.Column(c).Grow(1).FillWidth().Children(func() {
		// The table is its own scroll area: rows scroll vertically, the 13
		// columns scroll sideways at the minimum window width, and the pagination
		// stays on the page's bottom edge. The viewport width, not the window,
		// decides how far the stock column stretches, so the last column ends at
		// the scroll edge instead of under the page padding.
		area := ui.Scroll(c).Grow(1).Sideways().Scrollbars()
		tableWidth, widths := detailTableSize(area.ScrollState().ViewportWidth)
		area.Children(func() {
			ui.Column(c).Width(tableWidth).Children(func() {
				p.detailHeader(c, tableWidth, widths)
				for index := start; index < end; index++ {
					p.detailRow(c, rows[index], tableWidth, widths)
				}
			})
		})
		ui.Divider(c)
		pagination.Bar(c, pagination.Spec{
			Total: len(rows), Page: page, Size: &p.detailSize,
			PageSizes: []int{statisticsDetailSize},
			OnPage: func(next int) {
				p.page = next
			},
		})
	})
}

func (p *statisticsPanel) detailHeader(c ui.C, tableWidth float32, widths [detailColumnCount]float32) {
	headers := [...]string{
		"建仓", "清仓", "股票", "标签", "盈亏", "累计", "胜负", "胜率",
		"平均盈利", "平均亏损", "盈亏比", "期望值", "回撤",
	}
	layout.TableHeader(c, layout.TableHeaderSpec{Width: tableWidth, PadX: detailPadX, Gap: detailGap}, func(c ui.C) {
		for index, header := range headers {
			cell := typography.Caption(c, header).Width(widths[index]).Ellipsis()
			switch index {
			case detailOpened, detailClosed, detailTag:
				cell.TextCenter()
			default:
				cell.TextEnd()
			}
		}
	})
}

func (p *statisticsPanel) detailRow(c ui.C, point domain.StockStatisticsPoint, tableWidth float32, widths [detailColumnCount]float32) {
	theme := c.Theme()
	row := ui.Row(c.KeyInt(point.Sequence)).Height(layout.RowHeight).
		Width(tableWidth).PadX(detailPadX).Gap(detailGap).Items(ui.Center)
	// The row needs an identity before a right click can open its menu: the
	// commands belong to the settlement, not to one cell of it.
	row = row.Hit(ui.ID(c), "第 "+strconv.Itoa(point.Sequence)+" 笔 · "+
		strings.TrimSpace(point.StockName+" "+point.StockCode))
	stockMenu(c, row, point.StockCode, point.StockName, p.watched, p.addWatch, p.toaster)
	row.Children(func() {
		detailDate(c, point.OpenedAt, widths[detailOpened])
		detailDate(c, point.ClosedAt, widths[detailClosed])
		p.detailStock(c, point, widths[detailStock])
		tag := point.Tag
		if tag == "" {
			tag = "—"
		}
		ui.Text(c, tag).FontSize(typography.SizeBody).Muted().
			Width(widths[detailTag]).TextCenter().Ellipsis()
		detailMoney(c, point.Pnl, widths[detailPnl], statColor(*theme, point.Pnl))
		detailMoney(c, point.TotalPnl, widths[detailTotal], nil)
		ui.Text(c, winLossText(point)).FontSize(typography.SizeCaption).
			Width(widths[detailWinLoss]).TextEnd().Ellipsis()
		ui.Text(c, statPercent(point.WinRate)).FontSize(typography.SizeBody).Mono().
			Width(widths[detailWinRate]).TextEnd()
		if point.AvgWin > 0 {
			color := semantic.Expense(*theme)
			detailMoney(c, point.AvgWin, widths[detailAvgWin], &color)
		} else {
			detailDash(c, widths[detailAvgWin])
		}
		if point.AvgLoss > 0 {
			color := semantic.Income(*theme)
			detailMoneyText(c, signedMoney(-point.AvgLoss), widths[detailAvgLoss], &color)
		} else {
			detailDash(c, widths[detailAvgLoss])
		}
		ui.Text(c, ratioText(point.PnlRatio)).FontSize(typography.SizeBody).Mono().
			Width(widths[detailRatio]).TextEnd()
		detailMoney(c, point.Expectancy, widths[detailExpectancy],
			statColor(*theme, point.Expectancy))
		ui.Column(c).Width(widths[detailDrawdown]).Gap(0).Items(ui.End).
			Children(func() {
				ui.Text(c, statPercent(point.MaxDrawdownPct)).FontSize(typography.SizeCaption).
					Mono().Color(semantic.Income(*theme))
				ui.Text(c, money(point.MaxDrawdown)).FontSize(typography.SizeCaption).
					Mono().Color(semantic.Income(*theme))
			})
	})
}

// detailStock is the one cell that does something: it opens the round on the
// 记录 screen when the section has wired that jump.
func (p *statisticsPanel) detailStock(c ui.C, point domain.StockStatisticsPoint, width float32) {
	label := strings.TrimSpace(point.StockName + " " + point.StockCode)
	clickable := point.RoundID != "" && p.onOpenRound != nil
	var id gfx.ID
	if clickable {
		// ui.ID names the next element, so it is asked for before the text.
		id = ui.ID(c)
	}
	cell := ui.Text(c, label).FontSize(typography.SizeBody).
		Width(width).TextEnd().Ellipsis()
	if !clickable {
		return
	}
	cell.Color(c.Theme().Primary)
	cell.HitWith(id, "查看这一轮交易", gfx.HitOptions{Cursor: gfx.PointerCursorHand}).
		Focus(ui.Look{}.Ring(2, c.Theme().Ring))
	if cell.Clicked() {
		code, roundID := point.StockCode, point.RoundID
		c.After(func() { p.onOpenRound(code, roundID) })
	}
}

// ---------------- formatting ----------------

func detailDate(c ui.C, at int64, width float32) {
	ui.Text(c, statDate(at)).FontSize(typography.SizeCaption).Mono().
		Width(width).TextCenter()
}

func detailMoney(c ui.C, cents int64, width float32, color *gfx.Color) {
	detailMoneyText(c, money(cents), width, color)
}

func detailMoneyText(c ui.C, text string, width float32, color *gfx.Color) {
	cell := ui.Text(c, text).FontSize(typography.SizeBody).Mono().
		Width(width).TextEnd()
	if color != nil {
		cell.Color(*color)
	}
}

func detailDash(c ui.C, width float32) {
	ui.Text(c, "—").FontSize(typography.SizeBody).Mono().Width(width).TextEnd()
}

// statDate is a settlement time as the app's local date.
func statDate(at int64) string {
	if at <= 0 {
		return "—"
	}
	return time.Unix(at, 0).Format("2006-01-02")
}

// statisticsMetricLabel is the switch's word for a reading: the domain's label
// for the seven settlement metrics, and 成交笔数 for the weekly count.
func statisticsMetricLabel(metric domain.StockMetric, strategy domain.StockStatisticsStrategy) string {
	if metric == metricTradeCount {
		return "成交笔数"
	}
	return domain.MetricLabelIn(metric, strategy)
}

// statShortDate is the tooltip's month and day.
func statShortDate(at int64) string {
	if at <= 0 {
		return ""
	}
	return time.Unix(at, 0).Format("01-02")
}

// statWeekAxisLabel is a week's X axis label: the Monday's month and day, the
// same short date the settlement points use.
func statWeekAxisLabel(start string) string {
	if len(start) < 10 {
		return start
	}
	return start[5:10]
}

// statWeekRange names a week for the hover tip: the Monday-to-Sunday range, with
// the year so a series crossing New Year stays readable.
func statWeekRange(start string) string {
	monday, err := time.ParseInLocation("2006-01-02", start, time.Local)
	if err != nil {
		return start
	}
	return monday.Format("2006-01-02") + "–" + monday.AddDate(0, 0, 6).Format("01-02")
}

func statTooltipTitle(strategy domain.StockStatisticsStrategy, point domain.StockStatisticsPoint) string {
	title := domain.PointSpanLabel(strategy, point.Sequence, point.Span)
	if date := statShortDate(point.ClosedAt); date != "" {
		title += " " + date
	}
	if name := strings.TrimSpace(point.StockName + " " + point.StockCode); name != "" {
		title += " · " + name
	}
	return title
}

// statPercent writes a percentage with the table's two decimals.
func statPercent(value float64) string {
	if math.Abs(value) < 0.005 {
		value = 0
	}
	return strconv.FormatFloat(value, 'f', 2, 64) + "%"
}

func ratioText(value *float64) string {
	if value == nil {
		return "—"
	}
	return strconv.FormatFloat(*value, 'f', 2, 64)
}

// kellyText rounds to the same two decimals as the win rate and folds negative
// zero into zero, so a nil sample is the only dash.
func kellyText(value *float64) string {
	if value == nil {
		return "—"
	}
	rounded := math.Round(*value*100) / 100
	return statPercent(rounded)
}

func kellyCaption(value *float64) string {
	if value == nil {
		return "样本不足"
	}
	caption := "没有正期望"
	if *value > 0 {
		caption = "建议仓位"
	}
	return caption + " · 半凯利 " + kellyText(ptrOf(*value/2))
}

func ptrOf(value float64) *float64 { return &value }

func statScope(strategy domain.StockStatisticsStrategy, span int) string {
	if strategy == domain.StockStatisticsGrouped {
		return "最近一组 " + strconv.Itoa(span) + " 笔"
	}
	return "共 " + strconv.Itoa(span) + " 笔"
}

func winLossCaption(point domain.StockStatisticsPoint) string {
	caption := strconv.Itoa(point.WinCount) + " 胜 · " +
		strconv.Itoa(point.LossCount) + " 负"
	if point.TieCount > 0 {
		caption += " · " + strconv.Itoa(point.TieCount) + " 平"
	}
	return caption
}

// winLossText is the detail table's spelling: the table separated the
// counts with spaces, not the summary's middle dots.
func winLossText(point domain.StockStatisticsPoint) string {
	text := strconv.Itoa(point.WinCount) + " 胜 " + strconv.Itoa(point.LossCount) + " 负"
	if point.TieCount > 0 {
		text += " " + strconv.Itoa(point.TieCount) + " 平"
	}
	return text
}

func statColor(theme gfx.Theme, value int64) *gfx.Color {
	color := pnlColor(theme, value)
	return &color
}

// statChartValue is a metric in the curve's unit: money is drawn in yuan (the
// points hcents), everything else keeps its own unit.
func statChartValue(metric domain.StockMetric, point domain.StockStatisticsPoint) float64 {
	value := domain.MetricValue(metric, point)
	if domain.MetricKind(metric) == domain.ChartValueMoney {
		return value / 100
	}
	return value
}

func metricYBounds(metric domain.StockMetric, points []domain.StockStatisticsPoint) *[2]float64 {
	values := make([]float64, len(points))
	for index := range points {
		values[index] = statChartValue(metric, points[index])
	}
	return domain.MetricYBounds(metric, values)
}

// tradeCountAxis pins a count axis to whole trades: the chart's automatic
// domain would tick a weekly count in halves. One trade of headroom keeps the
// tallest week off the plot's top edge, where a clipped dot loses half its
// face; the top then rounds out to whole trades at 1, 2, 5 or 10 a line.
func tradeCountAxis(values []float32) (top float32, ticks int) {
	peak := 0
	for _, value := range values {
		if whole := int(math.Ceil(float64(value))); whole > peak {
			peak = whole
		}
	}
	want := max(peak+1, 2)
	step := 1
	for (want+step-1)/step > 5 {
		switch step {
		case 1:
			step = 2
		case 2:
			step = 5
		default:
			step *= 2
		}
	}
	trades := (want + step - 1) / step * step
	return float32(trades), trades / step
}

// statPointValue is the tooltip's value line, in the metric's own format. Money
// keeps the chart tip's sign in front of the symbol (-¥1.00).
func statPointValue(metric domain.StockMetric, point domain.StockStatisticsPoint) string {
	switch domain.MetricKind(metric) {
	case domain.ChartValuePercent:
		return statPercent(domain.MetricValue(metric, point))
	case domain.ChartValueRatio:
		return ratioText(point.PnlRatio)
	}
	cents := int64(domain.MetricValue(metric, point))
	if cents < 0 {
		return "-¥" + domain.CentsToYuan(-cents)
	}
	return "¥" + domain.CentsToYuan(cents)
}

// statAppendYAxis writes the value axis without a currency sign or grouping: at
// most two decimals, trailing zeros trimmed, percent as a percent, and no "-0".
// The ticks come from the chart's own nice domain, so the labels must keep
// whatever decimals that step needs: rounding every label to a whole number
// turned a 盈亏比 axis of 0.2 steps into "1, 1, 0, 0, 0" — five ticks that read
// as two. Two decimals then trimmed give "0.2" on that axis, "20%" on a win
// rate axis of 20-point ticks and "500" on a money axis of round numbers.
func statAppendYAxis(dst []byte, metric domain.StockMetric, value float32) []byte {
	if metric == metricTradeCount {
		return strconv.AppendInt(dst, int64(math.Round(float64(value))), 10)
	}
	text := strconv.FormatFloat(float64(value), 'f', 2, 64)
	text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	if text == "-0" {
		text = "0"
	}
	dst = append(dst, text...)
	if domain.MetricKind(metric) == domain.ChartValuePercent {
		dst = append(dst, '%')
	}
	return dst
}

// statInset trims a rectangle on every side, the same small inset the analysis
// page gives its chart.
func statInset(rect gfx.Rect, all float32) gfx.Rect {
	rect.X += all
	rect.Y += all
	rect.Width = max(rect.Width-2*all, 0)
	rect.Height = max(rect.Height-2*all, 0)
	return rect
}
