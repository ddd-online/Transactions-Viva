package stock

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/datepicker"
	"transactions/internal/components/emptystate"
	"transactions/internal/components/layout"
	"transactions/internal/components/semantic"
	tagchip "transactions/internal/components/tag"
	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
	"transactions/internal/ladderdoc"
	"transactions/internal/stocklimit"
)

// The rung cards' minimums: a card narrower than rungMinWidth starts a new
// column, and a card shorter than rungMinHeight makes the grid scroll as one
// column instead of squeezing its header and its stocks into nothing.
const (
	rungMinWidth  float32 = 280
	rungMinHeight float32 = 140

	// rungHeaderHeight is one card's level row. It is tall enough for the top
	// rung's 24px figure, so every card's rate line and stock list start on the
	// same line even though only the top rung leads with a Metric.
	rungHeaderHeight float32 = 32

	// ladderWindowChrome is what the shell and the page padding take off the
	// window before the rungs see their width: the 204px navigation rail, the
	// 7px card margin and the 32px page inset. Page layout decisions elsewhere
	// use the window width too (the records toolbar wraps below 1020px); a
	// column count needs the content width, so the fixed parts come off here.
	ladderWindowChrome float32 = 243
)

// ladderRequest names one load of the ladder: the date, whether the user forced
// a refresh, and a serial that makes a Reload restart even on the same date.
type ladderRequest struct {
	Date    string
	Refresh bool
	Serial  int
}

// ladderPanel is the 天梯 screen: market data, so it has no account selector.
type ladderPanel struct {

	// pageScroll is the keyboard's handle on this tab's scroller: PageUp and
	// PageDown move it, so the rows below the fold are reachable without a pointer.
	pageScroll layout.PageScroll
	limits     *stocklimit.Service

	date  string
	force bool
	// serial makes Reload (the shell entering the section) refetch even when the
	// date did not change; the request key includes it.
	serial int

	ladder       domain.StockLimitLadder
	have         bool
	pending      bool
	request      ladderRequest
	errorMessage string

	// toaster is the section's toast stack: the export's outcome is a toast,
	// like every other result the section reports.
	toaster *ui.Toaster

	effect *ui.EffectState[domain.StockLimitLadder, ladderRequest]

	// openKey is the copy of the ladder handed to the browser-export effect; a
	// pointer is a comparable effect key whose content does not change.
	openKey    *domain.StockLimitLadder
	openEffect *ui.EffectState[string, *domain.StockLimitLadder]

	pick   datepicker.State
	bounds gfx.Rect

	// view is what the paint reads, worked out when the ladder loads: the board
	// counts and every rung's rows in their order. Building them per frame sorted
	// the whole day again for a page that had not changed.
	docBuilt bool

	// doc is the shared pure document the page and the export both read.
	doc  ladderdoc.Document
	open func(domain.StockLimitLadder) (string, error)
}

func newLadderPanel(limits *stocklimit.Service) *ladderPanel {
	p := &ladderPanel{
		limits: limits,
		date:   latestTradingDay(todayYMD()),
		pick:   datepicker.NewState(),
	}
	p.effect = ui.NewEffectKeyed(func(ctx context.Context, request ladderRequest) (domain.StockLimitLadder, error) {
		if p.limits == nil {
			return domain.StockLimitLadder{}, fmt.Errorf("涨停池数据源未配置")
		}
		return p.limits.Ladder(ctx, request.Date, request.Refresh)
	}).Sequential()
	p.openEffect = ui.NewEffectKeyed(func(_ context.Context, ladder *domain.StockLimitLadder) (string, error) {
		if p.open == nil {
			return "", fmt.Errorf("导出未配置")
		}
		return p.open(*ladder)
	}).Sequential()
	return p
}

// setExporter wires the shell's document writer and opener; the page only
// decides which ladder to export.
func (p *ladderPanel) setExporter(open func(domain.StockLimitLadder) (string, error)) {
	p.open = open
}

