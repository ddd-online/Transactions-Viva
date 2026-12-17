package stock

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/inputtag"

	"transactions/internal/components/datepicker"
	"transactions/internal/components/emptystate"
	"transactions/internal/components/layout"
	"transactions/internal/components/selectbox"
	"transactions/internal/components/state"
	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
)

// watchRepository is the 观察 page's own seam: the list, its tags, one stock's
// notes and the writes both ask for. The positions and trades are the account
// picture the card's 持仓中 mark is read from — a reading aid, not watchlist
// data. The workspace satisfies it; a test hands the panel a fake with exactly
// these methods.
type watchRepository interface {
	StockWatches(ctx context.Context, accountID string) ([]domain.StockWatch, error)
	StockWatchGroups(ctx context.Context, accountID string) ([]domain.StockWatchGroup, error)
	StockWatchNotes(ctx context.Context, accountID, stockCode string) ([]domain.StockWatchNote, error)
	StockPositions(ctx context.Context, accountID string) ([]domain.StockPosition, error)
	StockTrades(ctx context.Context, accountID string) ([]domain.StockTrade, error)
	AddStockWatch(ctx context.Context, accountID, stockCode, stockName, reason, groupName string, refPriceMilli *int64) (domain.StockWatch, error)
	SetStockWatchTags(ctx context.Context, accountID, stockCode string, tags []string) error
	UpdateStockWatchReason(ctx context.Context, accountID, stockCode, reason string) error
	UpdateStockWatchGainStart(ctx context.Context, accountID, stockCode, date string, priceMilli int64) error
	MoveStockWatch(ctx context.Context, accountID, stockCode, groupID string) error
	RenameStockWatchGroup(ctx context.Context, accountID, groupID, name string) (domain.StockWatchGroup, error)
	DeleteStockWatchGroup(ctx context.Context, accountID, groupID string) error
	RemoveStockWatch(ctx context.Context, accountID, stockCode string) error
	SaveStockWatchNote(ctx context.Context, accountID, stockCode, noteDate, text string) (domain.StockWatchNote, error)
	MoveStockWatchNote(ctx context.Context, accountID, stockCode, fromDate, toDate, text string) error
	DeleteStockWatchNote(ctx context.Context, accountID, stockCode, noteDate string) error
}

// watchPanel is the 观察 screen: the account's watchlist in a 280 px rail and
// the chosen stock's day-by-day notes beside it. It is a lighter screen than
// 记录: a watched stock has no rounds, no ledger and no curve, only the reason
// it is being watched and one note per day. Each input is one modal over the
// screen — adding a stock, one day's note, the reason — and removing a stock
// asks in its own, because that takes the notes with it.
type watchPanel struct {
	repo     watchRepository
	accounts *accountStore
	feed     *quoteFeed
	toaster  *ui.Toaster
	onChange func()
	// book is where the cards' 持仓中 mark is read from: the section's one
	// cached account picture, or the watch seam's own positions and trades when
	// the screen is driven alone.
	book func() (*stockBook, error)
	// held is the codes the account still holds, keyed for the rail's mark.
	held map[string]bool
	// onOpenPosition is the jump a held stock's name makes: the section shows
	// that stock on 账户 › 持仓. A nil callback leaves the name inert, as it is
	// for a panel a test drives on its own.
	onOpenPosition func(code string)
	// pageScroll is the keyboard's handle on the rail: PageUp and PageDown.
	pageScroll layout.PageScroll

	watches  []domain.StockWatch
	groups   []domain.StockWatchGroup
	notes    []domain.StockWatchNote
	selected string
	// collapsed is the groups folded shut, keyed by group id; the default group
	// is "". The fold is a reading aid, not data, so it lives for the run only.
	collapsed map[string]bool

	errorMessage string

	// add is the 添加观察 dialog: the code, the name the quote source filled or
	// the user typed, and the one sentence saying why.
	add       dialog
	addReason string
	// addPair is the dialog's 股票代码 / 股票名称 pair: each side fills the
	// other in, and a field the person typed wins.
	addPair *namePair
	// addQuote fetches the price of the code being added while the dialog is
	// open: the basket only carries codes some page already shows, so a code just
	// typed has no quote, and the default 自起始 reading needs the price it was
	// added at. The fetch never blocks the add: no answer by the time 添加 is
	// pressed means the row goes in without a reference price.
	addQuote     *ui.EffectState[watchQuoteResult, watchQuoteRequest]
	addQuoteDone string
	addQuoteRef  *int64
	// addGroup is the 分组 field: a group name the list has, or a new one to
	// create with this stock. addGroups is what that field offers, which has to
	// include the new name the moment it is typed or the field paints blank.
	addGroup  string
	addGroups []string

	// tagInput is the detail's 观察标签 field. The names are typed there, so the
	// account keeps no tag list; the field's text is reset when the chosen
	// stock changes. tagReject is the sentence under the field while the name it
	// refused is still in it, and tagRejectFor is that name.
	tagInput     *inputtag.InputTag
	tagReject    string
	tagRejectFor string

	// note is the 观察笔记 dialog: the day it edits and that day's text. The
	// date field picks the day being edited, so a written note is never silently
	// re-keyed to another day by moving the field.
	note     dialog
	noteDate string
	noteText string
	notePick datepicker.State
	// movePick is the 改日期 field in that dialog's footer: the day a written
	// note moves to. A pick is the whole move — the field replaced the 420
	// dialog that used to ask the same day a second time, so re-dating stays in
	// the one window the note was already open in.
	movePick datepicker.State

	reason     dialog
	reasonText string

	// gainStart is the 涨幅起始日期 dialog: the day the card's gain starts and
	// the close that anchors it. It can open from a card's menu or from the
	// detail's 起始 line.
	gainStart dialog
	gainCode  string
	gainDate  string
	gainPick  datepicker.State
	gainQuote *ui.EffectState[watchGainQuoteResult, watchGainQuoteRequest]
	// gainQuoteKey is the day whose close the dialog currently holds; until the
	// fetch answers it is empty and the dialog says it is reading.
	gainQuoteKey  string
	gainPrice     *int64
	gainBarDate   string
	gainFetchFail bool

	remove      dialog
	removeCode  string
	removeCount int

	// groupName / groupRemove are the two commands on a custom group's header.
	groupRename      dialog
	groupNameID      string
	groupDraft       string
	groupRemove      dialog
	groupRemoveID    string
	groupRemoveName  string
	groupRemoveCount int

	// overlays is every modal this screen can open.
	overlays dialogGroup
}

const (
	// watchNoteDateWidth is the fixed date column of a note row, the same one
	// the 每日复盘 rows use. A date is 84 px of monospace; 88 leaves it the room
	// a tenth character needs, and the column is Shrink(0) so a long note never
	// borrows from it — a squeezed date clips its last digit, which reads as a
	// stray mark beside the day.
	watchNoteDateWidth float32 = 88
	// watchMoveWidth is the 改日期 field's width: the three characters of its
	// label and the padding a button of that size carries, measured so the footer
	// reads as one row of controls rather than a stretched field. It is not the
	// picker's default width, which fits a whole date range.
	watchMoveWidth float32 = 72
	// watchDefaultGroupName names the group an empty group id points at: a fixed
	// first section that is not a record and cannot be renamed or removed.
	watchDefaultGroupName = "默认分组"
	// watchListPad is the rail's own horizontal padding around its cards.
	watchListPad float32 = 4
	// watchTagRowWidth is a card's content width: the fixed rail minus the
	// list's side padding and the card's padding on both sides.
	watchTagRowWidth = layout.RailWidth - 2*watchListPad - 2*layout.BlockGap
	// watchTagGap separates chips on the card's one tag line and the ellipsis
	// that stands for the tags that did not fit.
	watchTagGap float32 = 6
	// watchTagSlack absorbs a rounding difference between the measured width of
	// a chip and the width the layout gives it.
	watchTagSlack float32 = 1
	// watchSelfWidth is the fixed cell the card's 自起始 reading ends at: a
	// fixed cell is what keeps the label beside it in the same place on every
	// card. It holds about eight mono characters, which is what a percentage
	// reads as; the ninth would tighten the card's first reading.
	watchSelfWidth float32 = 64
	// watchTagRowHeight is one line of tag chips: the caption line (size + 7)
	// plus the chip's 2px padding above and below. Every card reserves it, so a
	// stock with no tags is as tall as one that has them; chips that do not fit
	// fold into an ellipsis instead of growing the card.
	watchTagRowHeight = typography.SizeCaption + 7 + 4
)

