// Package records is the 记录 screen of the 记账 section: the toolbar, the table,
// its pager and statistics, and the dialog a record is written in (the composer
// subpackage).
//
// The rows come from internal/store through Repository, the page's own seam: a
// date range is queried in SQL, then the page keeps its filters, multi-column
// sorting, statistics and pagination in memory.
package records

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/datepicker"
	"transactions/internal/components/emptystate"
	"transactions/internal/components/layout"
	"transactions/internal/components/pagination"
	"transactions/internal/components/semantic"
	"transactions/internal/components/state"
	"transactions/internal/components/tag"
	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
	"transactions/internal/pages/accounting/ledger"
	"transactions/internal/pages/accounting/records/composer"
	tpl "transactions/internal/pages/accounting/template"
	"transactions/internal/repository"
)

const (
	kindExpense  = string(domain.KindExpense)
	kindIncome   = string(domain.KindIncome)
	kindTransfer = string(domain.KindTransfer)
)

// recordKindFilters are the choices of the records' type filter, in display
// order. The empty value shows every type.
var recordKindFilters = [...]string{"", kindExpense, kindIncome, kindTransfer}

// Column widths shared by the table header and its rows.
const (
	recordDateWidth     = float32(78)
	recordTypeWidth     = float32(64)
	recordCategoryWidth = float32(112)
	recordTagsWidth     = float32(180)
	recordMarksWidth    = float32(92)
	recordAmountWidth   = float32(120)

	// recordDescriptionMin is the room 描述 keeps on the narrowest window. It
	// is the table's one descriptive column, so the fixed columns give way
	// (proportionally, through the row's own overflow) before it collapses to
	// a few characters: at 960 px the description still reads, and the rest of
	// the row is a little tighter instead of empty.
	recordDescriptionMin = float32(160)
)

// Repository is the workspace data the 记录 page reads and writes: one date
// range of records, the ledger's labels and templates the composer offers, and
// the writes the row actions and the composer make. The page declares it here
// so a test can answer with a small fake instead of the workspace's whole
// contract.
type Repository interface {
	Records(ctx context.Context, query repository.RecordQuery) ([]repository.RecordEntry, error)
	Labels(ctx context.Context, ledgerID string) (repository.LabelSnapshot, error)
	Templates(ctx context.Context, ledgerID string) ([]domain.TransactionTemplate, error)
	CreateRecord(ctx context.Context, record domain.TransactionRecord, tags []string) (string, error)
	UpdateRecord(ctx context.Context, record domain.TransactionRecord, tags []string) error
	DeleteRecord(ctx context.Context, id string) error
	SyncRecord(ctx context.Context, id, targetLedgerID string) error
	CreateTemplate(ctx context.Context, template domain.TransactionTemplate) (string, error)
}

// record is one row of the table: the store's TransactionRecord folded with
// its tag names for painting.
type record struct {
	id           string
	ledgerID     string
	kind         string
	category     string
	description  string
	tags         []string
	amount       int64 // 分
	at           time.Time
	outlier      bool
	keyEventDate string // 关联的事件日期（空串 = 不关联）
}

// sortField is a column the table can be ordered by.
type sortField uint8

const (
	sortDate sortField = iota
	sortAmount
)

// sortKey is one active sort column. The slice keeps the order the user chose
// the columns in, so its first entry is the primary sort.
type sortKey struct {
	field sortField
	desc  bool
}