// Reload refetches the shown day. The shell calls it when the stock section or
// this tab becomes visible.
func (p *ladderPanel) Reload() {
	today := todayYMD()
	if p.date == "" || p.date > today {
		p.date = latestTradingDay(today)
	}
	p.pick.Open = false
	p.force = false
	p.serial++
	p.request = ladderRequest{}
	p.ladder = domain.StockLimitLadder{}
	p.have = false
	p.docBuilt = false
	p.pending = false
	p.errorMessage = ""
}

// CloseOverlays closes the date picker's panel.
func (p *ladderPanel) CloseOverlays() { p.pick.Open = false }

// View declares the screen.
// Key gives this tab's scroller PageUp and PageDown.
func (p *ladderPanel) Key(event gfx.KeyEvent) gfx.EventResult {
	return p.pageScroll.Key(event)
}

func (p *ladderPanel) View(c ui.C) {
	p.bounds = c.Bounds()
	p.ensure(c)
	p.ensureOpen(c)
	layout.Page(c, p.toolbar, func(c ui.C) {
		p.body(c)
		p.footer(c)
	})
}

func (p *ladderPanel) toolbar(c ui.C) {
	layout.Toolbar(c, func() {
		if ui.Button(c, "前一天").Ghost().Icon(icons.ChevronLeft).IconOnly().Clicked() {
			p.shiftDate(-1)
		}
		datepicker.Picker(c, &p.pick, datepicker.Spec{
			Label: "天梯日期", Start: p.date, End: p.date,
			Grain: datepicker.ByDay, CloseOnPick: true,
			Width: 148, MaxDate: p.today(), Viewport: p.bounds,
			OnRange: func(start, _ string) { p.selectDate(start) },
		})
		next := ui.Button(c, "后一天").Ghost().Icon(icons.ChevronRight).IconOnly().
			Disabled(p.date >= p.today())
		if next.Clicked() {
			p.shiftDate(1)
		}
		ui.Spacer(c)
		typography.Caption(c, p.statusText()).MaxWidth(240).TextEnd().Ellipsis()

		open := ui.Button(c, "以网页打开").Outline().Icon(icons.ExternalLink).
			Disabled(p.pending || !p.have || p.ladder.Status != domain.StockLimitOK || p.ladder.Date != p.date)
		if open.Clicked() {
			p.openPage()
		}
		refresh := ui.Button(c, "刷新").Disabled(p.pending)
		if refresh.Clicked() {
			p.refresh()
		}
	})
}

// ensure declares the network work in an Effect, so painting never waits for it.
func (p *ladderPanel) ensure(c ui.C) {
	if p.limits == nil || !validDay(p.date) {
		return
	}
	request := ladderRequest{Date: p.date, Refresh: p.force, Serial: p.serial}
	if request != p.request {
		p.request = request
		p.pending = true
		p.errorMessage = ""
	}
	ui.Effect(c, p.effect, request)
	if result, err, ok := p.effect.Take(); ok {
		p.pending = false
		if err != nil {
			p.ladder = domain.StockLimitLadder{}
			p.have = false
			p.errorMessage = err.Error()
			return
		}
		p.ladder = result
		p.have = true
		p.errorMessage = ""
		p.buildView()
	}
}

func (p *ladderPanel) ensureOpen(c ui.C) {
	if p.openKey == nil {
		return
	}
	ui.Effect(c, p.openEffect, p.openKey)
	if path, err, ok := p.openEffect.Take(); ok {
		p.openKey = nil
		if err != nil {
			p.notify("以网页打开失败："+err.Error(), "", ui.ToastError)
			return
		}
		p.notify("已以网页打开", path, ui.ToastSuccess)
	}
}

// notify reports a result in the section's toast stack; a test that drives one
// panel alone has no stack, and then nothing is announced.
func (p *ladderPanel) notify(title, description string, kind ui.ToastKind) {
	if p.toaster != nil {
		p.toaster.Show(title, description, kind)
	}
}

func (p *ladderPanel) openPage() {
	if !p.have || p.ladder.Status != domain.StockLimitOK || p.ladder.Date != p.date {
		return
	}
	copied := p.ladder
	p.openKey = &copied
}

func (p *ladderPanel) refresh() {
	p.force = true
	p.serial++
	p.errorMessage = ""
}