func newWatchPanel(accounts *accountStore, feed *quoteFeed) *watchPanel {
	p := &watchPanel{
		accounts: accounts, feed: feed,
		notePick: datepicker.NewState(), movePick: datepicker.NewState(),
		gainPick:  datepicker.NewState(),
		collapsed: map[string]bool{},
		tagInput:  inputtag.New(),
	}
	p.addPair = newNamePair(feed, "watch")
	p.overlays.add(&p.add, &p.note, &p.reason, &p.gainStart, &p.remove, &p.groupRename, &p.groupRemove)
	p.addQuote = ui.NewEffectKeyed(func(ctx context.Context, request watchQuoteRequest) (watchQuoteResult, error) {
		result := watchQuoteResult{Code: request.Code}
		if !p.feed.available() {
			return result, nil
		}
		quotes, err := p.feed.fetcher.Quotes(ctx, []string{request.Code})
		if err != nil {
			return result, nil
		}
		if quote, ok := quotes[request.Code]; ok && quote.LatestPrice > 0 {
			result.Price, result.OK = quote.LatestPrice, true
		}
		return result, nil
	}).Sequential()
	p.gainQuote = ui.NewEffectKeyed(func(ctx context.Context, request watchGainQuoteRequest) (watchGainQuoteResult, error) {
		result := watchGainQuoteResult{Key: request.Key, Code: request.Code, Date: request.Date}
		if p.feed == nil {
			return result, nil
		}
		if close, ok := p.feed.closeOn(ctx, request.Code, request.Date); ok {
			result.ActualDate, result.PriceMilli, result.OK = close.Date, close.PriceMilli, true
		}
		return result, nil
	}).Sequential()
	return p
}

// watchQuoteRequest / watchQuoteResult are the one-off price fetch a new watch
// starts: OK false when the source had no price, which means no reference price
// is recorded at all.
type watchQuoteRequest struct{ Code string }

type watchQuoteResult struct {
	Code  string
	Price int64
	OK    bool
}

// watchGainQuoteRequest / watchGainQuoteResult are the one-off daily-close
// fetch behind the 涨幅起始日期 dialog. A source without history or a day
// without a bar is OK false, which keeps the date unsaved.
type watchGainQuoteRequest struct {
	Key  string
	Code string
	Date string
}

type watchGainQuoteResult struct {
	Key        string
	Code       string
	Date       string
	ActualDate string
	PriceMilli int64
	OK         bool
}

// setRepository connects the panel to a workspace and reads the active account.
func (p *watchPanel) setRepository(repo watchRepository) {
	p.repo = repo
	p.book = nil
	if repo != nil {
		p.book = func() (*stockBook, error) {
			return loadStockBook(context.Background(), p.active(), stockBookSource{
				positions: repo.StockPositions,
				trades:    repo.StockTrades,
			})
		}
	}
	p.CloseOverlays()
	p.watches, p.notes, p.selected = nil, nil, ""
	p.held = nil
	p.tagInput = inputtag.New()
	p.tagReject, p.tagRejectFor = "", ""
	p.Reload()
}

func (p *watchPanel) active() string {
	if p.accounts == nil {
		return ""
	}
	return p.accounts.activeID()
}

// Reload rereads the account's watchlist, keeps the chosen stock when it
// survived, and loads its notes.
func (p *watchPanel) Reload() {
	p.errorMessage = ""
	p.held = nil
	if p.repo == nil || p.active() == "" {
		p.watches, p.groups, p.notes, p.selected = nil, nil, nil, ""
		return
	}
	items, err := p.repo.StockWatches(context.Background(), p.active())
	if err != nil {
		p.errorMessage = err.Error()
		return
	}
	groups, err := p.repo.StockWatchGroups(context.Background(), p.active())
	if err != nil {
		p.errorMessage = err.Error()
		return
	}
	p.watches, p.groups = items, groups
	p.held = p.heldCodes()
	if !p.isWatched(p.selected) {
		p.selected = ""
		if len(items) > 0 {
			p.selected = items[0].StockCode
		}
	}
	p.loadNotes()
}

// heldCodes reads the codes the account still holds, keyed for the rail's mark.
// The mark is a reading aid on the card, not data: a book that cannot be read
// leaves every stock unmarked rather than replacing the watchlist with an error.
func (p *watchPanel) heldCodes() map[string]bool {
	if p.book == nil {
		return nil
	}
	book, err := p.book()
	if err != nil {
		return nil
	}
	held := make(map[string]bool, len(book.held))
	for _, position := range book.held {
		held[position.StockCode] = true
	}
	return held
}

// loadNotes reads the chosen stock's notes. The list is small and the screen
// reads it whole, newest day first; the store orders it.
func (p *watchPanel) loadNotes() {
	p.notes = nil
	if p.repo == nil || p.active() == "" || p.selected == "" {
		return
	}
	notes, err := p.repo.StockWatchNotes(context.Background(), p.active(), p.selected)
	if err != nil {
		p.errorMessage = err.Error()
		return
	}
	p.notes = notes
}

// View declares the screen: the toolbar, the rail and the chosen stock, then its
// dialogs.
func (p *watchPanel) View(c ui.C) {
	if p.active() == "" || p.repo == nil {
		emptyAccountPage(c)
		return
	}
	// A typed name fills the code and a typed code fills the name: the dialog
	// accepts whichever one the person remembers.
	p.addPair.ensure(c)
	p.ensureAddQuote(c)
	p.ensureGainQuote(c)
	layout.Page(c, p.toolbar, p.body)
	p.addDialog(c)
	p.noteDialog(c)
	p.reasonDialog(c)
	p.gainDialog(c)
	p.removeDialog(c)
	p.groupNameDialog(c)
	p.groupRemoveDialog(c)
}

// toolbar is the shared band: the account at the leading edge, the one action
// that starts a watchlist at the trailing edge.
func (p *watchPanel) toolbar(c ui.C) {
	layout.Toolbar(c, func() {
		if p.accounts.picker(c) {
			p.CloseOverlays()
			if p.onChange != nil {
				p.onChange()
			} else {
				p.Reload()
			}
			return
		}
		ui.Spacer(c)
		if ui.Button(c, "添加观察").Clicked() {
			p.openAdd()
		}
	})
}

// body is the two columns: the watchlist rail, a hairline, the chosen stock.
func (p *watchPanel) body(c ui.C) {
	if p.errorMessage != "" {
		layout.ErrorBanner(c, p.errorMessage)
	}
	ui.Row(c).Grow(1).Children(func() {
		p.rail(c)
		ui.Divider(c)
		p.detail(c)
	})
}

// rail is the 280 px watchlist: the default group first, then the account's own
// groups in the order they were made, each folded or unfolded by its header.
func (p *watchPanel) rail(c ui.C) {
	layout.Rail(c, layout.RailWidth, func(c ui.C) {
		layout.SectionHeader(c, layout.Inset).Children(func() {
			typography.Section(c, "观察中")
			layout.SectionCount(c, strconv.Itoa(len(p.watches))+" 只")
			ui.Spacer(c)
		})
		if len(p.watches) == 0 && len(p.groups) == 0 {
			emptystate.Notice(c, "还没有观察的股票")
			return
		}
		p.pageScroll.Area(ui.Scroll(c).Grow(1)).Children(func() {
			// 4 px either side: the cards' own 12 px padding then lines their
			// text up with the 16 px header, and their wash ends where the
			// header's text does.
			ui.Column(c).Gap(6).Pad(watchListPad).Children(func() {
				p.group(c, domain.StockWatchGroup{Name: watchDefaultGroupName})
				for _, group := range p.groups {
					p.group(c, group)
				}
			})
		})
	})
}

// group is one section of the rail: a header that folds it, then its cards. The
// default group has no commands; a custom one can be renamed or deleted from the
// header's context menu.
func (p *watchPanel) group(c ui.C, group domain.StockWatchGroup) {
	theme := c.Theme()
	items := p.watchesIn(group.ID)
	collapsed := p.collapsed[group.ID]
	label := "收起分组 " + group.Name
	if collapsed {
		label = "展开分组 " + group.Name
	}
	header := ui.Row(c.Key("group-"+group.ID)).FillWidth().Height(32).
		PadX(layout.BlockGap).Gap(6).Items(ui.Center).
		Radius(theme.Metrics.RadiusControl).
		HitWith(ui.ID(c), label, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand}).
		Hover(ui.Look{}.Background(theme.Hover)).
		Focus(ui.Look{}.Ring(2, theme.Ring))
	header.Children(func() {
		icon := icons.ChevronRight
		if !collapsed {
			icon = icons.ChevronDown
		}
		ui.Icon(c, icon).Size(14, 14).Color(theme.MutedForeground)
		// One step up from the caption it was: a group has to outrank the
		// notes' small labels, and stay lighter than the 14/600 card names.
		typography.Body(c, group.Name).Grow(1).Ellipsis()
		layout.SectionCount(c, strconv.Itoa(len(items))+" 只")
	})
	if group.ID != "" {
		ui.ContextMenu(c, header, func(items *ui.MenuItems) {
			if items.Item("重命名分组").Clicked() {
				p.openGroupName(group)
			}
			if items.Item("删除分组").Destructive().Clicked() {
				p.askRemoveGroup(group, len(p.watchesIn(group.ID)))
			}
		})
	}
	if header.Clicked() {
		p.collapsed[group.ID] = !collapsed
	}
	if collapsed {
		return
	}
	if len(items) == 0 {
		typography.Caption(c, "还没有股票").Muted().PadX(layout.Gap).PadY(6)
		return
	}
	ui.Column(c).Gap(4).PadTop(4).PadBottom(2).Children(func() {
		for _, watch := range items {
			p.card(c, watch)
		}
	})
}