// Model is the 记录 screen's state. The shell owns it for as long as the section
// exists, so its filters and scroll survive a section switch.
type Model struct {
	records []record
	shown   []record // every row the current range leaves, already sorted

	stats [3]int64 // 收入 / 支出 / 转账, within the visible rows

	// ledgers is the section's shared ledger list; ledgerID caches its active
	// choice for filtering, saving and the table. A switch on any accounting
	// page runs the onLedgerChanged callback, which reloads this page.
	ledgers         *ledger.Store
	ledgerID        string
	repo            Repository
	onLedgerChanged func()
	labels          repository.LabelSnapshot

	// rangeStart and rangeEnd are the visible time range as local dates, both
	// ends included; rangeGrain is the unit the picker chooses them in.
	rangeStart string
	rangeEnd   string
	rangeGrain datepicker.Grain
	// rangeStale says a range picked in a painted panel still has to be filtered.
	rangeStale bool

	// sorts are the active sort columns, most significant first. The table is
	// unsorted until a header is clicked; each click cycles its column.
	sorts []sortKey

	// filterKind and filterQuery are the filters applied to the rows: kind is
	// one transaction type or empty for all of them, query is the trimmed
	// search text. The draft fields hold the edits of the filter dialog until
	// 应用筛选 commits them; cancelling leaves the applied pair untouched.
	filterKind       string
	filterQuery      string
	filterOpen       bool
	filterDraftKind  string
	filterDraftQuery ui.Field
	// rangeCount is how many records the ledger and time range hold before
	// the filters. It distinguishes an empty range from a filtered-out result.
	rangeCount int

	// page is the 1-based page of the table; pageSize is the page size.
	// pageStart is where the current page begins in shown, set by table.
	page      int
	pageSize  int
	pageStart int

	list      ui.ListState
	templates *tpl.Cache
	form      composer.State
	formSpec  composer.Spec
	bounds    gfx.Rect
	rangePick datepicker.State

	// categoryList and tagList are the composer's choices, rebuilt each paint
	// into the same slices (see categoryNames / tagOptions).
	categoryList []string
	tagList      []string

	notice        string
	deletingID    string
	deleteConfirm bool
}

// New returns an empty page with its own ledger and template stores. The
// accounting parent calls SetDataSource once a workspace is open.
func New() *Model { return NewWithStores(ledger.NewStore(), tpl.NewCache()) }

// NewWithStores returns the page over the section's shared ledger and template
// stores, so the 记账 pages switch the same ledger and see the same templates.
func NewWithStores(ledgers *ledger.Store, templates *tpl.Cache) *Model {
	if ledgers == nil {
		ledgers = ledger.NewStore()
	}
	if templates == nil {
		templates = tpl.NewCache()
	}
	m := &Model{
		ledgers:    ledgers,
		ledgerID:   ledgers.Active(),
		templates:  templates,
		rangeStart: todayDate(),
		rangeEnd:   todayDate(),
		rangeGrain: datepicker.ByDay,
		page:       1,
		pageSize:   15,
		form:       composer.New(),
		rangePick:  datepicker.NewState(),
	}
	// The name is spoken, not typed into: the rows are a sentence each, so a
	// list that named them by their label would also turn typing into a search.
	m.list.Name = m.rowName
	m.formSpec = composer.Spec{
		Categories: m.categoryNames,
		TagOptions: m.tagOptions,
		Templates:  m.templateList,
		OnSave:     m.saveDraft,
		OnTemplate: m.saveTemplate,
	}
	m.refilter()
	return m
}

// SetDataSource connects the page to the workspace. Reload fills the current
// range and the composer's category/tag/template choices.
func (m *Model) SetDataSource(repo Repository, onLedgerChanged func()) {
	m.repo = repo
	m.onLedgerChanged = onLedgerChanged
	if repo == nil {
		m.records = nil
		m.labels = repository.LabelSnapshot{}
		m.ledgerID = ""
		m.refilter()
		return
	}
	m.Reload()
}

// Reload reads the active ledger's records in the current date range, plus the
// labels and templates the composer needs, and rebuilds the visible page.
func (m *Model) Reload() {
	if m.repo == nil {
		return
	}
	active := m.ledgers.Active()
	m.ledgerID = active
	if active == "" {
		m.records = nil
		m.refilter()
		return
	}
	ctx := context.Background()
	sorts := make([]repository.RecordSort, 0, len(m.sorts))
	for _, key := range m.sorts {
		sort := repository.RecordSort{Desc: key.desc}
		if key.field == sortAmount {
			sort.Field = repository.RecordSortAmount
		} else {
			sort.Field = repository.RecordSortDate
		}
		sorts = append(sorts, sort)
	}
	entries, err := m.repo.Records(ctx, repository.RecordQuery{
		LedgerID: active, StartDate: m.rangeStart, EndDate: m.rangeEnd, Sorts: sorts,
	})
	if err != nil {
		m.records = nil
		m.refilter()
		m.notice = "读取记录失败：" + err.Error()
		return
	}
	m.records = make([]record, 0, len(entries))
	for _, entry := range entries {
		m.records = append(m.records, recordFromEntry(entry))
	}
	notice := ""
	if labels, err := m.repo.Labels(ctx, active); err == nil {
		m.labels = labels
	} else {
		notice = "读取分类标签失败：" + err.Error()
	}
	if templates, err := m.repo.Templates(ctx, active); err == nil {
		list := make([]tpl.Template, 0, len(templates))
		for _, one := range templates {
			list = append(list, tpl.FromDomain(one))
		}
		m.templates.Set(active, list)
	}
	m.refilter()
	if notice != "" {
		m.notice = notice
	}
}

