// Package stock is the 股票 section. It owns the workspace's stock accounts and
// the seven screens. Stock accounts belong to the workspace, not to a ledger.
package stock

import (
	"context"
	"fmt"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/domain"
	"transactions/internal/pages/page"
	"transactions/internal/repository"
	"transactions/internal/stocklimit"
	"transactions/internal/stockquote"
)

type tab uint8

const (
	tabAccount tab = iota
	tabRecords
	tabWatch
	tabLessons
	tabLadder
)

var tabs = [...]tab{
	tabAccount, tabRecords, tabWatch, tabLessons, tabLadder,
}

// tabLabels are the section's second-level entries. 账户 and 记录 each carry a
// merged screen: one sub-function, switched inside its toolbar.
var tabLabels = [...]string{"账户", "记录", "观察", "心得", "天梯"}

// panel is one screen of the section: what it declares, how it rereads the
// workspace, and the floating panels the navigation closes when it leaves.
// Every account-aware screen shares the account store.
type panel interface {
	View(c ui.C)
	Reload()
	CloseOverlays()
}

// sectionRepository is the stock section's own data seam: the account list and
// its commands, and the account settings the 设置 page reads and writes.
type sectionRepository interface {
	StockAccounts(ctx context.Context) ([]domain.StockAccount, error)
	CreateStockAccount(ctx context.Context, name, description string) (domain.StockAccount, error)
	UpdateStockAccount(ctx context.Context, id, name, description string) error
	DeleteStockAccount(ctx context.Context, id string) error
	StockTradeTags(ctx context.Context, accountID string) ([]string, error)
	StockReviewTemplates(ctx context.Context, accountID string) (domain.StockReviewSetting, error)
	StockFeeSetting(ctx context.Context, accountID string) (domain.StockFeeSetting, error)
	StockOperations(ctx context.Context, accountID string) ([]domain.StockOperation, error)
	SaveStockTradeTags(ctx context.Context, accountID string, tags []string) ([]string, error)
	SaveStockReviewTemplate(ctx context.Context, accountID, template string, daily *string) (domain.StockReviewSetting, error)
	SaveStockFeeSetting(ctx context.Context, accountID string, fee domain.RoundFee) (domain.StockFeeSetting, error)
	RollbackStockOperation(ctx context.Context, accountID string) (domain.StockOperationRollback, error)
	ArchiveStockAccount(ctx context.Context, accountID, name string) (domain.StockAccount, error)
	ResetStockAccount(ctx context.Context, accountID string) error
}

// Sources are the workspace seams the section hands to its screens. The shell
// sets all six from one workspace, or leaves them all nil to clear the section;
// a screen's own tests construct that panel directly with a narrow fake. The
// section keeps only its own seam and forwards each screen its own.
type Sources struct {
	Section       sectionRepository
	AccountScreen accountRepository
	Positions     positionsRepository
	Records       recordsRepository
	Watch         watchRepository
	Lessons       lessonsRepository
	Statistics    statisticsRepository
}

var (
	_ page.Page          = (*Model)(nil)
	_ page.EnterReloader = (*Model)(nil)
	_ page.Keyer         = (*Model)(nil)
	_ page.Pointer       = (*Model)(nil)
	_ page.Tabs          = (*Model)(nil)
	_ page.Overlayer     = (*Model)(nil)
)

// Model is the 股票 page's state.
type Model struct {
	tab      tab
	repo     sectionRepository
	accounts *accountStore
	feed     *quoteFeed

	// book is the account picture one change loads: the screens reload through
	// one cached read, so a change is one set of statements and one error.
	book       *stockBook
	bookErr    error
	bookLoaded bool
	bookSource stockBookSource

	accountScreen *accountScreen
	accountPanel  *accountPanel
	positions     *positionsPanel
	recordsScreen *recordsScreen
	records       *recordsPanel
	watch         *watchPanel
	lessons       *lessonsPanel
	statistics    *statisticsPanel
	ladder        *ladderPanel

	toaster ui.Toaster
}