// watchesIn is the group's stocks, newest first: the list's own order already
// runs that way.
func (p *watchPanel) watchesIn(groupID string) []*domain.StockWatch {
	items := make([]*domain.StockWatch, 0, len(p.watches))
	for index := range p.watches {
		if p.watches[index].GroupID == groupID {
			items = append(items, &p.watches[index])
		}
	}
	return items
}

// card is one watched stock: what it is, what it costs now, and the 观察标签 it
// carries. Its commands are its context menu, as the 心得 rows and the 记录
// tables do; the card itself only chooses the stock.
func (p *watchPanel) card(c ui.C, watch *domain.StockWatch) {
	theme := c.Theme()
	selected := watch.StockCode == p.selected
	quote, hasQuote := p.feed.quote(watch.StockCode)
	knownQuote := hasQuote && quote.LatestPrice > 0

	name := watch.StockName
	if strings.TrimSpace(name) == "" || strings.TrimSpace(name) == watch.StockCode {
		name = watch.StockCode
	} else {
		name = strings.TrimSpace(name)
	}
	priceText, changeText, selfText := "—", "", "—"
	var changeValue int64
	if knownQuote {
		priceText = domain.MilliToYuan(quote.LatestPrice)
		changeValue = quote.LatestPrice - quote.PrevClose
		if percent := domain.QuoteChangePercent(quote.LatestPrice, quote.PrevClose); percent != nil {
			changeText = positionsSignedPercent(percent)
		}
	}
	gainValue, gainPercent := watchGain(watch, quote, knownQuote)
	if gainPercent != nil {
		selfText = positionsSignedPercent(gainPercent)
	}

	// The accessible name of a stock with no name yet is the code alone: spelling
	// it twice reads like a bug to a screen reader too. A held stock says so in
	// its name, the same words its badge shows.
	hitLabel := name
	if name != watch.StockCode {
		hitLabel = name + " " + watch.StockCode
	}
	if p.held[watch.StockCode] {
		hitLabel += " 持仓中"
	}
	card := ui.Column(c.Key(watch.StockCode)).FillWidth().
		Pad(layout.BlockGap).Gap(4).
		Radius(theme.Metrics.RadiusControl).
		HitWith(ui.ID(c), hitLabel, gfx.HitOptions{
			Cursor: gfx.PointerCursorHand, Selected: selected,
		}).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Focus(ui.Look{}.Ring(2, theme.Ring))
	if selected {
		card = card.Background(state.Selected(*theme))
	}
	// MutedForeground on the selected wash is 4.24:1, so the card's own small
	// text lifts to the foreground while the row is chosen.
	label := theme.MutedForeground
	if selected {
		label = theme.Foreground
	}
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(6).Items(ui.Center).Children(func() {
			// The name's words grow the row; the name itself stays as wide as
			// what it wrote, so a held stock's hover wash marks the words and
			// not the empty run out to the code.
			ui.Row(c).Grow(1).MinWidth(0).Items(ui.Center).Children(func() {
				p.watchName(c, watch, name, typography.BodyStrong(c, name).Ellipsis())
			})
			// A stock with no name yet is its code: printing the code twice
			// reads like a bug.
			if name != watch.StockCode {
				typography.Caption(c, watch.StockCode).Mono().Color(label)
			}
			if p.held[watch.StockCode] {
				watchHeldMark(c)
			}
		})
		// The 自起始 reading sits in a fixed cell at the card's right edge, so
		// its label holds the same position on every card whatever the number
		// is wide.
		ui.Row(c).FillWidth().Gap(6).Items(ui.Baseline).Children(func() {
			ui.Text(c, "现价").FontSize(typography.SizeCaption).Color(label)
			ui.Text(c, priceText).FontSize(typography.SizeBody).Mono()
			if changeText != "" {
				ui.Text(c, changeText).FontSize(typography.SizeCaption).
					Mono().Color(pnlColor(*theme, changeValue))
			}
			ui.Spacer(c)
			ui.Text(c, "自起始").FontSize(typography.SizeCaption).Color(label)
			self := ui.Text(c, selfText).FontSize(typography.SizeBody).Mono().
				Width(watchSelfWidth).TextEnd()
			if gainPercent != nil {
				self.Color(pnlColor(*theme, gainValue))
			}
		})
		// The card's last line is the 观察标签 it carries: what the stock is
		// being watched as. The line holds its one-chip height even with no tags,
		// and stays one line: tags that do not fit end in an ellipsis.
		p.cardTags(c, watch.Tags)
	})
	ui.ContextMenu(c, card, func(items *ui.MenuItems) {
		if items.Item("写今日").Clicked() {
			p.openToday()
		}
		if items.Item("设置涨幅起始日期").Clicked() {
			p.openGainStart(watch)
		}
		if items.Item("复制股票代码").Clicked() {
			copyStockCode(watch.StockCode, p.toaster)
		}
		items.Sub("移到分组", func(sub *ui.MenuItems) {
			current := watch.GroupID
			if item := sub.Item(watchDefaultGroupName).Checked(current == ""); item.Clicked() && current != "" {
				p.moveWatch(watch.StockCode, "")
			}
			for _, group := range p.groups {
				item := sub.Item(group.Name).Checked(current == group.ID)
				if item.Clicked() && current != group.ID {
					p.moveWatch(watch.StockCode, group.ID)
				}
			}
		})
		items.Separator()
		if items.Item("移除观察").Destructive().Clicked() {
			p.askRemove(watch)
		}
	})
	if card.Clicked() {
		p.selectWatch(watch.StockCode)
	}
}

// selectWatch chooses a stock and shows its notes. A dialog belongs to the stock
// it was opened for, so choosing another one closes it rather than letting a
// note land on the wrong stock.
func (p *watchPanel) selectWatch(code string) {
	if code == p.selected {
		return
	}
	p.CloseOverlays()
	p.tagInput = inputtag.New()
	p.tagReject, p.tagRejectFor = "", ""
	p.selected = code
	p.loadNotes()
}

// detail is the right column: the chosen stock's header, the reason it is being
// watched, then its notes.
func (p *watchPanel) detail(c ui.C) {
	watch := p.selectedWatch()
	ui.Column(c).Grow(1).FillHeight().MinWidth(0).Children(func() {
		if watch == nil {
			emptystate.Page(c, &icons.ChartCandlestick, "还没有观察的股票",
				"在持仓、已清仓或明细里右键一只股票，也可以在这里添加。", func() {
					if ui.Button(c, "添加观察").Clicked() {
						p.openAdd()
					}
				})
			return
		}
		p.header(c, watch)
		p.facts(c, watch)
		ui.Divider(c)
		p.notesSection(c, watch)
	})
}

// header is the 44 px band: the stock, and what it costs today.
func (p *watchPanel) header(c ui.C, watch *domain.StockWatch) {
	theme := c.Theme()
	quote, hasQuote := p.feed.quote(watch.StockCode)
	knownQuote := hasQuote && quote.LatestPrice > 0
	name := watch.StockName
	if strings.TrimSpace(name) == "" || strings.TrimSpace(name) == watch.StockCode {
		name = watch.StockCode
	}
	priceText, changeText := "—", ""
	var changeValue int64
	if knownQuote {
		priceText = domain.MilliToYuan(quote.LatestPrice)
		changeValue = quote.LatestPrice - quote.PrevClose
		if percent := domain.QuoteChangePercent(quote.LatestPrice, quote.PrevClose); percent != nil {
			changeText = positionsSignedPercent(percent)
		}
	}
	layout.SectionHeader(c, layout.Inset).Children(func() {
		if name == watch.StockCode {
			// No name yet: the code is the header's title, and it is still the
			// copy target it is everywhere else.
			copyableFigure(c, name, p.toaster)
		} else {
			typography.Section(c, name).Ellipsis()
			copyableCode(c, watch.StockCode, p.toaster)
		}
		if p.held[watch.StockCode] {
			watchHeldMark(c)
		}
		ui.Spacer(c)
		// No price, no reading: a bare dash beside the name says nothing the
		// card's 现价 does not already say.
		if !knownQuote {
			return
		}
		ui.Text(c, priceText).FontSize(typography.SizeBody).Mono()
		if changeText != "" {
			ui.Text(c, changeText).FontSize(typography.SizeBody).Mono().
				Color(pnlColor(*theme, changeValue))
		}
	})
}