func (p *ladderPanel) selectDate(date string) {
	if !validDay(date) || date > todayYMD() || date == p.date {
		return
	}
	p.date = date
	p.force = false
	p.serial++
	p.have = false
	p.ladder = domain.StockLimitLadder{}
	p.errorMessage = ""
}

func (p *ladderPanel) shiftDate(delta int) {
	day, err := time.ParseInLocation("2006-01-02", p.date, time.Local)
	if err != nil {
		return
	}
	next := day.AddDate(0, 0, delta).Format("2006-01-02")
	if next > todayYMD() {
		return
	}
	p.selectDate(next)
}

func (p *ladderPanel) body(c ui.C) {
	switch {
	case p.limits == nil:
		p.noticeState(c, "涨停池数据源未配置")
		return
	case p.errorMessage != "":
		p.errorState(c)
		return
	case !p.have:
		text := "选择一个交易日查看连板天梯"
		if p.pending {
			text = "正在抓取涨停池…"
		}
		p.noticeState(c, text)
		return
	case p.ladder.Status != domain.StockLimitOK:
		title, description := ladderdoc.EmptyCopy(p.ladder)
		p.emptyState(c, title, description)
		return
	}

	ui.Column(c).Grow(1).FillWidth().MinHeight(0).Pad(layout.Inset).Gap(layout.BlockGap).Children(func() {
		p.boards(c)
		if p.doc.PreviousMissing {
			typography.Caption(c, "缺少前一交易日的数据，断板与晋级率暂不计入。")
		}
		p.rungs(c)
	})
}

// buildView arranges the ladder once, for the paints that read it.
func (p *ladderPanel) buildView() {
	p.doc = ladderdoc.Build(p.ladder)
	p.docBuilt = true
}

// ensureView builds the view for a ladder that arrived without one: the page
// builds it when the effect lands, and a test or a restored value may not have.
func (p *ladderPanel) ensureView() {
	if !p.docBuilt || p.doc.Ladder.Date != p.ladder.Date {
		p.buildView()
	}
}

func (p *ladderPanel) boards(c ui.C) {
	p.ensureView()
	boards := p.doc.Boards
	if len(boards) == 0 {
		return
	}
	ui.Flow(c).Gap(layout.ColumnGap).LineGap(4).Items(ui.Center).Children(func() {
		typography.Caption(c, "板块")
		for _, board := range boards {
			board := board
			// The tag takes its whole label: a board's name is never shortened
			// to fit, and the flow wraps whole tags when the line runs out.
			c.Key("board-" + board.Name)
			tagchip.Chip(c, board.Name+" "+strconv.Itoa(board.Count))
		}
	})
}

func (p *ladderPanel) rungs(c ui.C) {
	p.ensureView()
	rungs := p.ladder.Rungs
	if len(rungs) == 0 {
		return
	}
	cols := ladderColumns(c.Bounds().Width - ladderWindowChrome)
	// The rows share the height the page leaves: each card takes its row's
	// height and scrolls its own stocks. The grid only scrolls as a whole when
	// the window is too short to keep a row readable at rungMinHeight.
	p.pageScroll.Area(ui.Scroll(c).Grow(1).FillWidth().MinHeight(0)).Children(func() {
		ui.Column(c).FillWidth().Grow(1).Gap(layout.Gap).Children(func() {
			for start := 0; start < len(rungs); start += cols {
				ui.Row(c).FillWidth().Grow(1).Gap(layout.Gap).Children(func() {
					for index := start; index < start+cols; index++ {
						if index >= len(rungs) {
							ui.Spacer(c).Grow(1).Basis(0)
							continue
						}
						rung := rungs[index]
						c.Key("rung-" + strconv.Itoa(rung.Level))
						p.rung(c, rung)
					}
				})
			}
		})
	})
}

// ladderColumns is how many rung cards fit side by side: one per 280px of
// content with the shared gap between them, the rule the Grid used to apply.
func ladderColumns(width float32) int {
	if width <= 0 {
		return 1
	}
	return max(1, int((width+layout.Gap)/(rungMinWidth+layout.Gap)))
}