// recordFromEntry folds a stored record and its tag names into a row.
func recordFromEntry(entry repository.RecordEntry) record {
	outlier := false
	if strings.HasPrefix(strings.TrimSpace(entry.Record.Flags), "{") {
		var flags struct {
			Outlier bool `json:"outlier"`
		}
		if json.Unmarshal([]byte(entry.Record.Flags), &flags) == nil {
			outlier = flags.Outlier
		}
	}
	return record{
		id:           entry.Record.TransactionID,
		ledgerID:     entry.Record.LedgerID,
		kind:         entry.Record.TransactionType,
		category:     entry.Record.Category,
		description:  entry.Record.Description,
		tags:         append([]string(nil), entry.Tags...),
		amount:       entry.Record.AmountCents,
		at:           time.Unix(entry.Record.TransactionAt, 0).In(time.Local),
		outlier:      outlier,
		keyEventDate: entry.Record.KeyEventDate,
	}
}

// View declares the records page.
func (m *Model) View() {
	m.bounds = ui.PageBounds()
	if m.rangeStale {
		m.rangeStale = false
		m.Reload()
	}
	layout.Page(m.toolbar, func() {
		m.table()
		if len(m.shown) > 0 {
			m.pager()
		}
		ui.Divider()
		m.footer()
	})
	m.form.View(m.formSpec)
	m.filterView()
	m.deleteView()
}

// toolbar is the page's actions, laid out like the page's filter bar: the
// time range on the left, and the sort beside the primary action on the right.
func (m *Model) toolbar() {
	filters := func() {
		if ledger.Picker(m.ledgers) && m.onLedgerChanged != nil {
			m.onLedgerChanged()
		}
		// The same divider the tags and templates toolbars use: the ledger
		// selector stands apart from the page's own controls.
		ui.Divider().Height(24)
		if ui.Button("今天").Outline().Clicked() {
			m.setRange(todayDate(), todayDate(), datepicker.ByDay)
		}
		datepicker.Picker(&m.rangePick, datepicker.Spec{
			Label: "选择时间范围", Start: m.rangeStart, End: m.rangeEnd,
			Grain: m.rangeGrain, Grains: true, Periods: true, Viewport: m.bounds,
			OnGrain: func(grain datepicker.Grain) {
				m.rangeGrain, m.rangeStale = grain, true
			},
			OnRange: func(start, end string) {
				m.rangeStart, m.rangeEnd, m.rangeStale = start, end, true
			},
		})
	}
	actions := func() {
		// The stacked toolbar's action row has no gap of its own; keep the
		// summary and the two buttons spaced in both toolbar layouts.
		ui.Row().Gap(layout.Gap).Items(ui.Center).Children(func() {
			if m.filtersActive() {
				typography.Caption(m.filterSummary()).MaxWidth(160).Ellipsis()
			}
			filter := ui.Button("筛选").Outline()
			if m.filtersActive() {
				filter = filter.Background(state.PrimaryTint(*ui.PageTheme())).
					Color(ui.PageTheme().Primary)
			}
			if filter.Clicked() {
				m.openFilters()
			}
			if ui.Button("记一笔").Icon(icons.Plus).Clicked() {
				m.openComposer()
			}
		})
	}
	// The range picker carries its own grain strip, its two period arrows and
	// the widest date range any grain can hold, so this toolbar is the widest
	// in the application: at the minimum window the primary action moves to a
	// second row instead of sliding under the next-period arrow.
	if ui.PageBounds().Width < recordsToolbarSingleRowWidth {
		layout.StackedToolbar(filters, actions)
		return
	}
	layout.Toolbar(func() {
		filters()
		ui.Spacer()
		actions()
	})
}