// facts is the quiet line under the header: the day the stock joined the list,
// the day its gain starts, how far it has moved since, and the one sentence
// saying why.
func (p *watchPanel) facts(c ui.C, watch *domain.StockWatch) {
	theme := c.Theme()
	quote, hasQuote := p.feed.quote(watch.StockCode)
	knownQuote := hasQuote && quote.LatestPrice > 0
	startDate, _ := watchGainStart(watch)
	gainValue, gainPercent := watchGain(watch, quote, knownQuote)
	selfText := "—"
	var selfValue int64
	if gainPercent != nil {
		selfValue = gainValue
		selfText = positionsSignedPercent(gainPercent)
	}
	ui.Column(c).FillWidth().PadX(layout.Inset).PadBottom(layout.BlockGap).Gap(4).Children(func() {
		// The facts are one quiet line: the day it joined, the day its gain
		// starts, and how far it has moved since. The action for the start day
		// rides on the same line.
		ui.Row(c).FillWidth().Gap(layout.Gap).Items(ui.Center).Children(func() {
			typography.Caption(c, watchJoined(watch.AddedAt)).Muted()
			typography.Caption(c, watchGainStartLabel(startDate)).Muted()
			ui.Text(c, selfText).FontSize(typography.SizeCaption).Mono().
				Color(pnlColor(*theme, selfValue))
			ui.Spacer(c)
			if ui.Button(c, "改起始日").Small().Secondary().Clicked() {
				p.openGainStart(watch)
			}
		})
		reason := strings.TrimSpace(watch.Reason)
		filled := reason != ""
		if !filled {
			reason = "还没写关注理由"
		}
		// The reason is one line, so the line itself opens the editor; its
		// button sits at the same line's end, where the eye pairs it with the
		// sentence it changes.
		row := ui.Row(c.Key("reason")).FillWidth().Height(layout.RowHeight-8).
			Gap(layout.Gap).Items(ui.Center).Radius(theme.Metrics.RadiusControl).
			HitWith(ui.ID(c), "编辑关注理由", gfx.HitOptions{Cursor: gfx.PointerCursorHand}).
			Hover(ui.Look{}.Background(theme.Hover)).
			Focus(ui.Look{}.Ring(2, theme.Ring))
		row.Children(func() {
			text := typography.Body(c, reason).Grow(1).Ellipsis()
			if !filled {
				text.Muted()
			}
			if ui.Button(c, "编辑理由").Small().Secondary().Clicked() {
				p.openReason()
			}
		})
		if row.Clicked() {
			p.openReason()
		}
		// 观察标签 is a field, not a reading: Enter adds a name, a tag's ×
		// removes it, and the card shows the same set. The names are entered
		// here, so nothing is configured on the settings page.
		p.watchTagsInput(c, watch)
		if p.tagReject != "" {
			typography.Caption(c, p.tagReject).Color(theme.Danger)
		}
	})
}

// watchTagChip is one chosen 观察标签 as a muted pill, the same shape the
// settings page draws for a tag name.
func watchTagChip(c ui.C, tag string) {
	theme := c.Theme()
	ui.Row(c.Key("watch-tag-" + tag)).PadX(8).PadY(2).Radius(5.5).
		Background(theme.Muted).Items(ui.Center).Children(func() {
		ui.Text(c, tag).FontSize(typography.SizeCaption).Color(theme.MutedForeground)
	})
}

// cardTags paints a card's tags on one line. Whole tags are kept while they
// fit; the rest collapse into an ellipsis, so the card keeps its three lines.
func (p *watchPanel) cardTags(c ui.C, tags []string) {
	ui.Row(c).Width(watchTagRowWidth).MinHeight(watchTagRowHeight).
		Gap(watchTagGap).Clip().Children(func() {
		if len(tags) == 0 {
			return
		}
		canvas := c.Canvas()
		widths := make([]float32, len(tags))
		for index, tag := range tags {
			widths[index] = watchTagWidth(canvas, tag)
		}
		ellipsis := watchTagWidth(canvas, "…")
		shown, cut := watchTagsFitted(widths, watchTagRowWidth, ellipsis)
		for _, tag := range tags[:shown] {
			watchTagChip(c, tag)
		}
		if cut {
			typography.Caption(c, "…").Self(ui.Center)
		}
	})
}

// watchTagWidth is the width of a tag chip: its caption text and its 8px
// padding on each side.
func watchTagWidth(canvas *gfx.Canvas, tag string) float32 {
	return canvas.TextWidthStyle(tag, gfx.TextStyle{Size: typography.SizeCaption}) + 2*8 + watchTagSlack
}

// watchTagsFitted reports how many leading tags fit on one line and whether an
// ellipsis stands for the rest. The ellipsis keeps its own gap, so a cut line
// never clips it.
func watchTagsFitted(widths []float32, width, ellipsis float32) (int, bool) {
	total := float32(0)
	for index, one := range widths {
		if index > 0 {
			total += watchTagGap
		}
		total += one
	}
	if total <= width {
		return len(widths), false
	}
	shown, used := 0, float32(0)
	for index, one := range widths {
		next := used
		if index > 0 {
			next += watchTagGap
		}
		next += one
		if next+watchTagGap+ellipsis > width {
			break
		}
		shown, used = index+1, next
	}
	if shown == 0 && ellipsis > width {
		return 0, false
	}
	return shown, true
}

// watchName paints a card's title. For a stock the account still holds the name
// is red, and it is the way to that stock's 持仓 detail; the rest of the card
// still chooses the watch, so only the name jumps.
func (p *watchPanel) watchName(c ui.C, watch *domain.StockWatch, name string, title ui.Box) {
	theme := c.Theme()
	if !p.held[watch.StockCode] {
		return
	}
	title.Color(theme.Danger)
	if p.onOpenPosition == nil {
		return
	}
	// The words are the target, not the empty run that pushes the code right.
	// The wash reaches 4px past them; the matching negative margin keeps the
	// words on the card's own left edge. The pointer stays the arrow: the wash
	// carries the click, and the red name still reads as a name, not a link.
	title.MarginLeft(-4).PadX(4).Radius(theme.Metrics.RadiusControl).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		HitWith(ui.ID(c), "查看持仓 "+name, gfx.HitOptions{
			Role: gfx.RoleButton, Cursor: gfx.PointerCursorDefault,
			Description: "在持仓里看这只股票",
		})
	if title.Clicked() {
		p.onOpenPosition(watch.StockCode)
	}
}

// watchHeldMark is the badge a watched stock wears while the account still
// holds it: 观察与持仓互不排斥, so the rail has to say which watched stocks are
// also positions. It keeps the card's own fill and a hairline rim rather than a
// tint, because the chosen card is already washed in the theme's accent.
func watchHeldMark(c ui.C) {
	theme := c.Theme()
	ui.Row(c).Shrink(0).PadX(6).PadY(1).Radius(5.5).
		Background(theme.Card).Border(1, theme.Border).Items(ui.Center).Children(func() {
		ui.Text(c, "持仓中").FontSize(typography.SizeCaption).Color(theme.MutedForeground)
	})
}

// watchTagsInput is the detail's 观察标签 field. The list the control shows is
// the row's own; a name it reports is written straight to the row, so the card
// and the field never disagree.
func (p *watchPanel) watchTagsInput(c ui.C, watch *domain.StockWatch) {
	p.tagInput.View(c, "观察标签", watch.Tags, inputtag.Spec{
		Placeholder: "输入观察标签，回车添加",
		MaxTags:     domain.StockWatchTagLimit,
		Validate: func(value string) bool {
			return utf8.RuneCountInString(value) <= domain.StockWatchTagMaxChars
		},
		RemoveLabel: "删除标签",
	}).FillWidth()
	p.captureTagRejection(watch)
	if value, ok := p.tagInput.Added(); ok {
		p.writeWatchTags(watch, append(append([]string(nil), watch.Tags...), value))
	}
	if index, ok := p.tagInput.Removed(); ok {
		if index >= 0 && index < len(watch.Tags) {
			next := slices.Delete(append([]string(nil), watch.Tags...), index, index+1)
			p.writeWatchTags(watch, next)
		}
	}
}