// New returns the empty section. desktop calls SetRepository once a workspace
// is open; quotes may be nil, in which case market values fall back to cost.
func New(quotes stockquote.Fetcher) *Model {
	accounts := newAccountStore()
	feed := newQuoteFeed(quotes)
	m := &Model{
		accounts:     accounts,
		feed:         feed,
		accountPanel: newAccountPanel(accounts, feed),
		positions:    newPositionsPanel(accounts, feed),
		records:      newRecordsPanel(accounts, feed),
		lessons:      newLessonsPanel(accounts),
		statistics:   newStatisticsPanel(accounts),
		ladder:       newLadderPanel(nil),
	}
	m.accountPanel.onChange = m.dataChanged
	m.accountPanel.toaster = &m.toaster
	m.positions.onChange = m.dataChanged
	m.positions.toaster = &m.toaster
	m.accountScreen = newAccountScreen(m.accountPanel, m.positions)
	m.accountScreen.onChange = m.dataChanged
	m.records.onChange = m.dataChanged
	m.records.toaster = &m.toaster
	m.records.openRound = m.openLessonForRound
	m.lessons.onChange = m.dataChanged
	m.lessons.toaster = &m.toaster
	m.lessons.onOpenRound = m.openRound
	m.statistics.onOpenRound = m.openRound
	m.recordsScreen = newRecordsScreen(m.records, m.statistics)
	m.recordsScreen.onChange = m.dataChanged
	m.watch = newWatchPanel(accounts, feed)
	m.watch.toaster = &m.toaster
	m.watch.onChange = m.dataChanged
	m.positions.watched = m.watch.isWatched
	m.positions.addWatch = m.watch.addFromElsewhere
	m.records.watched = m.watch.isWatched
	m.records.addWatch = m.watch.addFromElsewhere
	m.statistics.watched = m.watch.isWatched
	m.statistics.addWatch = m.watch.addFromElsewhere
	m.ladder.toaster = &m.toaster
	return m
}

// SetRepository connects the section to a workspace. An empty workspace gets a
// default stock account, the way it gets a default ledger and diary book. Empty
// sources clear the screens.
func (m *Model) SetRepository(sources Sources) error {
	m.repo = sources.Section
	if sources.Section == nil {
		m.accounts.reset(nil)
		m.bookSource = stockBookSource{}
		m.bookLoaded, m.book, m.bookErr = false, nil, nil
		m.accountPanel.setRepository(nil)
		m.positions.setRepository(nil)
		m.records.setRepository(nil)
		m.watch.setRepository(nil)
		m.lessons.setRepository(nil)
		m.statistics.setRepository(nil)
		return nil
	}
	if err := m.loadAccounts(true); err != nil {
		return err
	}
	m.accountPanel.setRepository(sources.AccountScreen)
	m.positions.setRepository(sources.Positions)
	m.records.setRepository(sources.Records)
	m.watch.setRepository(sources.Watch)
	m.lessons.setRepository(sources.Lessons)
	m.statistics.setRepository(sources.Statistics)
	m.bookSource = stockBookSourceOf(sources)
	m.shareBook()
	m.dataChanged()
	return nil
}

// shareBook points the screens that read the account picture at one cached
// load. Driving a screen alone in a test skips this: it loads from its own
// repository instead.
func (m *Model) shareBook() {
	load := m.bookLoader()
	m.accountPanel.book = load
	m.positions.book = load
	m.records.book = load
}

// stockBookSourceOf is the account picture's reads over the workspace the shell
// bound. The 记录 seam carries most of the tables; the 持仓 and 账户 seams fill
// in the rest when a caller passed only some of them.
func stockBookSourceOf(sources Sources) stockBookSource {
	var source stockBookSource
	if sources.AccountScreen != nil {
		source.positions = sources.AccountScreen.StockPositions
		source.trades = sources.AccountScreen.StockTrades
	}
	if sources.Positions != nil {
		source.positions = sources.Positions.StockPositions
		source.trades = sources.Positions.StockTrades
		source.dayReviews = sources.Positions.StockDayReviews
		source.tags = sources.Positions.StockTradeTags
		source.fee = sources.Positions.StockFeeSetting
		source.templates = sources.Positions.StockReviewTemplates
	}
	if sources.Records != nil {
		source.trades = sources.Records.StockTrades
		source.rounds = sources.Records.StockRounds
		source.histories = sources.Records.StockHistories
		source.dayReviews = sources.Records.StockDayReviews
		source.tags = sources.Records.StockTradeTags
		source.templates = sources.Records.StockReviewTemplates
	}
	return source
}