func (p *ladderPanel) rung(c ui.C, rung domain.StockLimitRung) {
	theme := c.Theme()
	info, ok := p.doc.Rung(rung.Level)
	if !ok {
		return
	}
	isTop := info.Top
	// The card fills its row; the level and its rate stay put while the stocks
	// below scroll. rungMinHeight is what keeps that header readable when the
	// window cannot give every row a full share.
	column := ui.Column(c).Grow(1).Basis(0).FillHeight().MinHeight(rungMinHeight).
		Background(theme.Card).Border(1, theme.Border).Radius(8).Pad(8).Gap(4)
	column.Children(func() {
		ui.Row(c).Height(rungHeaderHeight).FillWidth().Items(ui.Baseline).Gap(12).
			Children(func() {
				// The level and its unit are one word: the unit keeps the number's
				// own gap, so the card reads "1 板" rather than three items of equal
				// weight. The count that follows is the other kind of fact — how many
				// stocks the rung holds — so it gets a wider gap and its measure word,
				// the way every rail on the page counts what it lists.
				ui.Row(c).Gap(4).Items(ui.Baseline).Children(func() {
					// The level is the ladder's height: the top rung is the page's one
					// large figure, every other rung reads at the grid's figure size.
					if isTop {
						typography.Metric(c, strconv.Itoa(info.Level))
					} else {
						typography.Figure(c, strconv.Itoa(info.Level))
					}
					ui.Text(c, "板").FontSize(typography.SizeCaption).Muted()
				})
				if info.Count > 0 {
					ui.Text(c, strconv.Itoa(info.Count)+" 只").
						FontSize(typography.SizeCaption).Muted().Mono()
				}
			})
		typography.Caption(c, info.RateText())
		ui.Divider(c)
		ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
			for index := range info.Rows {
				row := info.Rows[index]
				if index > 0 {
					ui.Divider(c)
				}
				prefix := "limit-"
				if row.Broken {
					prefix = "broken-"
				}
				c.Key(prefix + row.Code)
				p.row(c, row)
			}
		})
	})
}

func (p *ladderPanel) row(c ui.C, row ladderdoc.Row) {
	theme := c.Theme()
	column := ui.Column(c).FillWidth().PadSides(8, 8, 6, 6).Gap(2)
	if !row.Broken {
		column = column.Background(semantic.Wash(semantic.Expense(*theme))).Radius(4)
	}
	column.Children(func() {
		ui.Row(c).FillWidth().Items(ui.Center).Gap(6).Children(func() {
			name := ui.Text(c, row.Name).FontSize(typography.SizeBody).
				Ellipsis().Grow(1)
			if row.Broken {
				name.Muted()
			}
			if row.Price != "" {
				priceText := ui.Text(c, row.Price).FontSize(typography.SizeCaption).Mono()
				if row.Broken {
					priceText.Muted()
				}
			}
			copyableCode(c, row.Code, p.toaster)
			ui.Text(c, row.Seal).FontSize(typography.SizeCaption).Mono().Muted()
		})
		p.rowTags(c, row)
	})
}

func (p *ladderPanel) rowTags(c ui.C, row ladderdoc.Row) {
	theme := c.Theme()
	tags := row.Tags()
	if row.Board == "" && len(tags) == 0 {
		return
	}
	// The industry stays at the left edge and the tags close the row on the
	// right. The tags keep their flow so a card too narrow for one line wraps
	// them whole instead of clipping them.
	ui.Row(c).FillWidth().Items(ui.Center).Gap(4).Children(func() {
		if row.Board != "" {
			typography.Caption(c, row.Board)
		}
		if len(tags) == 0 {
			return
		}
		ui.Flow(c).Grow(1).Justify(ui.End).Gap(4).LineGap(3).Items(ui.Center).Children(func() {
			for _, tag := range tags {
				style := tag.Kind.Style()
				foreground, background := ladderTagColors(*theme, style.Tone)
				ladderTag(c, tag.Text, foreground, background, style.Mono)
			}
		})
	})
}

