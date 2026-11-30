// Package analysis is the 记账 · 分析 screen: saved line and pie charts over a
// date range. Charts live in the workspace's chart table; presets are seeded
// once per ledger and can be deleted. The layout is this application's own:
// a chart rail, a canvas, and the table and totals the chart fills in.
package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/chartanim"
	"transactions/internal/components/datepicker"
	"transactions/internal/components/emptystate"
	"transactions/internal/components/layout"
	"transactions/internal/components/selectbox"
	"transactions/internal/components/state"
	"transactions/internal/components/tagpicker"
	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
	"transactions/internal/pages/accounting/ledger"
	"transactions/internal/repository"
)

const (
	chartLine = "line"
	chartPie  = "pie"

	groupType     = "transactionType"
	groupCategory = "category"
	groupTag      = "tag"

	granularityMonth = "month"
	granularityYear  = "year"
)

var (
	chartTypeLabels   = [...]string{"折线图", "饼图"}
	groupLabels       = [...]string{"交易类型", "分类", "标签"}
	granularityLabels = [...]string{"月", "年"}
	lineTypeLabels    = domain.KindLabels(domain.TransactionKinds[:])
	lineTypeValues    = domain.KindValues(domain.TransactionKinds[:])
	tagPolicyLabels   = [...]string{"任意", "全部"}
	tagPolicyValues   = [...]string{"any", "all"}
)

var (
	groupValues       = [...]string{groupType, groupCategory, groupTag}
	granularityValues = [...]string{granularityMonth, granularityYear}
)

// Repository is the workspace data the 分析 screen reads and writes: the
// ledger's labels, its saved charts, the preset seeding, and the line / pie
// aggregates over a range.
type Repository interface {
	Labels(ctx context.Context, ledgerID string) (repository.LabelSnapshot, error)
	EnsureChartPresets(ctx context.Context, ledgerID string) error
	Charts(ctx context.Context, ledgerID string) ([]domain.Chart, error)
	CreateChart(ctx context.Context, chart domain.Chart) (string, error)
	UpdateChart(ctx context.Context, chart domain.Chart) error
	DeleteChart(ctx context.Context, chartID string) error
	ReorderCharts(ctx context.Context, ledgerID string, ids []string) error
	ChartData(ctx context.Context, query repository.ChartQuery) ([]repository.ChartLineData, repository.ChartStatistics, error)
	ChartPie(ctx context.Context, query repository.ChartPieQuery) (repository.ChartPieResult, error)
}

// Model is the analysis page's state.
type Model struct {
	repo            Repository
	ledgers         *ledger.Store
	onLedgerChanged func()
	ledgerID        string

	rangeStart string
	rangeEnd   string
	rangeGrain datepicker.Grain
	rangePick  datepicker.State
	rangeStale bool

	// The header's Selects edit these fields, never locals: Viva keys a Select's
	// open list by the address of the value it edits, so a local would close the
	// list on the paint it opened in.
	granularityPick string
	groupFieldPick  string
	groupKindPick   string
	categoryPick    string

	charts []domain.Chart
	// pageScroll is the keyboard's handle on the curve detail table: PageUp and
	// PageDown move it.
	pageScroll layout.PageScroll
	selectedID string
	lines      []domain.ChartLine
	lineData   []repository.ChartLineData
	stats      repository.ChartStatistics
	pie        repository.ChartPieResult
	pieSlices  []repository.ChartPieSlice
	list       ui.ListState

	// The line chart is Viva's area chart: its state keeps the hovered point
	// and its label caches, its plot turns the pointer into a point, and its
	// version says when the data and its formatting changed.
	chartState   components.ChartState
	chartPlot    components.ChartPlot
	chartHit     gfx.ID
	chartVersion uint32
	chartAnim    chartanim.State

	// The pie has no component, so the page keeps its own hover: the wedge
	// under the pointer, where that pointer is (the tip follows it), the region
	// that hit the pie, and the geometry the last paint laid out to turn a point
	// into that wedge.
	pieHover  int
	pieAt     gfx.Point
	pieHit    gfx.ID
	pieCenter gfx.Point
	pieRadius float32

	categories []domain.Category
	tagsByKind map[string][]string
	tagKeyed   map[string][]string
	tagSelect  tagpicker.Field
	loadErr    string
	toaster    ui.Toaster
	bounds     gfx.Rect

	modal      modalKind
	dialogOpen bool
	form       form
	deleting   domain.Chart
}