// bookLoader is the one account read: the first screen to reload after a change
// loads the book, the rest reuse it until the section invalidates it.
func (m *Model) bookLoader() func() (*stockBook, error) {
	return func() (*stockBook, error) {
		if !m.bookLoaded {
			m.book, m.bookErr = loadStockBook(context.Background(), m.accounts.activeID(), m.bookSource)
			m.bookLoaded = true
		}
		return m.book, m.bookErr
	}
}

// SetLadderExporter wires the shell's export writer; the page hands it the
// ladder and receives the file path.
func (m *Model) SetLadderExporter(open func(domain.StockLimitLadder) (string, error)) {
	m.ladder.setExporter(open)
}

// SetLimitService wires the market ladder source. It is called after the
// workspace opens because the ladder cache lives in that workspace.
func (m *Model) SetLimitService(service *stocklimit.Service) {
	m.ladder.limits = service
	m.ladder.have = false
	m.ladder.serial++
	m.ladder.Reload()
}

// QuoteFetcher is the section's quote source, for the shell to build the ladder
// service with the same client.
func (m *Model) QuoteFetcher() stockquote.Fetcher { return m.feed.fetcher }

// loadAccounts rereads the workspace's accounts and keeps the active one when
// it survived. When ensure is true an empty workspace gets 默认股票账户.
func (m *Model) loadAccounts(ensure bool) error {
	if m.repo == nil {
		return nil
	}
	items, err := m.repo.StockAccounts(context.Background())
	if err != nil {
		return fmt.Errorf("读取股票账户失败：%w", err)
	}
	if len(items) == 0 && ensure {
		if _, err := m.repo.CreateStockAccount(context.Background(), "默认股票账户", ""); err != nil {
			return fmt.Errorf("创建默认股票账户失败：%w", err)
		}
		if items, err = m.repo.StockAccounts(context.Background()); err != nil {
			return fmt.Errorf("读取股票账户失败：%w", err)
		}
	}
	m.accounts.reset(items)
	return nil
}

// Reload rereads the accounts and every panel. The shell calls it when the
// stock section is shown.
func (m *Model) Reload() {
	if m.repo == nil {
		_ = m.SetRepository(Sources{})
		return
	}
	if err := m.loadAccounts(true); err != nil {
		m.accountPanel.setError(err.Error())
		return
	}
	m.dataChanged()
}

// Accounts are the workspace's stock accounts, in display order.
func (m *Model) Accounts() []domain.StockAccount { return m.accounts.list() }

// ActiveAccount is the id the stock tabs are reading.
func (m *Model) ActiveAccount() string { return m.accounts.activeID() }

// CreateAccount adds an account and makes it the active one.
func (m *Model) CreateAccount(name, description string) error {
	if m.repo == nil {
		return repository.ErrNoWorkspace
	}
	created, err := m.repo.CreateStockAccount(context.Background(), name, description)
	if err != nil {
		return err
	}
	if err := m.loadAccounts(false); err != nil {
		return err
	}
	m.accounts.setActive(created.ID)
	m.dataChanged()
	return nil
}

// UpdateAccount rewrites an account's name and description.
func (m *Model) UpdateAccount(id, name, description string) error {
	if m.repo == nil {
		return repository.ErrNoWorkspace
	}
	if err := m.repo.UpdateStockAccount(context.Background(), id, name, description); err != nil {
		return err
	}
	return m.loadAccounts(false)
}