func recordKindFilterLabel(kind string) string {
	if kind == "" {
		return "全部"
	}
	return kindLabel(kind)
}

// filterView is the filter dialog opened from the toolbar: the transaction
// type and the keyword, prefilled with the applied pair. Only 应用筛选 (or Enter
// in the search field) commits the draft; cancelling leaves the table as it is.
func (m *Model) filterView() {
	if !m.filterOpen {
		return
	}
	ui.Modal(&m.filterOpen, "筛选记录", ui.ModalSpec{Width: 440}, func() {
		ui.Column().FillWidth().Gap(layout.BlockGap).Children(func() {
			ui.Column().Gap(6).Children(func() {
				typography.Caption("交易类型")
				ui.Choice(&m.filterDraftKind, recordKindFilters[:], recordKindFilterLabel)
			})
			ui.Column().Gap(6).Children(func() {
				typography.Caption("搜索记录")
				field := ui.TextField(&m.filterDraftQuery, "搜索记录", "搜索描述、分类或标签").
					FillWidth().AutoFocus()
				if field.Submitted() {
					m.applyFilters()
				}
			})
		})
	}, func() {
		if m.filtersActive() {
			if ui.Button("清除筛选").Ghost().Clicked() {
				m.clearFilters()
			}
		}
		if ui.Button("取消").Secondary().Clicked() {
			m.filterOpen = false
		}
		if ui.Button("应用筛选").Clicked() {
			m.applyFilters()
		}
	})
}

// openFilters opens the dialog with the applied filters as the draft.
func (m *Model) openFilters() {
	m.filterDraftKind = m.filterKind
	m.filterDraftQuery.SetText(m.filterQuery)
	m.filterOpen = true
}

// applyFilters commits the dialog's draft and narrows the table.
func (m *Model) applyFilters() {
	m.filterKind = m.filterDraftKind
	m.filterQuery = strings.TrimSpace(m.filterDraftQuery.Text())
	m.filterOpen = false
	m.refilter()
}

// filtersActive reports whether a type or keyword narrows the rows.
func (m *Model) filtersActive() bool {
	return m.filterKind != "" || m.filterQuery != ""
}

// filterSummary names the active filters beside the toolbar's filter button.
func (m *Model) filterSummary() string {
	parts := make([]string, 0, 2)
	if m.filterKind != "" {
		parts = append(parts, kindLabel(m.filterKind))
	}
	if m.filterQuery != "" {
		parts = append(parts, "“"+m.filterQuery+"”")
	}
	return "已筛选：" + strings.Join(parts, " · ")
}

// clearFilters drops the applied and draft filters, keeping the ledger and
// time range the user chose. It also closes the filter dialog when called
// from there.
func (m *Model) clearFilters() {
	m.filterKind, m.filterQuery = "", ""
	m.filterDraftKind = ""
	m.filterDraftQuery.SetText("")
	m.filterOpen = false
	m.refilter()
}

// recordsToolbarSingleRowWidth is the window width under which the records
// toolbar stacks: the time range plus its grain strip needs about 800 px of
// content, which is a 1020 px window once the shell is taken off.
const recordsToolbarSingleRowWidth float32 = 1020

// sortHeader is a column title with a square sort button beside it. The
// button cycles the column: none, descending, ascending. Columns sort in the
// order they were chosen, so the first one clicked is the primary sort.
func (m *Model) sortHeader(label string, field sortField, width float32, end bool) {
	row := ui.Row().Width(width).Height(layout.TableHeaderHeight).Items(ui.Center).Gap(4)
	if end {
		row = row.Justify(ui.End)
	}
	row.Children(func() {
		if end {
			m.sortButton(label, field)
		}
		typography.Caption(label)
		if !end {
			m.sortButton(label, field)
		}
	})
}