// New returns an empty analysis page over the section's shared ledger store.
func New(ledgers *ledger.Store) *Model {
	if ledgers == nil {
		ledgers = ledger.NewStore()
	}
	now := time.Now()
	year := now.Year()
	m := &Model{
		ledgers:    ledgers,
		ledgerID:   ledgers.Active(),
		rangeStart: fmt.Sprintf("%04d-01-01", year),
		rangeEnd:   fmt.Sprintf("%04d-12-31", year),
		rangeGrain: datepicker.ByMonth,
		rangePick:  datepicker.NewState(),
		list:       ui.ListState{},
		pieHover:   noSlice,
	}
	m.list.Key = func(index int) int { return index }
	m.list.Label = func(index int) string {
		if index < 0 || index >= len(m.charts) {
			return ""
		}
		return m.charts[index].Title
	}
	m.list.Reorder = m.moveChart
	m.tagSelect = tagpicker.New()
	return m
}

// SetDataSource connects the page to the workspace.
func (m *Model) SetDataSource(repo Repository, onLedgerChanged func()) {
	m.repo = repo
	m.onLedgerChanged = onLedgerChanged
	if repo == nil {
		m.charts = nil
		m.selectedID = ""
		m.lines, m.lineData, m.pie, m.pieSlices = nil, nil, repository.ChartPieResult{}, nil
		return
	}
	m.Reload()
}

// CloseOverlays closes the analysis dialogs.
func (m *Model) CloseOverlays() {
	m.modal = modalNone
	m.dialogOpen = false
}

// Reload loads the active ledger's saved charts and the selected chart's data.
func (m *Model) Reload() {
	if m.repo == nil {
		return
	}
	active := m.ledgers.Active()
	if active != m.ledgerID {
		m.ledgerID = active
		m.selectedID = ""
		m.list.Select(-1)
	}
	m.ledgerID = active
	if active == "" {
		m.charts = nil
		m.loadErr = ""
		return
	}
	ctx := context.Background()
	if err := m.repo.EnsureChartPresets(ctx, active); err != nil {
		m.loadErr = "初始化预设图表失败：" + err.Error()
	}
	if snapshot, err := m.repo.Labels(ctx, active); err == nil {
		m.categories = snapshot.Categories
		m.tagsByKind = domain.TagsByKind(snapshot.Tags)
		m.tagKeyed = domain.TagsByCategory(snapshot.Tags)
	}
	charts, err := m.repo.Charts(ctx, active)
	if err != nil {
		m.loadErr = "读取图表失败：" + err.Error()
		m.charts = nil
		return
	}
	m.loadErr = ""
	m.charts = charts
	found := false
	for index := range charts {
		if charts[index].ChartID == m.selectedID {
			m.list.Select(index)
			found = true
			break
		}
	}
	if !found {
		m.selectedID = ""
		if len(charts) > 0 {
			m.selectedID = charts[0].ChartID
			m.list.Select(0)
		} else {
			m.list.Select(-1)
		}
	}
	m.loadSelected()
}

// ReloadData re-queries only the chart data (the range changed). Chart
// definitions and the rail stay as they are.
func (m *Model) ReloadData() {
	m.loadSelected()
}