// DeleteAccount removes an account and its stock data. The last account stays.
func (m *Model) DeleteAccount(id string) error {
	if m.repo == nil {
		return repository.ErrNoWorkspace
	}
	if err := m.repo.DeleteStockAccount(context.Background(), id); err != nil {
		return err
	}
	if err := m.loadAccounts(true); err != nil {
		return err
	}
	m.dataChanged()
	return nil
}

// dataChanged reloads every screen after an account switch or a write that a
// different tab can see.
func (m *Model) dataChanged() {
	m.feed.invalidate()
	m.bookLoaded, m.book, m.bookErr = false, nil, nil
	m.accountPanel.Reload()
	m.positions.Reload()
	m.records.Reload()
	m.watch.Reload()
	m.lessons.Reload()
	m.statistics.Reload()
}

// openRound selects a round on the records screen.
func (m *Model) openRound(code, roundID string) {
	m.tab = tabRecords
	m.recordsScreen.showHistory()
	m.records.FocusRound(code, roundID)
}

// openLessonForRound opens the lessons composer for a round and switches to it.
func (m *Model) openLessonForRound(code, roundID string) {
	m.tab = tabLessons
	m.lessons.OpenForRound(code, roundID)
}

// SetAccount selects an account by id; the settings page and tests use it.
func (m *Model) SetAccount(id string) {
	if m.accounts.setActive(id) {
		m.dataChanged()
	}
}

// StockSettings is what 股票设置 reads for the active account. It is a snapshot,
// not a second cache.
type StockSettings struct {
	TradeTags  []string
	Review     domain.StockReviewSetting
	Fee        domain.StockFeeSetting
	Operations []domain.StockOperation
}

// StockSettings reads the active account's settings for the shell's settings
// page.
func (m *Model) StockSettings() (StockSettings, error) {
	if m.repo == nil || m.ActiveAccount() == "" {
		return StockSettings{}, fmt.Errorf("还没有股票账户")
	}
	ctx := context.Background()
	tags, err := m.repo.StockTradeTags(ctx, m.ActiveAccount())
	if err != nil {
		return StockSettings{}, err
	}
	review, err := m.repo.StockReviewTemplates(ctx, m.ActiveAccount())
	if err != nil {
		return StockSettings{}, err
	}
	fee, err := m.repo.StockFeeSetting(ctx, m.ActiveAccount())
	if err != nil {
		return StockSettings{}, err
	}
	operations, err := m.repo.StockOperations(ctx, m.ActiveAccount())
	if err != nil {
		return StockSettings{}, err
	}
	return StockSettings{
		TradeTags: tags, Review: review, Fee: fee, Operations: operations,
	}, nil
}

// SaveStockTags writes the active account's trade tags.
func (m *Model) SaveStockTags(tags []string) ([]string, error) {
	if m.repo == nil {
		return nil, repository.ErrNoWorkspace
	}
	saved, err := m.repo.SaveStockTradeTags(context.Background(), m.ActiveAccount(), tags)
	if err == nil {
		m.dataChanged()
	}
	return saved, err
}

// SaveStockReviewTemplate writes one or both review templates.
func (m *Model) SaveStockReviewTemplate(template string, daily *string) (domain.StockReviewSetting, error) {
	if m.repo == nil {
		return domain.StockReviewSetting{}, repository.ErrNoWorkspace
	}
	saved, err := m.repo.SaveStockReviewTemplate(context.Background(), m.ActiveAccount(), template, daily)
	if err == nil {
		m.dataChanged()
	}
	return saved, err
}

// SaveStockFee writes the active account's fee setting.
func (m *Model) SaveStockFee(fee domain.RoundFee) error {
	if m.repo == nil {
		return repository.ErrNoWorkspace
	}
	if _, err := m.repo.SaveStockFeeSetting(context.Background(), m.ActiveAccount(), fee); err != nil {
		return err
	}
	m.dataChanged()
	return nil
}