// sortButton is the square button of a sortable column: a neutral up/down icon
// while the column is off, a direction icon in the primary color on an active
// tint once it sorts.
func (m *Model) sortButton(label string, field sortField) {
	theme := ui.PageTheme()
	desc, rank := m.sortState(field)
	glyph, color := icons.ArrowUpDown, theme.MutedForeground
	switch {
	case rank == 0:
	case desc:
		glyph, color = icons.ArrowUpWideNarrow, theme.Primary
	default:
		glyph, color = icons.ArrowDownNarrowWide, theme.Primary
	}
	button := ui.Row().Size(24, 24).Items(ui.Center).Justify(ui.Center).
		Radius(theme.Metrics.RadiusItem()).
		HitWith(ui.ID(), "按"+label+"排序", gfx.HitOptions{
			Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand,
			Hint: "点击切换：不排序 / 降序 / 升序",
		}).
		Focus(ui.Look{}.Ring(2, theme.Ring))
	if rank == 0 {
		button = button.Hover(ui.Look{}.Background(state.Hover(*theme))).
			Pressed(ui.Look{}.Background(state.Pressed(*theme)))
	} else {
		button = button.Background(state.PrimaryTint(*theme)).
			Hover(ui.Look{}.Background(state.PrimaryHover(*theme))).
			Pressed(ui.Look{}.Background(state.PrimaryPressed(*theme)))
	}
	button.Children(func() {
		ui.Icon(glyph).Size(14, 14).Color(color)
	})
	if button.Clicked() {
		m.cycleSort(field)
	}
}

// sortState returns the column's direction and its 1-based priority, or rank 0
// while the column is not sorting.
func (m *Model) sortState(field sortField) (desc bool, rank int) {
	for index, key := range m.sorts {
		if key.field == field {
			return key.desc, index + 1
		}
	}
	return false, 0
}

// cycleSort moves a column through none, descending and ascending. Turning a
// column on appends it, so the first column clicked is the primary sort.
func (m *Model) cycleSort(field sortField) {
	for index, key := range m.sorts {
		if key.field != field {
			continue
		}
		if key.desc {
			m.sorts[index].desc = false
		} else {
			m.sorts = append(m.sorts[:index], m.sorts[index+1:]...)
		}
		m.applySort()
		return
	}
	m.sorts = append(m.sorts, sortKey{field: field, desc: true})
	m.applySort()
}

// applySort asks SQL for the whole range in the new order. The database is the
// only sorter; refilter must not reorder rows, or the visible page would differ
// from a fresh query.
func (m *Model) applySort() {
	if m.repo == nil {
		m.refilter()
		return
	}
	m.Reload()
}

// table is the column header and the scrolling rows.
func (m *Model) table() {
	ui.Column().Grow(1).FillWidth().Children(func() {
		layout.TableHeader(layout.TableHeaderSpec{PadX: layout.Inset, Gap: layout.ColumnGap}, func() {
			m.sortHeader("日期", sortDate, recordDateWidth, false)
			typography.Caption("类型").Width(recordTypeWidth)
			typography.Caption("分类").Width(recordCategoryWidth).TextCenter()
			typography.Caption("标签").Width(recordTagsWidth)
			typography.Caption("描述").Grow(1).MinWidth(recordDescriptionMin)
			typography.Caption("标记").Width(recordMarksWidth).TextCenter()
			m.sortHeader("金额", sortAmount, recordAmountWidth, true)
		})
		if len(m.shown) == 0 {
			m.empty()
			return
		}
		m.page = min(max(m.page, 1), m.pageCount())
		m.pageStart = (m.page - 1) * m.pageSize
		end := min(m.pageStart+m.pageSize, len(m.shown))
		ui.List(&m.list, end-m.pageStart, m.row).Label("记录").Grow(1)
	})
}