// captureTagRejection turns the field's "rejected" into the one sentence that
// says which rule refused the name — the control only reports that it refused.
// The sentence goes away as soon as the refused text is edited. The order is the
// control's own: a name already on the stock is refused before the list is full,
// and a full list before the name's length is checked.
func (p *watchPanel) captureTagRejection(watch *domain.StockWatch) {
	text := strings.TrimSpace(p.tagInput.Field().Text())
	if p.tagInput.Rejected() {
		p.tagRejectFor = text
		switch {
		case slices.Contains(watch.Tags, text):
			p.tagReject = "这个标签已经在这只股票上了"
		case len(watch.Tags) >= domain.StockWatchTagLimit:
			p.tagReject = "最多 " + strconv.Itoa(domain.StockWatchTagLimit) + " 个观察标签"
		case utf8.RuneCountInString(text) > domain.StockWatchTagMaxChars:
			p.tagReject = "单个观察标签最多 " + strconv.Itoa(domain.StockWatchTagMaxChars) + " 个字"
		default:
			p.tagReject = ""
		}
		return
	}
	if p.tagReject != "" && text != p.tagRejectFor {
		p.tagReject, p.tagRejectFor = "", ""
	}
}

// writeWatchTags saves one stock's tag set and rereads the list, so the card,
// the detail and the field all show what the store holds.
func (p *watchPanel) writeWatchTags(watch *domain.StockWatch, tags []string) {
	if p.repo == nil {
		return
	}
	if err := p.repo.SetStockWatchTags(context.Background(), p.active(), watch.StockCode, tags); err != nil {
		p.notify("保存观察标签失败："+err.Error(), ui.ToastError)
		return
	}
	p.tagReject, p.tagRejectFor = "", ""
	p.reloadAfterWrite()
}

// notesSection is the day-by-day journal: 写今日 at the section head, then one
// row per day, newest first, each opening that day's note.
func (p *watchPanel) notesSection(c ui.C, watch *domain.StockWatch) {
	theme := c.Theme()
	ui.Scroll(c).Grow(1).Children(func() {
		stockSection(c, "观察笔记", layout.Inset, func() {
			if ui.Button(c, "写今日").Small().Secondary().Clicked() {
				p.openToday()
			}
		}, func() {
			ui.Column(c).FillWidth().PadX(layout.Inset).Children(func() {
				if len(p.notes) == 0 {
					row := ui.Row(c.Key("notes-empty")).FillWidth().Height(layout.RowHeight).
						Gap(layout.Gap).Items(ui.Center).
						HitWith(ui.ID(c), "写今天的观察笔记", gfx.HitOptions{Cursor: gfx.PointerCursorHand}).
						Hover(ui.Look{}.Background(theme.Hover)).
						Focus(ui.Look{}.Ring(2, theme.Ring)).
						Radius(theme.Metrics.RadiusControl)
					row.Children(func() {
						typography.Body(c, "还没有观察笔记，点这里写下今天的判断。").Muted()
					})
					if row.Clicked() {
						p.openToday()
					}
					return
				}
				for _, note := range p.notes {
					note := note
					row := ui.Row(c.Key(note.NoteDate)).FillWidth().Height(layout.RowHeight).
						Gap(layout.Gap).Items(ui.Center).
						HitWith(ui.ID(c), "编辑 "+note.NoteDate+" 的观察笔记",
							gfx.HitOptions{Cursor: gfx.PointerCursorHand}).
						Hover(ui.Look{}.Background(theme.Hover)).
						Focus(ui.Look{}.Ring(2, theme.Ring)).
						Radius(theme.Metrics.RadiusControl)
					row.Children(func() {
						ui.Text(c, note.NoteDate).FontSize(typography.SizeBody).Mono().
							Width(watchNoteDateWidth).Shrink(0)
						ui.Text(c, note.Text).FontSize(typography.SizeBody).Grow(1).Ellipsis()
					})
					if row.Clicked() {
						p.openNote(note.NoteDate)
					}
				}
			})
		})
	})
}

// ------------------------------------------------------------------ 写入

// openAdd starts a new watched stock. One dialog at a time: a second would stack
// over the first and take the same keys.
func (p *watchPanel) openAdd() {
	p.CloseOverlays()
	p.add.begin()
	p.addReason = ""
	p.addPair.begin()
	p.addQuoteDone, p.addQuoteRef = "", nil
	p.addGroup, p.addGroups = "", p.groupNames()
}

// openToday opens today's note, or creates it.
func (p *watchPanel) openToday() {
	if p.selected == "" {
		return
	}
	p.openNote(domain.Today())
}

// openNote shows the note of one day: the dialog is that day's editor, so an
// empty day starts empty and a written one starts with its text.
func (p *watchPanel) openNote(date string) {
	if p.selected == "" {
		return
	}
	p.CloseOverlays()
	p.note.begin()
	p.noteDate = date
	p.noteText = ""
	if note := p.noteOn(date); note != nil {
		p.noteText = note.Text
	}
}

// openReason starts the sentence that says why the stock is watched.
func (p *watchPanel) openReason() {
	watch := p.selectedWatch()
	if watch == nil {
		return
	}
	p.CloseOverlays()
	p.reason.begin()
	p.reasonText = watch.Reason
}

// openGainStart starts editing the day the stock's gain is measured from. It
// opens on the day currently used: the explicit start day or the joined day.
// A day whose close is already known needs no request; anything else is read
// once the dialog paints.
func (p *watchPanel) openGainStart(watch *domain.StockWatch) {
	p.CloseOverlays()
	if watch == nil {
		return
	}
	p.gainStart.begin()
	p.gainCode = watch.StockCode
	p.gainDate, p.gainPrice = watchGainStart(watch)
	p.gainBarDate, p.gainFetchFail = p.gainDate, false
	p.gainQuoteKey = ""
	if p.gainDate != "" && p.gainPrice != nil && *p.gainPrice > 0 {
		p.gainQuoteKey = gainStartKey(p.gainCode, p.gainDate)
	}
}

// selectGainDate moves the dialog to another day. The close is read again: the
// price that anchored another day says nothing about this one.
func (p *watchPanel) selectGainDate(date string) {
	if !domain.IsDiaryDate(date) {
		return
	}
	p.gainDate = date
	p.gainPrice, p.gainBarDate = nil, ""
	p.gainQuoteKey, p.gainFetchFail = "", false
	p.gainStart.error = ""
}

// askRemove asks before the notes go with the stock.
func (p *watchPanel) askRemove(watch *domain.StockWatch) {
	p.remove.begin()
	p.removeCode = watch.StockCode
	p.removeCount = watch.NoteCount
}

// saveNote writes the drawer's day; an empty text clears it, the way 每日复盘
// clears a day.
func (p *watchPanel) saveNote() {
	if p.repo == nil {
		return
	}
	text := strings.TrimSpace(p.noteText)
	if text != "" && len([]rune(text)) > domain.StockWatchNoteMaxChars {
		p.note.fail("观察笔记最多 " + strconv.Itoa(domain.StockWatchNoteMaxChars) + " 个字")
		return
	}
	if _, err := p.repo.SaveStockWatchNote(context.Background(), p.active(), p.selected, p.noteDate, text); err != nil {
		p.note.fail(err.Error())
		return
	}
	p.closeNote()
	p.reloadAfterWrite()
}

// moveNote re-dates the day the editor shows: the text goes to to and the day it
// left is emptied. It is the pick on the 改日期 field, not a second dialog asking
// to confirm the day that pick already named. The editor closes because the day
// it was showing no longer holds a note, and the toast names the new day because
// the row changes place in a list ordered by day.
func (p *watchPanel) moveNote(to string) {
	if p.repo == nil || p.selected == "" || to == "" {
		return
	}
	if err := p.repo.MoveStockWatchNote(context.Background(), p.active(), p.selected, p.noteDate, to, p.noteText); err != nil {
		p.note.fail(err.Error())
		return
	}
	p.closeNote()
	p.reloadAfterWrite()
	p.notify("观察笔记已改到 "+to, ui.ToastSuccess)
}

// closeNote shuts the day's editor and both of its panels, so the next open
// never starts with a picker showing a day nobody asked for.
func (p *watchPanel) closeNote() {
	p.note.close()
	p.notePick.Open = false
	p.movePick.Open = false
}

// deleteNote removes the day the drawer shows.
func (p *watchPanel) deleteNote() {
	if p.repo == nil {
		return
	}
	if err := p.repo.DeleteStockWatchNote(context.Background(), p.active(), p.selected, p.noteDate); err != nil {
		p.note.fail(err.Error())
		return
	}
	p.closeNote()
	p.reloadAfterWrite()
}