// RollbackStockOperation undoes the active account's newest operation.
func (m *Model) RollbackStockOperation() (domain.StockOperationRollback, error) {
	if m.repo == nil {
		return domain.StockOperationRollback{}, repository.ErrNoWorkspace
	}
	outcome, err := m.repo.RollbackStockOperation(context.Background(), m.ActiveAccount())
	if err == nil {
		m.dataChanged()
	}
	return outcome, err
}

// ArchiveAccount moves the active account's data to a new account and selects it.
func (m *Model) ArchiveAccount(name string) error {
	if m.repo == nil {
		return repository.ErrNoWorkspace
	}
	created, err := m.repo.ArchiveStockAccount(context.Background(), m.ActiveAccount(), name)
	if err != nil {
		return err
	}
	if err := m.loadAccounts(false); err != nil {
		return err
	}
	m.accounts.setActive(created.ID)
	m.dataChanged()
	return nil
}

// ResetAccount clears the active account's stock data.
func (m *Model) ResetAccount() error {
	if m.repo == nil {
		return repository.ErrNoWorkspace
	}
	if err := m.repo.ResetStockAccount(context.Background(), m.ActiveAccount()); err != nil {
		return err
	}
	m.dataChanged()
	return nil
}

// Tabs are the section's second-level navigation entries.
func (m *Model) Tabs() []string { return tabLabels[:] }

// Tab is the index of the chosen sub-function.
func (m *Model) Tab() int { return int(m.tab) }

// SelectTab chooses a sub-function by index and reloads it.
func (m *Model) SelectTab(index int) {
	if index < 0 || index >= len(tabs) {
		return
	}
	changed := m.tab != tabs[index]
	m.tab = tabs[index]
	if !changed || m.repo == nil {
		return
	}
	switch m.tab {
	case tabAccount:
		m.accountScreen.Reload()
	case tabRecords:
		m.recordsScreen.Reload()
	case tabWatch:
		m.watch.Reload()
	case tabLessons:
		m.lessons.Reload()
	case tabLadder:
		m.ladder.Reload()
	}
}

// CloseOverlays closes the floating panels of the chosen screen.
func (m *Model) CloseOverlays() {
	m.accountScreen.CloseOverlays()
	m.recordsScreen.CloseOverlays()
	m.watch.CloseOverlays()
	m.lessons.CloseOverlays()
	m.ladder.CloseOverlays()
}

// Pointer is the statistics chart's hover.
func (m *Model) Pointer(event gfx.PointerEvent) gfx.EventResult {
	return m.statistics.Pointer(event)
}

// Key gives the visible tab's scroller PageUp and PageDown.
func (m *Model) Key(event gfx.KeyEvent) gfx.EventResult {
	switch m.tab {
	case tabAccount:
		return m.accountScreen.Key(event)
	case tabRecords:
		return m.recordsScreen.Key(event)
	case tabWatch:
		return m.watch.pageScroll.Key(event)
	case tabLessons:
		return m.lessons.Key(event)
	case tabLadder:
		return m.ladder.Key(event)
	}
	return gfx.EventResult{}
}

// quoteCodes is the active account's basket: the codes the account, positions
// and records screens read. The feed fetches the union once.
func (m *Model) quoteCodes() []string {
	codes := m.accountPanel.quoteCodes()
	codes = append(codes, m.positions.quoteCodes()...)
	codes = append(codes, m.records.quoteCodes()...)
	codes = append(codes, m.watch.quoteCodes()...)
	return codes
}

// View declares the page.
func (m *Model) View(c ui.C) {
	m.feed.ensure(c, m.ActiveAccount(), m.quoteCodes())
	switch m.tab {
	case tabAccount:
		m.accountScreen.View(c)
	case tabRecords:
		m.recordsScreen.View(c)
	case tabWatch:
		m.watch.View(c)
	case tabLessons:
		m.lessons.View(c)
	case tabLadder:
		m.ladder.View(c)
	}
	ui.Toasts(c, &m.toaster)
}

// ReloadOnEnter rereads the section when the shell enters it.
func (m *Model) ReloadOnEnter() { m.Reload() }