// row declares one record: date and time, type, category, tags, description and
// the signed amount.
func (m *Model) row(r ui.ListRow) {
	rec := &m.shown[m.pageStart+r.Index]
	theme := ui.PageTheme()
	r.Element = layout.FocusRing(layout.TableRow(r.Element), r.Focused())
	if r.Selected() {
		r.Element.Background(theme.Accent)
	}

	typography.Body(rec.at.Format("01-02")).Width(recordDateWidth).Ellipsis()

	color := kindColor(*theme, rec.kind)
	typography.Body(kindLabel(rec.kind)).Width(recordTypeWidth).Color(color)
	typography.Body(rec.category).Width(recordCategoryWidth).TextCenter().Ellipsis()

	tag.List(rec.tags, recordTagsWidth)

	description := rec.description
	if description == "" {
		description = "—"
	}
	typography.Body(description).Grow(1).MinWidth(recordDescriptionMin).Ellipsis()
	ui.Row().Width(recordMarksWidth).Items(ui.Center).Justify(ui.Center).Gap(6).
		Children(func() {
			if rec.outlier {
				mark := outlierColor(*theme)
				typography.Caption("离群值").Color(mark).
					Background(semantic.Tint(mark)).PadSides(1, 6, 1, 6).Radius(4)
			}
			if rec.keyEventDate != "" {
				ui.Text("★").FontSize(typography.SizeCaption).Color(outlierColor(*theme))
			}
		})
	typography.Body(rec.signedAmount()).Width(recordAmountWidth).TextEnd().Mono().
		Color(color)

	// The operation column's three actions live on the row's context menu.
	id := rec.id
	ui.ContextMenu(r.Element, func(menu *ui.MenuItems) {
		if menu.Item("编辑记录").Clicked() {
			m.openEdit(id)
		}
		menu.Sub("复制到其他账本", func(sub *ui.MenuItems) {
			for _, target := range m.ledgers.List() {
				if target.ID == m.ledgerID {
					continue
				}
				if sub.Item(target.Name).Clicked() {
					m.syncTo(id, target.ID)
				}
			}
		})
		menu.Separator()
		if menu.Item("删除记录").Destructive().Clicked() {
			m.deletingID, m.deleteConfirm = id, true
		}
	})
}

// rowName is row i's name for assistive technology: the date, type, category,
// description and amount, read as the sentence the row shows. A row keeps no
// label of its own — the table is not a search field — so this is the one place
// the columns become words.
func (m *Model) rowName(i int) string {
	at := m.pageStart + i
	if at < 0 || at >= len(m.shown) {
		return ""
	}
	rec := &m.shown[at]
	parts := []string{rec.at.Format(dateLayout), kindLabel(rec.kind)}
	for _, part := range append([]string{rec.category}, rec.tags...) {
		if part != "" {
			parts = append(parts, part)
		}
	}
	if rec.description != "" {
		parts = append(parts, rec.description)
	}
	if rec.outlier {
		parts = append(parts, "离群值")
	}
	if rec.keyEventDate != "" {
		parts = append(parts, "关联事件")
	}
	return strings.Join(append(parts, rec.signedAmount()), " ")
}

// empty is what the content area says when nothing is left. A time range with
// no records offers the neighbouring ranges; rows hidden by the page's own
// filters say so and offer to clear them.
func (m *Model) empty() {
	if m.rangeCount > 0 {
		emptystate.Page(&icons.Search, "没有匹配的记录", "换个搜索词或交易类型，也可以直接记一笔。", func() {
			if m.filtersActive() {
				if ui.Button("清除筛选").Outline().Clicked() {
					m.clearFilters()
				}
			}
			if ui.Button("记一笔").Clicked() {
				m.openComposer()
			}
		})
		return
	}
	emptystate.Page(&icons.Wallet, "这个时间范围里没有记录", "换个时间范围，或直接记一笔。", func() {
		if ui.Button("上月").Secondary().Clicked() {
			m.lastMonth()
		}
		if ui.Button("今年").Secondary().Clicked() {
			m.thisYear()
		}
		if ui.Button("记一笔").Clicked() {
			m.openComposer()
		}
	})
}

// CloseOverlays closes the panels this page floats over itself: the range picker
// and the composer with everything it floats.
func (m *Model) CloseOverlays() {
	m.rangePick.Open = false
	m.form.Close()
	m.filterOpen = false
	m.deletingID, m.deleteConfirm = "", false
}

// lastMonth shows the whole previous month.
func (m *Model) lastMonth() {
	now := time.Now()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, -1, 0)
	m.setRange(first.Format(dateLayout), first.AddDate(0, 1, -1).Format(dateLayout), datepicker.ByMonth)
}

// thisYear shows the whole current year.
func (m *Model) thisYear() {
	now := time.Now()
	m.setRange(time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.Local).Format(dateLayout),
		time.Date(now.Year(), 12, 31, 0, 0, 0, 0, time.Local).Format(dateLayout), datepicker.ByYear)
}