// loadSelected decodes the selected chart's lines and fetches its data.
func (m *Model) loadSelected() {
	m.loadErr = ""
	m.chartVersion++
	// A new data set starts with no hover: the index would name a bucket of
	// the previous chart, or a wedge that is no longer there.
	m.chartState.Clear()
	m.pieHover = noSlice
	m.lines, m.lineData, m.pie, m.pieSlices = nil, nil, repository.ChartPieResult{}, nil
	m.stats = repository.ChartStatistics{}
	chart := m.selectedChart()
	if chart == nil || m.repo == nil {
		return
	}
	lines, err := decodeLines(chart.ChartLines)
	if err != nil {
		m.loadErr = "图表曲线配置损坏：" + err.Error()
		return
	}
	m.lines = lines
	ctx := context.Background()
	if chart.ChartType == chartPie {
		result, err := m.repo.ChartPie(ctx, repository.ChartPieQuery{
			LedgerID: m.ledgerID, StartDate: m.rangeStart, EndDate: m.rangeEnd,
			GroupField: chart.GroupField, GroupTransactionType: chart.GroupTransactionType,
			GroupCategory: chart.GroupCategory,
		})
		if err != nil {
			m.loadErr = "读取饼图失败：" + err.Error()
			return
		}
		m.pie = result
		m.pieSlices = foldPie(result.Slices)
		return
	}
	data, stats, err := m.repo.ChartData(ctx, repository.ChartQuery{
		LedgerID: m.ledgerID, StartDate: m.rangeStart, EndDate: m.rangeEnd,
		Granularity: chart.Granularity, Lines: lines,
	})
	if err != nil {
		m.loadErr = "读取图表失败：" + err.Error()
		return
	}
	m.lineData, m.stats = data, stats
}

func (m *Model) selectedChart() *domain.Chart {
	for index := range m.charts {
		if m.charts[index].ChartID == m.selectedID {
			return &m.charts[index]
		}
	}
	return nil
}

// View paints the toolbars, chart rail, canvas, the chart table and the totals.
func (m *Model) View(c ui.C) {
	m.bounds = c.Bounds()
	if m.rangeStale {
		m.rangeStale = false
		m.loadSelected()
	}
	layout.Page(c, m.toolbar, func(c ui.C) {
		ui.Row(c).Grow(1).FillWidth().Children(func() {
			m.chartRail(c)
			ui.Divider(c)
			m.detail(c)
		})
	})
	m.modals(c)
	ui.Toasts(c, &m.toaster)
}

func (m *Model) toolbar(c ui.C) {
	layout.Toolbar(c, func() {
		if ledger.Picker(c, m.ledgers) && m.onLedgerChanged != nil {
			m.onLedgerChanged()
		}
		ui.Divider(c).Height(24)
		datepicker.Picker(c, &m.rangePick, datepicker.Spec{
			Label: "选择分析范围", Start: m.rangeStart, End: m.rangeEnd,
			Grain: m.rangeGrain, Grains: true, Periods: true, Viewport: m.bounds,
			OnGrain: func(grain datepicker.Grain) {
				m.rangeGrain, m.rangeStale = grain, true
			},
			OnRange: func(start, end string) {
				m.rangeStart, m.rangeEnd, m.rangeStale = start, end, true
			},
		})
		ui.Spacer(c)
		if ui.Button(c, "新增图表").Icon(icons.Plus).Clicked() {
			m.openCreate()
		}
	})
}

func (m *Model) chartRail(c ui.C) {
	layout.Rail(c, layout.RailWidth, func(c ui.C) {
		layout.SectionHeader(c, layout.Inset).Children(func() {
			typography.Section(c, "图表")
			ui.Spacer(c)
		})
		if len(m.charts) == 0 {
			emptystate.Notice(c, "暂无图表")
			return
		}
		ui.List(c, &m.list, len(m.charts), m.chartRow).Label("图表").Grow(1)
		if m.list.Changed() {
			index := m.list.Selected()
			if index >= 0 && index < len(m.charts) {
				m.selectedID = m.charts[index].ChartID
				m.loadSelected()
			}
		}
	})
}

func (m *Model) chartRow(row ui.ListRow) {
	theme := row.C.Theme()
	if row.Index >= len(m.charts) {
		return
	}
	chart := m.charts[row.Index]
	row.Element.Height(layout.RowHeight).PadX(layout.BlockGap).Gap(layout.Gap).Items(ui.Center).
		Radius(theme.Metrics.RadiusControl).
		Hover(ui.Look{}.Background(theme.Hover)).
		Focus(ui.Look{}.Ring(2, theme.Ring)).
		Background(theme.Background)
	// The highlight follows the chart the page is showing. The list's own
	// selection is a paint behind when a chart was just created (its row count
	// is read after this paint), so it cannot be the source of truth.
	if chart.ChartID == m.selectedID {
		row.Element.Background(theme.Accent)
	}
	ui.Icon(row.C, icons.GripVertical).Size(16, 16).Color(theme.MutedForeground)
	typography.Body(row.C, chart.Title).Grow(1).Ellipsis()
	if chart.ChartType == chartPie {
		typography.Caption(row.C, "饼图")
	}
	m.chartDelete(row, chart)
}