func ladderTag(c ui.C, text string, foreground, background gfx.Color, mono bool) {
	tag := ui.Text(c, text).FontSize(typography.SizeCaption).Color(foreground).
		Background(background).PadSides(1, 5, 1, 5).Radius(3)
	if mono {
		tag.Mono()
	}
}

// ladderTagColors maps a tag's shared tone to the page's theme colors. The HTML
// export maps the same tone to a CSS class.
func ladderTagColors(theme gfx.Theme, tone ladderdoc.TagTone) (gfx.Color, gfx.Color) {
	switch tone {
	case ladderdoc.ToneWord:
		color := semantic.Expense(theme)
		return color, semantic.Tint(color)
	case ladderdoc.ToneHot:
		color := semantic.Outlier(theme)
		return color, semantic.Tint(color)
	case ladderdoc.ToneOff:
		return theme.MutedForeground, theme.Muted
	case ladderdoc.ToneUp:
		color := semantic.Expense(theme)
		return color, semantic.Tint(color)
	case ladderdoc.ToneDown:
		color := semantic.Income(theme)
		return color, semantic.Tint(color)
	}
	color := theme.MutedForeground
	return color, semantic.Tint(color)
}

func (p *ladderPanel) footer(c ui.C) {
	limit, previous := "—", ""
	maxLevel, topName := "—", ""
	rate, promoted := "—", ""
	broken := "—"
	if p.have && p.ladder.Status == domain.StockLimitOK {
		p.ensureView()
		summary := p.doc.Summary
		limit, previous = summary.Limit, summary.Previous
		maxLevel, topName = summary.MaxLevel, summary.TopName
		rate, promoted = summary.Rate, summary.Promoted
		broken = summary.Broken
	}
	theme := c.Theme()
	layout.Footer(c, true, func() {
		layout.Reading(c, "涨停", limit, previous, theme.Foreground)
		layout.Reading(c, "空间板", maxLevel, topName, theme.Foreground)
		layout.Reading(c, "晋级率", rate, promoted, theme.Foreground)
		layout.Reading(c, "断板", broken, "", theme.Foreground)
	})
}

func (p *ladderPanel) statusText() string {
	if p.limits == nil {
		return "涨停池数据源未配置"
	}
	if p.errorMessage != "" {
		return "读取涨停池失败"
	}
	if p.pending {
		if p.have {
			return "刷新中…"
		}
		return "正在抓取…"
	}
	if !p.have {
		return "选择交易日查看"
	}
	p.ensureView()
	return p.doc.StatusText
}

func (p *ladderPanel) errorState(c ui.C) {
	ui.Column(c).Grow(1).FillWidth().Pad(layout.Inset).Center().Gap(layout.Gap).Children(func() {
		typography.BodyParagraph(c, p.errorMessage, 3).Color(c.Theme().Danger).TextCenter()
		if ui.Button(c, "重试").Outline().Clicked() {
			p.refresh()
		}
	})
}

func (p *ladderPanel) noticeState(c ui.C, text string) {
	if p.pending && !p.have {
		// The first fetch has nothing to show yet; a spinner says the page is
		// working instead of leaving a sentence in the middle of a blank area.
		ui.Column(c).Grow(1).FillWidth().Center().Gap(12).Children(func() {
			// A Spinner paints its own colors: it takes a size, not a color.
			ui.Spinner(c).Size(20, 20)
			typography.Body(c, text).Muted().TextCenter()
		})
		return
	}
	emptystate.Notice(c, text)
}

func (p *ladderPanel) emptyState(c ui.C, title, description string) {
	emptystate.Page(c, &icons.ChartCandlestick, title, description, nil)
}

func (p *ladderPanel) today() string { return todayYMD() }

func todayYMD() string { return time.Now().Format("2006-01-02") }

func validDay(date string) bool {
	_, err := time.ParseInLocation("2006-01-02", date, time.Local)
	return err == nil
}

// latestTradingDay moves a weekend date back to Friday; a weekday is unchanged.
func latestTradingDay(date string) string {
	day, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return date
	}
	for day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
		day = day.AddDate(0, 0, -1)
	}
	return day.Format("2006-01-02")
}