// footer is the records' 收入 / 支出 / 转账 summary and the visible row count.
func (m *Model) footer() {
	theme := ui.PageTheme()
	layout.Footer(false, func() {
		layout.Reading(domain.KindIncome.Label(), domain.CentsToYuan(m.stats[0]), "",
			kindColor(*theme, kindIncome))
		layout.Reading(domain.KindExpense.Label(), domain.CentsToYuan(m.stats[1]), "",
			kindColor(*theme, kindExpense))
		layout.Reading(domain.KindTransfer.Label(), domain.CentsToYuan(m.stats[2]), "",
			kindColor(*theme, kindTransfer))
		ui.Spacer()
		if m.notice != "" {
			typography.Caption(m.notice).MaxWidth(560).Ellipsis()
		}
	})
}

// pager is the shared pagination bar: total, page-size select and Viva pages.
func (m *Model) pager() {
	pagination.Bar(pagination.Spec{
		Total: len(m.shown),
		Page:  m.page,
		Size:  &m.pageSize,
		OnPage: func(page int) {
			m.page = page
			m.list.Select(-1)
		},
		OnPageSize: func(size int) {
			m.pageSize = size
			m.refilter()
		},
	})
}

// pageCount is how many pages the current rows take.
func (m *Model) pageCount() int {
	if len(m.shown) == 0 || m.pageSize <= 0 {
		return 1
	}
	return max((len(m.shown)+m.pageSize-1)/m.pageSize, 1)
}

// refilter recomputes the visible rows and the statistics.
func (m *Model) refilter() {

	m.notice = ""
	m.shown = m.shown[:0]
	m.stats = [3]int64{}
	m.rangeCount = 0
	query := strings.ToLower(m.filterQuery)
	for _, rec := range m.records {
		if rec.ledgerID != m.ledgerID {
			continue
		}
		day := rec.at.Format(dateLayout)
		if m.rangeStart != "" && day < m.rangeStart {
			continue
		}
		if m.rangeEnd != "" && day > m.rangeEnd {
			continue
		}
		m.rangeCount++
		if query != "" && !rec.matches(query) {
			continue
		}
		if m.filterKind != "" && rec.kind != m.filterKind {
			continue
		}
		m.shown = append(m.shown, rec)
		switch rec.kind {
		case kindIncome:
			m.stats[0] += rec.amount
		case kindExpense:
			m.stats[1] += rec.amount
		case kindTransfer:
			m.stats[2] += rec.amount
		}
	}

	m.page = 1
	m.list.Select(-1)
}

// matches reports whether a record contains the already lower-cased search
// text in any field the record is read by: its description, category, tags or
// type name.
func (rec record) matches(query string) bool {
	if strings.Contains(strings.ToLower(rec.description), query) ||
		strings.Contains(strings.ToLower(rec.category), query) ||
		strings.Contains(strings.ToLower(kindLabel(rec.kind)), query) {
		return true
	}
	for _, tag := range rec.tags {
		if strings.Contains(strings.ToLower(tag), query) {
			return true
		}
	}
	return false
}

// dateLayout is the local YYYY-MM-DD form the page compares its dates in.
const dateLayout = "2006-01-02"

// todayDate is today as the page's ranges hit.
func todayDate() string { return time.Now().Format(dateLayout) }

// setRange applies a new visible range from a control of the page. The next
// paint reloads the rows from the workspace; reloading here would query SQLite
// while a callback is still painting.
func (m *Model) setRange(start, end string, grain datepicker.Grain) {
	m.rangeStart, m.rangeEnd, m.rangeGrain = start, end, grain
	m.rangeStale = true
}

func (r record) signedAmount() string {
	switch r.kind {
	case kindIncome:
		return "+" + domain.CentsToYuan(r.amount)
	case kindExpense:
		return "-" + domain.CentsToYuan(r.amount)
	}
	return domain.CentsToYuan(r.amount)
}

func kindLabel(kind string) string {
	if parsed, ok := domain.ParseTransactionKind(kind); ok {
		return parsed.Label()
	}
	return kind
}

func kindValue(label string) string {
	return string(domain.TransactionKindForLabel(label))
}

// kindColor and outlierColor are the theme's data tokens, reached through the
// shared semantic package: the table, the type chips and the analysis charts
// read the same three colors, in both appearances.
func outlierColor(theme gfx.Theme) gfx.Color { return semantic.Outlier(theme) }

func kindColor(theme gfx.Theme, kind string) gfx.Color { return semantic.Kind(theme, kind) }