// chartDeleteSize is the trailing slot of a chart row: the delete key's box while
// the row is lit, and empty space the rest of the time, so the row's text does not
// shift when the key appears.
const chartDeleteSize float32 = 24

// chartDelete is the row's own delete key, quiet until the row is lit — the
// pointer on it, the keyboard on it, or the chart the page is showing — the same
// rule the notes tree's row actions follow. The key names its identity before it
// is declared, so moving the pointer onto the key keeps the row lit: otherwise the
// row would un-hover, the key would vanish under the pointer, and the two would
// flicker until the click never lands.
func (m *Model) chartDelete(row ui.ListRow, chart domain.Chart) {
	theme := row.C.Theme()
	row.C.Key("chart-row-delete-" + chart.ChartID)
	keyID := ui.ID(row.C)
	lit := chart.ChartID == m.selectedID || row.C.Canvas().Hovered() == keyID
	if id := m.list.RowID(row.Index); !id.IsZero() {
		lit = lit || row.C.Canvas().Hovered() == id || row.C.Canvas().FocusVisible() == id
	}
	if !lit {
		ui.Row(row.C).Width(chartDeleteSize).Shrink(0)
		return
	}
	remove := ui.ButtonBase(row.C, "删除图表 "+chart.Title).Size(chartDeleteSize, chartDeleteSize).
		Radius(theme.Metrics.RadiusControl).
		HitWith(keyID, "删除图表 "+chart.Title, gfx.HitOptions{
			Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand,
		}).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Pressed(ui.Look{}.Background(state.Pressed(*theme))).
		Focus(ui.Look{}.Ring(2, theme.Ring)).
		Tooltip("删除图表")
	remove.Children(func() {
		ui.Icon(row.C, icons.Trash2).Size(16, 16).Color(theme.MutedForeground)
	})
	if remove.Clicked() {
		m.askDelete(chart)
	}
}

// ------------------------------------------------------------------ detail

// detail is the chart and its totals panel. The chart takes every pixel the
// panel does not need — it grows with the window instead of sitting in a fixed
// box — so the three columns end on the same line at the bottom.
// detail is the chart and the table under it: the header names the chart, the
// plot takes the height it can use, the table says what the plot draws, and the
// band at the bottom carries the range's totals. The rail and this column end
// on the same line.
func (m *Model) detail(c ui.C) {
	ui.Column(c).Grow(1).FillHeight().Children(func() {
		chart := m.selectedChart()
		if chart == nil {
			emptystate.Notice(c, "选择左侧图表，或点右上角「新增图表」")
			return
		}
		m.header(c, chart)
		if m.loadErr != "" {
			layout.ErrorBanner(c, m.loadErr)
		}
		ui.Column(c).Grow(1).FillWidth().Pad(layout.Inset).Gap(layout.BlockGap).
			Children(func() {
				m.canvas(c, chart)
				m.chartTable(c, chart)
			})
		ui.Divider(c)
		m.footer(c, chart)
	})
}