// submitAdd puts the stock on the list with the price it trades at today and
// selects it: the point of adding it was to watch it. It does not open today's
// note — writing one is the next thing the user asks for, not a dialog pushed
// over the screen they just confirmed.
func (p *watchPanel) submitAdd() {
	if p.repo == nil {
		return
	}
	code := strings.TrimSpace(p.addPair.code)
	name := strings.TrimSpace(p.addPair.name)
	reason := strings.TrimSpace(p.addReason)
	if len([]rune(reason)) > domain.StockWatchReasonMaxChars {
		p.add.fail("关注理由最多 " + strconv.Itoa(domain.StockWatchReasonMaxChars) + " 个字")
		return
	}
	// The fetched price belongs to the code it was fetched for: typing another
	// code after it arrived must not lend the row that price.
	refPrice := p.addQuoteRef
	if p.addQuoteDone != code {
		refPrice = nil
	}
	if refPrice == nil {
		if quote, ok := p.feed.quote(code); ok && quote.LatestPrice > 0 {
			price := quote.LatestPrice
			refPrice = &price
		}
	}
	p.writeAdd(code, name, reason, strings.TrimSpace(p.addGroup), refPrice)
}

// writeAdd is the add itself, once the reference price is known or known to be
// unavailable.
func (p *watchPanel) writeAdd(code, name, reason, groupName string, refPrice *int64) {
	if _, err := p.repo.AddStockWatch(context.Background(), p.active(), code, name, reason, groupName, refPrice); err != nil {
		p.add.fail(err.Error())
		return
	}
	p.add.close()
	p.addPair.end()
	p.selected = code
	p.tagInput = inputtag.New()
	p.tagReject, p.tagRejectFor = "", ""
	p.reloadAfterWrite()
	p.notify("已加入观察 "+strings.TrimSpace(name+" "+code), ui.ToastSuccess)
}

// submitReason saves the watched stock's one sentence.
func (p *watchPanel) submitReason() {
	if p.repo == nil || p.selected == "" {
		return
	}
	reason := strings.TrimSpace(p.reasonText)
	if len([]rune(reason)) > domain.StockWatchReasonMaxChars {
		p.reason.fail("关注理由最多 " + strconv.Itoa(domain.StockWatchReasonMaxChars) + " 个字")
		return
	}
	if err := p.repo.UpdateStockWatchReason(context.Background(), p.active(), p.selected, reason); err != nil {
		p.reason.fail(err.Error())
		return
	}
	p.reason.close()
	p.reloadAfterWrite()
}

// submitGainStart saves the chosen day and the close that anchors it. A day
// whose close is still loading or could not be read stays unsaved.
func (p *watchPanel) submitGainStart() {
	if p.repo == nil || p.gainCode == "" {
		return
	}
	if !p.gainReady() {
		if p.gainFetchFail {
			p.gainStart.fail("取不到这一天的收盘价，请换一天或稍后重试")
		} else {
			p.gainStart.fail("收盘价还没取到，请稍候")
		}
		return
	}
	if err := p.repo.UpdateStockWatchGainStart(context.Background(), p.active(),
		p.gainCode, p.gainDate, *p.gainPrice); err != nil {
		p.gainStart.fail(err.Error())
		return
	}
	p.gainStart.close()
	p.gainPick.Open = false
	p.reloadAfterWrite()
}

// confirmRemove drops the stock and its notes, then chooses the stock that took
// its place so the screen never sits on a stock it no longer shows.
func (p *watchPanel) confirmRemove() {
	if p.repo == nil || p.removeCode == "" {
		return
	}
	code := p.removeCode
	// Where it sat in the rail decides who takes its place: the next one down,
	// or the one above when it was last. Reading it before the write keeps the
	// choice even though the reload would otherwise fall back to the first card.
	successor := ""
	for index := range p.watches {
		if p.watches[index].StockCode != code {
			continue
		}
		if index+1 < len(p.watches) {
			successor = p.watches[index+1].StockCode
		} else if index > 0 {
			successor = p.watches[index-1].StockCode
		}
		break
	}
	if err := p.repo.RemoveStockWatch(context.Background(), p.active(), code); err != nil {
		p.remove.open = false
		p.notify("移除观察失败："+err.Error(), ui.ToastError)
		return
	}
	p.remove.close()
	wasSelected := p.selected == code
	p.reloadAfterWrite()
	if wasSelected && successor != "" && p.isWatched(successor) {
		if p.selected != successor {
			p.selected = successor
			p.loadNotes()
		}
	} else if wasSelected && p.selected == "" && len(p.watches) > 0 {
		p.selected = p.watches[0].StockCode
		p.loadNotes()
	}
	p.notify("已移除观察 "+code, ui.ToastSuccess)
}

// reloadAfterWrite rereads the screen after a write. The section's reload
// reaches every screen and refreshes the quote basket — a watched code joins it
// — so the page asks for that when it is wired, and rereads itself when it is
// driven on its own.
func (p *watchPanel) reloadAfterWrite() {
	if p.onChange != nil {
		p.onChange()
		return
	}
	p.Reload()
}

// addFromElsewhere puts a stock on the list from the 持仓 / 已清仓 / 明细 menus.
// The panel reports whether it was already there; the caller turns that into the
// menu's disabled item, not into an error after the press.
func (p *watchPanel) addFromElsewhere(code, name string) {
	if p.repo == nil || p.active() == "" || p.isWatched(code) {
		return
	}
	var refPrice *int64
	if quote, ok := p.feed.quote(code); ok && quote.LatestPrice > 0 {
		price := quote.LatestPrice
		refPrice = &price
	}
	if _, err := p.repo.AddStockWatch(context.Background(), p.active(), code, name, "", "", refPrice); err != nil {
		p.notify("加入观察失败："+err.Error(), ui.ToastError)
		return
	}
	p.reloadAfterWrite()
	p.notify("已加入观察 "+strings.TrimSpace(name+" "+code), ui.ToastSuccess)
}

// stockMenu is the context menu the 持仓, 已清仓 and 明细 rows carry: the code,
// then the 加入观察 command. A watched stock says so and does nothing on that
// item: the menu answers the state, it does not fail on the press. Copying is
// always offered — a code is worth pasting whether or not the stock is watched.
func stockMenu(c ui.C, target ui.Box, code, name string, watched func(string) bool, add func(string, string), toaster *ui.Toaster) {
	ui.ContextMenu(c, target, func(items *ui.MenuItems) {
		if items.Item("复制股票代码").Clicked() {
			copyStockCode(code, toaster)
		}
		if watched == nil || add == nil {
			return
		}
		on := watched(code)
		label := "加入观察"
		if on {
			label = "已在观察"
		}
		item := items.Item(label).Disabled(on)
		if item.Clicked() && !on {
			add(code, name)
		}
	})
}

// isWatched reports whether a code is already on the list.
func (p *watchPanel) isWatched(code string) bool {
	for _, watch := range p.watches {
		if watch.StockCode == code {
			return true
		}
	}
	return false
}

// selectedWatch is the chosen stock, or nil when the list is empty.
func (p *watchPanel) selectedWatch() *domain.StockWatch {
	for index := range p.watches {
		if p.watches[index].StockCode == p.selected {
			return &p.watches[index]
		}
	}
	return nil
}

// noteOn is one day's note, or nil when that day was never written.
func (p *watchPanel) noteOn(date string) *domain.StockWatchNote {
	for index := range p.notes {
		if p.notes[index].NoteDate == date {
			return &p.notes[index]
		}
	}
	return nil
}

// quoteCodes is the watchlist's codes: they join the section's basket so the
// cards show a price.
func (p *watchPanel) quoteCodes() []string {
	codes := make([]string, 0, len(p.watches))
	for _, watch := range p.watches {
		codes = append(codes, watch.StockCode)
	}
	return codes
}

// moveWatch puts a watched stock into another group; "" is the default group.
func (p *watchPanel) moveWatch(code, groupID string) {
	if p.repo == nil {
		return
	}
	if err := p.repo.MoveStockWatch(context.Background(), p.active(), code, groupID); err != nil {
		p.notify("移动观察失败："+err.Error(), ui.ToastError)
		return
	}
	p.reloadAfterWrite()
	p.notify("已移到 "+p.groupName(groupID), ui.ToastSuccess)
}

// groupNames is the 分组 field's choices, in rail order.
func (p *watchPanel) groupNames() []string {
	names := make([]string, 0, len(p.groups))
	for _, group := range p.groups {
		names = append(names, group.Name)
	}
	return names
}

// groupName is a group id's name for the toasts; an empty id is the default
// group.
func (p *watchPanel) groupName(groupID string) string {
	if groupID == "" {
		return watchDefaultGroupName
	}
	for _, group := range p.groups {
		if group.ID == groupID {
			return group.Name
		}
	}
	return watchDefaultGroupName
}

// openGroupName starts renaming a custom group.
func (p *watchPanel) openGroupName(group domain.StockWatchGroup) {
	p.CloseOverlays()
	p.groupRename.begin()
	p.groupNameID, p.groupDraft = group.ID, group.Name
}

// askRemoveGroup asks before a custom group goes; its stocks stay.
func (p *watchPanel) askRemoveGroup(group domain.StockWatchGroup, count int) {
	p.CloseOverlays()
	p.groupRemove.begin()
	p.groupRemoveID = group.ID
	p.groupRemoveName, p.groupRemoveCount = group.Name, count
}

// submitGroupName saves the rename.
func (p *watchPanel) submitGroupName() {
	if p.repo == nil {
		return
	}
	name := strings.TrimSpace(p.groupDraft)
	if name == "" {
		p.groupRename.fail("写一个分组名")
		return
	}
	if _, err := p.repo.RenameStockWatchGroup(context.Background(), p.active(), p.groupNameID, name); err != nil {
		p.groupRename.fail(err.Error())
		return
	}
	p.groupRename.close()
	p.reloadAfterWrite()
}

// confirmRemoveGroup deletes the group; its stocks fall back to the default.
func (p *watchPanel) confirmRemoveGroup() {
	if p.repo == nil {
		return
	}
	if err := p.repo.DeleteStockWatchGroup(context.Background(), p.active(), p.groupRemoveID); err != nil {
		p.groupRemove.open = false
		p.notify("删除分组失败："+err.Error(), ui.ToastError)
		return
	}
	name := p.groupRemoveName
	p.groupRemove.close()
	p.reloadAfterWrite()
	p.notify("已删除分组「"+name+"」", ui.ToastSuccess)
}

// groupNameDialog renames a custom group.
func (p *watchPanel) groupNameDialog(c ui.C) {
	if !p.groupRename.open {
		return
	}
	ui.Modal(c, &p.groupRename.open, "重命名分组", ui.ModalSpec{Width: 420}, func() {
		ui.Column(c).FillWidth().Gap(layout.BlockGap).Children(func() {
			positionsFormColumn(c, "分组名", func() {
				ui.TextField(c, &p.groupDraft, "分组名", "例如 半导体").Grow(1)
			})
			dialogError(c, p.groupRename.error)
		})
	}, func() {
		dialogFooter(c, dialogAction{label: "保存", run: p.submitGroupName}, p.groupRename.close)
	})
}

// groupRemoveDialog asks before the group goes.
func (p *watchPanel) groupRemoveDialog(c ui.C) {
	if !p.groupRemove.open {
		return
	}
	sentence := "分组的股票会回到默认分组。"
	if p.groupRemoveCount > 0 {
		sentence = "组里的 " + strconv.Itoa(p.groupRemoveCount) + " 只股票会回到默认分组。"
	}
	ui.Modal(c, &p.groupRemove.open, "删除分组「"+p.groupRemoveName+"」？", ui.ModalSpec{
		Width: 420, Description: sentence,
	}, nil, func() {
		dialogFooter(c, dialogAction{label: "删除", danger: true, run: p.confirmRemoveGroup}, p.groupRemove.close)
	})
}

// CloseOverlays closes the screen's dialogs.
func (p *watchPanel) CloseOverlays() {
	p.overlays.closeAll()
	p.addQuoteDone, p.addQuoteRef = "", nil
	p.notePick.Open = false
	p.movePick.Open = false
	p.gainPick.Open = false
	p.gainCode, p.gainDate = "", ""
	p.gainQuoteKey, p.gainPrice, p.gainBarDate, p.gainFetchFail = "", nil, "", false
}

func (p *watchPanel) notify(message string, kind ui.ToastKind) {
	if p.toaster != nil {
		p.toaster.Show(message, "", kind)
	}
}

// ------------------------------------------------------------------ 弹窗

// addDialog is 添加观察: the code, the name the quote source resolves, and the
// reason. It stays open on an error so the typed sentence is not lost.
func (p *watchPanel) addDialog(c ui.C) {
	if !p.add.open {
		return
	}
	ui.Modal(c, &p.add.open, "添加观察", ui.ModalSpec{
		Width: 420,
	}, func() {
		ui.Column(c).FillWidth().Gap(layout.BlockGap).Children(func() {
			// The code and the name are two rows: each field carries its own
			// label, and the dialog says nothing the fields do not.
			positionsFormColumn(c, "股票代码", func() {
				if ui.TextField(c, &p.addPair.code, "股票代码", "").Grow(1).Changed() {
					p.addPair.TypedCode()
				}
			})
			positionsFormColumn(c, "股票名称", func() {
				if ui.TextField(c, &p.addPair.name, "股票名称", "").Grow(1).Changed() {
					p.addPair.TypedName()
				}
			})
			// The group field is 待办's theme field: it lists the groups the
			// account has and takes a new name, which the add creates.
			positionsFormColumn(c, "分组", func() {
				field := selectbox.Combo(c, &p.addGroup, p.addGroups, nil, "分组").
					FillWidth().
					Placeholder(watchDefaultGroupName).
					Creatable("新建分组 ").
					Empty("没有匹配的分组，输入新名字后回车新建")
				if created, ok := field.Created(); ok {
					p.addGroup = created
					if !containsString(p.addGroups, created) {
						p.addGroups = append(p.addGroups, created)
					}
					// The field paints the chosen name on the next frame; ask
					// for it, or the field stays blank until something repaints.
					c.Canvas().RequestFrame()
				}
			})
			positionsFormColumn(c, "关注理由", func() {
				ui.TextArea(c, &p.addReason, "关注理由", "").Height(120)
			})
			dialogError(c, p.add.error)
		})
	}, func() {
		dialogFooter(c, dialogAction{label: "添加", run: p.submitAdd}, func() {
			p.add.close()
			p.addPair.end()
		})
	})
}

// noteDialog is one day's note. It is the only input the screen needs often, so
// it is the same dialog for writing, rewriting and clearing a day; a written one
// moves to another day through the 改日期 field in its footer, and the move lands
// on the day it picks, in this window.
func (p *watchPanel) noteDialog(c ui.C) {
	if !p.note.open {
		// The editor can be shut from outside its own buttons — Escape, the ×, a
		// press on the scrim — and none of those goes through closeNote. Its two
		// panels settle here, so the next visit never opens with a date panel
		// already down.
		p.notePick.Open, p.movePick.Open = false, false
		return
	}
	watch := p.selectedWatch()
	title := "观察笔记"
	if watch != nil {
		name := watch.StockName
		if strings.TrimSpace(name) == "" {
			name = watch.StockCode
		}
		title = "观察笔记 · " + name
	}
	// The text is what this dialog is for, so it takes the keyboard, not the
	// date field above it: typing right after 写今日 must land in the note.
	textID := ui.ID(c)
	ui.Modal(c, &p.note.open, title, ui.ModalSpec{
		Width: 560, InitialFocus: textID,
	}, func() {
		ui.Column(c).FillWidth().Gap(layout.BlockGap).Children(func() {
			// The field picks the day this dialog edits, so a past day stays
			// reachable even when today is already written: moving to a day that
			// has a note loads that note instead of overwriting it.
			if watch != nil {
				datepicker.Picker(c, &p.notePick, datepicker.Spec{
					Label: "日期", Start: p.noteDate, Grain: datepicker.ByDay,
					Fill: true, CloseOnPick: true, MaxDate: domain.Today(),
					MinDate:  watchAddedDate(watch.AddedAt),
					Viewport: c.Bounds(),
					OnRange: func(start, _ string) {
						p.noteDate = start
						p.noteText = ""
						if note := p.noteOn(start); note != nil {
							p.noteText = note.Text
						}
					},
				})
			}
			ui.TextArea(c, &p.noteText, "观察笔记", "今天看到了什么，在等什么",
				ui.WithID(textID)).Height(220)
			dialogError(c, p.note.error)
		})
	}, func() {
		if watch != nil && p.noteOn(p.noteDate) != nil {
			if ui.Button(c, "删除").Destructive().Clicked() {
				p.deleteNote()
			}
			// A written note can be re-dated. The field sits beside 删除
			// because both act on the saved day, not on the text being typed.
			p.moveField(c, watch)
		}
		if ui.Button(c, "取消").Outline().Clicked() {
			p.closeNote()
		}
		if ui.Button(c, "保存").Clicked() {
			p.saveNote()
		}
	})
}