// header names the chart and carries its own controls. The band is the same
// height as the rail's header, so the two rules under them run across the page
// on one line.
func (m *Model) header(c ui.C, chart *domain.Chart) {
	layout.SectionHeader(c, layout.Inset).Children(func() {
		typography.Title(c, chart.Title).Shrink(1).Ellipsis()
		meta := chartTypeLabel(chart.ChartType)
		if chart.IsPreset {
			meta += " · 预设"
		}
		typography.Caption(c, meta).Shrink(0)
		ui.Spacer(c)
		if chart.ChartType == chartLine {
			m.granularityPick = chart.Granularity
			if m.granularityPick != granularityYear {
				m.granularityPick = granularityMonth
			}
			if selectbox.Select(c, &m.granularityPick, granularityValues[:], func(value string) string {
				if value == granularityYear {
					return "年"
				}
				return "月"
			}).Label("曲线粒度").Disabled(chart.IsPreset).Changed() {
				m.changeGranularity(chart, m.granularityPick)
			}
		} else {
			m.groupControls(c, chart)
		}
		if !chart.IsPreset {
			if ui.Button(c, "重命名").Small().Secondary().Clicked() {
				m.openRename(chart)
			}
		}
	})
}

func (m *Model) groupControls(c ui.C, chart *domain.Chart) {
	m.groupFieldPick = chart.GroupField
	if m.groupFieldPick != groupCategory && m.groupFieldPick != groupTag {
		m.groupFieldPick = groupType
	}
	if selectbox.Select(c, &m.groupFieldPick, groupValues[:], groupLabel).Label("饼图分组").Disabled(chart.IsPreset).Changed() {
		m.changeGrouping(chart, m.groupFieldPick, chart.GroupTransactionType, chart.GroupCategory)
	}
	if m.groupFieldPick != groupType {
		m.groupKindPick = chart.GroupTransactionType
		if !validLineType(m.groupKindPick) {
			m.groupKindPick = "expense"
		}
		if selectbox.Select(c, &m.groupKindPick, lineTypeValues[:], lineTypeLabel).Label("交易类型").Disabled(chart.IsPreset).Changed() {
			m.changeGrouping(chart, m.groupFieldPick, m.groupKindPick, chart.GroupCategory)
		}
		if m.groupFieldPick == groupTag {
			names := m.categoryNames(m.groupKindPick)
			m.categoryPick = chart.GroupCategory
			if !contains(names, m.categoryPick) {
				m.categoryPick = ""
			}
			if selectbox.Select(c, &m.categoryPick, names, nil).Placeholder("选择分类").Label("分类").Disabled(chart.IsPreset).Changed() {
				m.changeGrouping(chart, m.groupFieldPick, m.groupKindPick, m.categoryPick)
			}
		}
	}
}

// ------------------------------------------------------------------ small helpers

func dot(c ui.C, color gfx.Color) {
	ui.Row(c).Size(8, 8).Radius(4).Background(color)
}

func seriesColor(theme gfx.Theme, index int) gfx.Color {
	colors := theme.Chart
	if len(colors) == 0 {
		return theme.Primary
	}
	return colors[index%len(colors)]
}

func pieColor(theme gfx.Theme, index int) gfx.Color {
	if index >= 9 {
		return theme.MutedForeground
	}
	return seriesColor(theme, index)
}

func chartTypeLabel(value string) string {
	if value == chartPie {
		return "饼图"
	}
	return "折线图"
}

func groupLabel(value string) string {
	switch value {
	case groupCategory:
		return "分类"
	case groupTag:
		return "标签"
	}
	return "交易类型"
}

func lineTypeLabel(value string) string {
	for index, stored := range lineTypeValues {
		if stored == value {
			return lineTypeLabels[index]
		}
	}
	return value
}

func validLineType(value string) bool {
	for _, stored := range lineTypeValues {
		if stored == value {
			return true
		}
	}
	return false
}

func contains(values []string, value string) bool {
	for _, one := range values {
		if one == value {
			return true
		}
	}
	return false
}

func (m *Model) categoryNames(kind string) []string {
	names := make([]string, 0)
	for _, category := range m.categories {
		if category.TransactionType == kind {
			names = append(names, category.Name)
		}
	}
	return names
}

func decodeLines(raw string) ([]domain.ChartLine, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var lines []domain.ChartLine
	if err := json.Unmarshal([]byte(raw), &lines); err != nil {
		return nil, err
	}
	return lines, nil
}

func encodeLines(lines []domain.ChartLine) string {
	if len(lines) == 0 {
		return "[]"
	}
	encoded, err := json.Marshal(lines)
	if err != nil {
		return "[]"
	}
	return string(encoded)
}