// moveField is 改日期 as the date field it always was: one press opens the panel,
// one press on a day moves the note there and the editor closes. The dialog's
// own 日期 field chooses which day is being edited, so re-dating needs a control
// of its own — but not a window of its own, and not a confirm button for a day
// the pick already named.
func (p *watchPanel) moveField(c ui.C, watch *domain.StockWatch) {
	datepicker.Picker(c, &p.movePick, datepicker.Spec{
		Label: "改日期", Start: "", Grain: datepicker.ByDay,
		Placeholder: "改日期", Width: watchMoveWidth, NoIcon: true,
		CloseOnPick: true, MaxDate: domain.Today(),
		MinDate:  watchAddedDate(watch.AddedAt),
		Viewport: c.Bounds(),
		OnRange: func(start, _ string) {
			p.moveNote(start)
		},
	})
}

// reasonDialog edits the one sentence that says why the stock is watched.
func (p *watchPanel) reasonDialog(c ui.C) {
	if !p.reason.open {
		return
	}
	ui.Modal(c, &p.reason.open, "编辑关注理由", ui.ModalSpec{
		Width: 420,
	}, func() {
		ui.Column(c).FillWidth().Gap(layout.BlockGap).Children(func() {
			ui.TextArea(c, &p.reasonText, "关注理由", "等回踩、等年报、等突破……").Height(120)
			dialogError(c, p.reason.error)
		})
	}, func() {
		dialogFooter(c, dialogAction{label: "保存", run: p.submitReason}, p.reason.close)
	})
}

// gainDialog sets the day the card's gain starts. The close shown under the
// date is what the reading will anchor on; 保存 stays disabled until it is
// known, so a failed fetch can never leave a date with no price behind it.
func (p *watchPanel) gainDialog(c ui.C) {
	if !p.gainStart.open {
		p.gainPick.Open = false
		return
	}
	ui.Modal(c, &p.gainStart.open, "设置涨幅起始日期", ui.ModalSpec{
		Width: 420, Description: "涨幅按起始日或之前最近一个交易日的收盘价计算。",
	}, func() {
		ui.Column(c).FillWidth().Gap(layout.BlockGap).Children(func() {
			datepicker.Picker(c, &p.gainPick, datepicker.Spec{
				Label: "起始日期", Start: p.gainDate, Grain: datepicker.ByDay,
				Fill: true, CloseOnPick: true, MaxDate: domain.Today(),
				Viewport: c.Bounds(),
				OnRange:  func(start, _ string) { p.selectGainDate(start) },
			})
			switch {
			case p.gainFetchFail:
				dialogError(c, "取不到这一天的收盘价，请换一天或稍后重试")
				if ui.Button(c, "重试").Small().Outline().Clicked() {
					p.gainQuoteKey, p.gainFetchFail = "", false
					c.Canvas().RequestFrame()
				}
			case p.gainPrice != nil && p.gainQuoteKey == gainStartKey(p.gainCode, p.gainDate):
				text := "起始收盘价 " + domain.MilliToYuan(*p.gainPrice)
				if p.gainBarDate != "" && p.gainBarDate != p.gainDate {
					text += "（" + p.gainBarDate + "）"
				}
				typography.Caption(c, text).Muted()
			case domain.IsDiaryDate(p.gainDate):
				typography.Caption(c, "正在读取收盘价…").Muted()
			default:
				typography.Caption(c, "选一天开始计算涨幅。").Muted()
			}
			dialogError(c, p.gainStart.error)
		})
	}, func() {
		if ui.Button(c, "取消").Outline().Clicked() {
			p.gainStart.close()
			p.gainPick.Open = false
		}
		save := ui.Button(c, "保存").Disabled(!p.gainReady())
		if save.Clicked() {
			p.submitGainStart()
		}
	})
}

// removeDialog is the one modal of the screen: removing a watched stock takes
// its notes with it, which the person should hear before, not after.
func (p *watchPanel) removeDialog(c ui.C) {
	if !p.remove.open {
		return
	}
	sentence := "这只股票不在观察列表里了。"
	if p.removeCount > 0 {
		sentence = "它的 " + strconv.Itoa(p.removeCount) + " 条观察笔记也会一起删除。"
	}
	ui.Modal(c, &p.remove.open, "移除观察？", ui.ModalSpec{
		Width: 420, Description: sentence,
	}, func() {
		name := p.removeCode
		for _, watch := range p.watches {
			if watch.StockCode != p.removeCode {
				continue
			}
			if trimmed := strings.TrimSpace(watch.StockName); trimmed != "" && trimmed != watch.StockCode {
				name = trimmed + " " + watch.StockCode
			}
			break
		}
		typography.Caption(c, name)
	}, func() {
		dialogFooter(c, dialogAction{label: "移除", danger: true, run: p.confirmRemove}, p.remove.close)
	})
}

// ensureAddQuote asks the quote source for the price of the code typed into the
// add dialog, once per code, while the person is still filling the rest in. The
// answer is kept for the add; a source that fails or has no price leaves the row
// without a reference price.
func (p *watchPanel) ensureAddQuote(c ui.C) {
	if !p.add.open {
		return
	}
	code := strings.TrimSpace(p.addPair.code)
	if !domain.IsValidStockCode(code) || p.addQuoteDone == code {
		return
	}
	ui.Effect(c, p.addQuote, watchQuoteRequest{Code: code})
	result, _, ok := p.addQuote.Take()
	if !ok {
		return
	}
	p.addQuoteDone, p.addQuoteRef = code, nil
	if result.OK && result.Code == code {
		price := result.Price
		p.addQuoteRef = &price
	}
}

// ensureGainQuote reads the daily close for the date the gain-start dialog is
// showing. A date whose close is already loaded (or a dialog showing none)
// starts no request.
func (p *watchPanel) ensureGainQuote(c ui.C) {
	if !p.gainStart.open || p.gainCode == "" || !domain.IsDiaryDate(p.gainDate) {
		return
	}
	key := gainStartKey(p.gainCode, p.gainDate)
	if p.gainQuoteKey == key {
		return
	}
	ui.Effect(c, p.gainQuote, watchGainQuoteRequest{Key: key, Code: p.gainCode, Date: p.gainDate})
	result, _, ok := p.gainQuote.Take()
	if !ok || result.Key != key {
		return
	}
	p.gainQuoteKey, p.gainFetchFail = key, false
	if result.OK && result.PriceMilli > 0 {
		price := result.PriceMilli
		p.gainPrice, p.gainBarDate = &price, result.ActualDate
		return
	}
	p.gainPrice, p.gainBarDate = nil, ""
	p.gainFetchFail = true
}

// gainReady reports whether the dialog holds the close for the day it shows.
func (p *watchPanel) gainReady() bool {
	if p.gainCode == "" || !domain.IsDiaryDate(p.gainDate) || p.gainPrice == nil || *p.gainPrice <= 0 {
		return false
	}
	return p.gainQuoteKey == gainStartKey(p.gainCode, p.gainDate)
}

func gainStartKey(code, date string) string { return code + "|" + date }

// watchGainStart is the day the gain reading starts and the price that anchors
// it: the explicit start day and its saved close, or the joined day and the
// price captured when the stock joined.
func watchGainStart(watch *domain.StockWatch) (string, *int64) {
	if watch.GainStartDate != "" {
		return watch.GainStartDate, watch.GainStartPriceMilli
	}
	return watchAddedDate(watch.AddedAt), watch.RefPriceMilli
}

// watchGain reads the stock's move since that start. With no quote or no anchor
// price there is no reading, not a zero.
func watchGain(watch *domain.StockWatch, quote domain.StockQuote, known bool) (int64, *float64) {
	if !known || quote.LatestPrice <= 0 {
		return 0, nil
	}
	_, price := watchGainStart(watch)
	if price == nil || *price <= 0 {
		return 0, nil
	}
	value := quote.LatestPrice - *price
	percent := float64(value) / float64(*price) * 100
	return value, &percent
}

// watchGainStartLabel names the start day on the detail line.
func watchGainStartLabel(date string) string {
	if date == "" {
		return "起始时间未知"
	}
	return "起始 " + date
}

// watchAddedDate is the local day a stock joined the list.
func watchAddedDate(addedAt int64) string {
	if addedAt <= 0 {
		return ""
	}
	return time.Unix(addedAt, 0).Format(domain.DiaryDateLayout)
}

// watchJoined names the local day a stock joined the list — 加入 2026-12-02 —
// so the header says when it was added, with the year. A stock whose join time
// the data does not carry says so instead of guessing today.
func watchJoined(addedAt int64) string {
	date := watchAddedDate(addedAt)
	if date == "" {
		return "加入时间未知"
	}
	return "加入 " + date
}
