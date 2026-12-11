// Package settings is the 设置 section. It is a page in the shell's content
// area, not a dialog: the application's navigation rail stays visible and the
// settings replace the functional page.
//
// The layout: the sections are a list on the left, and the chosen section is a
// title plus grouped cards on the right. The page declares one seam per section
// (Spec's six section types) instead of one union every section reaches into;
// the shell adapts the running application to the chosen section's seam. The
// configuration itself belongs to the shell, so the page holds none of it.
package settings

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/datepicker"
	"transactions/internal/components/layout"
	"transactions/internal/components/state"
	"transactions/internal/components/typography"
	"transactions/internal/config"
	"transactions/internal/domain"
	"transactions/internal/icons"
	"transactions/internal/pages/page"
	"transactions/internal/pages/settings/controls"
)

type tab uint8

const (
	tabGeneral tab = iota
	tabLedgers
	tabStockSettings
	tabDiary
	tabNotes
	tabData
	tabAbout
)

// The page's own measurements: the shared rail width and the navigation rows.
const (
	navWidth      = layout.RailWidth
	navEntryHigh  = float32(36)
	navEntrySpace = float32(4)
)

// section is one category of the panel, in the order the list shows.
type section struct {
	tab   tab
	key   string
	title string
}

// Section keys are the stable names the shell's snapshot builder switches on.
const (
	SectionGeneral = "general"
	SectionLedgers = "ledgers"
	SectionStock   = "stock"
	SectionDiary   = "diary"
	SectionNotes   = "notes"
	SectionData    = "data"
	SectionAbout   = "about"
)

var sections = [...]section{
	{
		tab:   tabGeneral,
		key:   SectionGeneral,
		title: "通用设置",
	},
	{
		tab:   tabLedgers,
		key:   SectionLedgers,
		title: "账本管理",
	},
	{
		tab:   tabStockSettings,
		key:   SectionStock,
		title: "股票设置",
	},
	{
		tab:   tabDiary,
		key:   SectionDiary,
		title: "日记配置",
	},
	{
		tab:   tabNotes,
		key:   SectionNotes,
		title: "笔记设置",
	},
	{
		tab:   tabData,
		key:   SectionData,
		title: "数据备份",
	},
	{
		tab:   tabAbout,
		key:   SectionAbout,
		title: "关于软件",
	},
}

// sectionOf returns the section entry for a tab. The nav may be reordered
// without the enum order having to match the array indexes.
func sectionOf(tab tab) section {
	for _, entry := range sections {
		if entry.tab == tab {
			return entry
		}
	}
	return sections[0]
}

// Spec is what the shell hands the page: one small seam per section. A section
// sees only its own data and commands, so adding a field lands in one place and
// a section cannot reach for another's. The shell stays the composition root —
// it owns the active ledger / stock account / diary book the pages share, and
// the platform work that leaves the window — and adapts those here. Each
// command returns an error; the page shows it as a toast and leaves the value
// to the shell.
type Spec struct {
	General GeneralSection
	Ledgers LedgerSection
	Stock   StockSection
	Diary   DiarySection
	Notes   NotesSection
	Data    DataSection
	About   AboutSection
}

// GeneralSection is 通用设置: the configuration's current values and the
// commands that write it.
type GeneralSection struct {
	Workspace     string
	Appearance    config.Appearance
	CloseBehavior config.CloseBehavior
	Features      config.FeatureFlags
	// TrayAvailable says whether the application could put an icon in the
	// system's status area. Without one, 最小化到托盘 would hide the window with
	// no way back, so the close behavior row explains that it quits instead.
	TrayAvailable bool

	PickWorkspace    func() error
	SetAppearance    func(config.Appearance) error
	SetCloseBehavior func(config.CloseBehavior) error
	SetFeature       func(config.FeatureKey, bool) error
}

// LedgerSection is 账本管理: the open workspace's ledgers, the one the accounting
// pages are reading, and the three commands that change them.
type LedgerSection struct {
	List   []domain.Ledger
	Active string

	Create func(name, description string) error
	Update func(id, name, description string) error
	Delete func(id string) error
}

// StockSection is 股票设置: the workspace's stock accounts, the one the 股票 tabs
// show, the active account's settings and the commands that write them.
type StockSection struct {
	Accounts []domain.StockAccount
	Active   string
	Config   *StockConfig
	Error    string

	Create    func(name, description string) error
	Update    func(id, name, description string) error
	Delete    func(id string) error
	SetActive func(id string) error

	SaveTags     func(tags []string) ([]string, error)
	SaveTemplate func(template string, daily *string) (domain.StockReviewSetting, error)
	SaveFee      func(fee domain.RoundFee) error
	Rollback     func() (domain.StockOperationRollback, error)
	Archive      func(name string) error
	Reset        func() error
}

// DiarySection is 日记配置: the workspace's diary books, the one the 日记 page
// shows, and the commands that change or move them.
type DiarySection struct {
	Books  []domain.DiaryBook
	Active string

	Create func(name, description string) error
	Update func(id, name, description string) error
	Delete func(id string) error
	// Import and Export ask the user for a directory and move the files, so the
	// page stays free of the file system. nil means no workspace is open and the
	// buttons are disabled.
	Import func() (DiaryImport, error)
	Export func(scope domain.DiaryExportScope, period string) (DiaryExport, error)
}

// NotesSection is 笔记设置: how wide the note's page is, and the command that
// writes it. The page owns the measure; the shell keeps the configuration and
// hands the same size to the 笔记 page, so both read one value.
type NotesSection struct {
	Page config.NotePage

	SetPageSize func(config.NotePage) error
}

// DataSection is 数据备份: the backup directory, the recent workspaces and the
// commands that write, restore and show the files.
type DataSection struct {
	Workspace  string
	Directory  string
	AutoBackup bool
	Recent     []string

	PickWorkspace func() error
	BackupNow     func() (BackupResult, error)
	List          func() ([]BackupEntry, error)
	Restore       func(BackupEntry) error
	Delete        func(BackupEntry) error
	PickRestore   func() (BackupEntry, bool, error)
	ChangeDir     func() error
	// Reveal shows a directory in the system file manager — the 打开 keys — and
	// runs after the paint, like every command that leaves the window.
	Reveal        func(string) error
	SetAutoBackup func(bool) error
	OpenRecent    func(string) error
	RemoveRecent  func(string) error
}

// AboutSection is 关于软件: the links, the clipboard, the update proxy and the
// update task.
type AboutSection struct {
	OpenURL  func(target string) error
	CopyText func(value string) error

	// Proxy: only the update check and the download go through it; quotes and
	// the ladder connect directly. The shell validates it and keeps it in the
	// config.
	Proxy         config.ProxySetting
	ProxyResolved string
	SaveProxy     func(config.ProxySetting) (config.ProxySetting, error)
	TestProxy     func(config.ProxySetting) (ProxyTestResult, error)

	// Version is the running build; the page owns the visible update state and
	// the release-notes modal, the shell fetches, downloads and starts the
	// installer.
	Version    string
	Check      func(context.Context) (UpdateRelease, error)
	Download   func(context.Context, string, string, func(UpdateProgress)) (string, error)
	Install    func(string) error
	Invalidate func()
}

// DiaryImport is what one batch import did, as the section's status line reads
// it. Canceled is the user closing the directory picker: nothing to report.
type DiaryImport struct {
	Canceled bool
	Imported int
	Total    int
	Failures []string
}

// DiaryExport is what one export wrote. Canceled is the same closed picker.
type DiaryExport struct {
	Canceled bool
	Written  int
	Total    int
	Failures []string
}

// appearanceOptions is the segmented 外观 control, in the page's order.
var appearanceOptions = [...]config.Appearance{
	config.AppearanceLight, config.AppearanceDark, config.AppearanceSystem,
}

func appearanceLabel(value config.Appearance) string {
	switch value {
	case config.AppearanceLight:
		return "浅色"
	case config.AppearanceDark:
		return "深色"
	}
	return "跟随系统"
}

// notePageModes is the segmented 页面大小 control, in the page's order.
var notePageModes = [...]config.NotePageMode{config.NotePageA4, config.NotePageRatio}

// notePageModeLabel is what a mode is called in the segmented control.
func notePageModeLabel(mode config.NotePageMode) string {
	if mode == config.NotePageRatio {
		return "按比例"
	}
	return "A4"
}

// closeBehaviorOptions is the segmented 关闭行为 control.
var closeBehaviorOptions = [...]config.CloseBehavior{
	config.CloseQuit, config.CloseTray, config.CloseAsk,
}

func closeBehaviorLabel(value config.CloseBehavior) string {
	switch value {
	case config.CloseQuit:
		return "直接退出"
	case config.CloseTray:
		return "最小化到托盘"
	}
	return "每次询问"
}

// featureRows are the six feature switches in the settings page's order.
var featureRows = [...]struct {
	key   config.FeatureKey
	title string
}{
	{config.FeatureAccounting, "记账"},
	{config.FeatureStock, "股票"},
	{config.FeatureTodo, "待办"},
	{config.FeatureKeyEvent, "事件"},
	{config.FeatureDiary, "日记"},
	{config.FeatureNotes, "笔记"},
}

var (
	_ page.Page  = (*Model)(nil)
	_ page.Keyer = (*Model)(nil)
)

// generalState is 通用设置's own scroll.
type generalState struct {
	scroll layout.PageScroll
}

// ledgerState is 账本管理's own scroll, dialog and confirmation.
type ledgerState struct {
	scroll layout.PageScroll
	form   nameForm
	remove deleteConfirm
}

// Model is the settings page's state: the chosen section, kept while the shell
// shows another page and back, and the toast a failed write reports.
type Model struct {
	tab     tab
	toaster ui.Toaster

	// spec is the snapshot the shell last handed in; the page repaints from
	// this and never reads a repository itself.
	spec Spec

	generalSection generalState
	ledgerSection  ledgerState
	// stock is 股票设置's drafts; its data is Spec.Stock.
	stock stockState

	diarySection
	notesSection
	dataSection
	aboutSection
}

// notesSection is 笔记设置's own scroll, the slider's value and the width it
// still has to write. The slider is dragged frame by frame; the value is saved
// once the pointer lets go, so a drag is one write instead of sixty.
type notesSection struct {
	scroll layout.PageScroll

	// scale is the slider's value in percent.
	scale ui.SliderState
	// configured is the width the last snapshot named, so a new one is read
	// into the slider and the same one is not written back over a drag.
	configured int
	// pending is a width the user has changed and the page has not written yet.
	pending bool
}

// diarySection is 日记配置's own scroll, draft, dialog and confirmation.
type diarySection struct {
	scroll layout.PageScroll

	// diary is the export scope, the period it picked, and the last command's
	// status or failures.
	diary diaryState

	// form is the 新建 / 编辑日记本 dialog; remove confirms a deletion.
	form   nameForm
	remove deleteConfirm
}

// dataSection is 数据备份's own scroll and the entries it loads lazily.
type dataSection struct {
	scroll layout.PageScroll

	// backupTab is the section the entries belong to; they are loaded when the
	// section becomes visible, then after every write.
	backupTab       tab
	backupLoaded    bool
	backupEntries   []BackupEntry
	backupError     string
	backupRestore   BackupEntry
	backupRestoreOn bool
	backupDelete    BackupEntry
	backupDeleteOn  bool
}

// aboutSection is 关于软件's own scroll, the update proxy draft and the update
// state. The update entry stays here.
type aboutSection struct {
	scroll layout.PageScroll

	// The proxy URL is edited locally until 保存, while the mode is written
	// immediately like the other segmented controls.
	proxyLoaded bool
	proxyURL    string
	proxyMode   config.ProxyMode
	proxyState  string

	proxyEffect   *ui.EffectState[ProxyTestResult, config.ProxySetting]
	proxyTestFn   func(config.ProxySetting) (ProxyTestResult, error)
	proxyTestAsk  config.ProxySetting
	proxyTestKey  string
	proxyTestDone string

	// One lookup and one download at a time, with the release notes in a modal.
	// The work starts where the button is pressed and lives until the app exits;
	// leaving 设置 does not cancel it. Progress arrives through updateMu; finished
	// work arrives on updateResults and is applied by the next settings paint.
	updateStatus    string
	updateRelease   UpdateRelease
	updateError     string
	updatePath      string
	updateNotesOpen bool
	updateMu        sync.Mutex
	updatePercent   int
	updateSpeed     string
	// updateCheckedAt is when the last answer came back: the row keeps it, so a
	// re-check that finds nothing new still says that it ran.
	updateCheckedAt time.Time

	updateCtx        context.Context
	updateCancel     context.CancelFunc
	updateTaskCancel context.CancelFunc
	updateTaskID     int
	updateResults    chan updateResult
}

// diaryState is the 日记配置 section's draft: the export scope, the period it
// applies to, that period's picker, and the last command's result.
type diaryState struct {
	scope   domain.DiaryExportScope
	period  string
	pick    datepicker.State
	status  string
	failure string
}

// nameForm is one 名称 + 描述 record being created or edited: a ledger, a
// stock account or a diary book. The field states persist across paints.
type nameForm struct {
	open        bool
	id          string
	name        string
	description string
	nameField   ui.FormFieldState
	descField   ui.FormFieldState
	err         string
}

// nameFormLabels are the words a caller gives the shared form.
type nameFormLabels struct {
	CreateTitle            string
	EditTitle              string
	CreateSubmit           string
	SaveSubmit             string
	NamePlaceholder        string
	DescriptionPlaceholder string
	EmptyError             string
}

// openWith raises the form for a create (empty id) or an edit.
func (f *nameForm) openWith(id, name, description string) {
	*f = nameForm{open: true, id: id, name: name, description: description}
}

// errNameFormKeepOpen leaves the form open when the shell has not wired the
// command; the old per-section submits stayed open in that case too.
var errNameFormKeepOpen = errors.New("")

// dialog paints the shared form and returns true when a successful save closed
// it, so the caller can show its own toast. The name and description are
// trimmed before they are written.
func (f *nameForm) dialog(c ui.C, labels nameFormLabels, save func(id, name, description string) error) bool {
	if !f.open {
		return false
	}
	title, submit := labels.CreateTitle, labels.CreateSubmit
	if f.id != "" {
		title, submit = labels.EditTitle, labels.SaveSubmit
	}
	// FormField reserves a description row and an error row this form does not
	// use; pinning each field to the control's own two-row height keeps the
	// dialog compact, as the record composer does.
	fieldHeight := c.Theme().Metrics.ControlHeight * 2
	saved := false
	ui.Modal(c, &f.open, title, ui.ModalSpec{Width: 420}, func() {
		ui.Column(c).Children(func() {
			ui.FormField(c, &f.nameField, "名称").Height(fieldHeight).Children(func() {
				ui.TextField(c, &f.name, "名称", labels.NamePlaceholder).AutoFocus()
			})
			ui.FormField(c, &f.descField, "描述").Height(fieldHeight).Children(func() {
				ui.TextField(c, &f.description, "描述", labels.DescriptionPlaceholder)
			})
			if f.err != "" {
				typography.Caption(c, f.err).Color(c.Theme().Danger)
			}
		})
	}, func() {
		if ui.Button(c, "取消").Outline().Clicked() {
			f.open = false
		}
		if ui.Button(c, submit).Clicked() {
			name := strings.TrimSpace(f.name)
			if name == "" {
				f.err = labels.EmptyError
				return
			}
			if err := save(f.id, name, strings.TrimSpace(f.description)); err != nil {
				if errors.Is(err, errNameFormKeepOpen) {
					return
				}
				f.err = err.Error()
				return
			}
			f.open = false
			saved = true
		}
	})
	return saved
}

// deleteConfirm names the record a confirmation is open for.
type deleteConfirm struct {
	open bool
	id   string
	name string
}

var bookNameForm = nameFormLabels{
	CreateTitle: "新建日记本", EditTitle: "编辑日记本",
	CreateSubmit: "创建", SaveSubmit: "保存",
	NamePlaceholder: "例如：旅行日记", DescriptionPlaceholder: "例如：出差与旅行",
	EmptyError: "日记本名称不能为空",
}

var ledgerNameForm = nameFormLabels{
	CreateTitle: "新增账本", EditTitle: "编辑账本",
	CreateSubmit: "创建", SaveSubmit: "保存",
	NamePlaceholder: "例如：家庭账本", DescriptionPlaceholder: "例如：日常开销与储蓄",
	EmptyError: "账本名称不能为空",
}

var stockNameForm = nameFormLabels{
	CreateTitle: "新增股票账户", EditTitle: "编辑股票账户",
	CreateSubmit: "创建", SaveSubmit: "保存",
	NamePlaceholder: "例如：主账户", DescriptionPlaceholder: "例如：长期持有",
	EmptyError: "股票账户名称不能为空",
}

// New returns the settings page on 通用设置.
func New() *Model {
	m := &Model{}
	m.proxyEffect = ui.NewEffectKeyed(func(_ context.Context, setting config.ProxySetting) (ProxyTestResult, error) {
		if m.proxyTestFn == nil {
			return ProxyTestResult{}, nil
		}
		return m.proxyTestFn(setting)
	})
	m.aboutSection.updateCtx, m.aboutSection.updateCancel = context.WithCancel(context.Background())
	m.aboutSection.updateResults = make(chan updateResult, 8)
	return m
}

// Key gives the section's scroller PageUp and PageDown, so a window too short
// for the page still reaches every control on it.
func (m *Model) Key(event gfx.KeyEvent) gfx.EventResult {
	switch m.tab {
	case tabGeneral:
		return m.generalSection.scroll.Key(event)
	case tabLedgers:
		return m.ledgerSection.scroll.Key(event)
	case tabStockSettings:
		return m.stock.scroll.Key(event)
	case tabDiary:
		return m.diarySection.scroll.Key(event)
	case tabNotes:
		return m.notesSection.scroll.Key(event)
	case tabData:
		return m.dataSection.scroll.Key(event)
	case tabAbout:
		return m.aboutSection.scroll.Key(event)
	}
	return m.generalSection.scroll.Key(event)
}

// SetSnapshot hands the page the section's read snapshot. The shell rebuilds it
// only when that section's data changed.
func (m *Model) SetSnapshot(spec Spec) { m.spec = spec }

// Section names the chosen panel section for the shell's snapshot builder.
func (m *Model) Section() string { return sectionOf(m.tab).key }

// View declares the page: the category list, a divider and the chosen section.
func (m *Model) View(c ui.C) {
	m.drainUpdateResults()
	spec := m.spec
	// The slider shows the configured width whenever a snapshot arrives; a drag
	// in progress or a width not yet written is never overwritten under the
	// pointer.
	if !m.notesSection.scale.Dragging() && !m.notesSection.pending &&
		m.notesSection.configured != spec.Notes.Page.Scale {
		m.notesSection.configured = spec.Notes.Page.Scale
		m.notesSection.scale.Value = float32(spec.Notes.Page.Scale)
	}
	if m.backupTab != m.tab {
		m.backupTab = m.tab
		m.backupLoaded = false
	}
	ui.Row(c).Fill().Children(func() {
		m.nav(c)
		// A vertical divider is a Divider in a Row.
		ui.Divider(c)
		m.page(c, sectionOf(m.tab), spec)
	})
	switch m.tab {
	case tabLedgers:
		m.ledgerDialog(c, spec)
		m.ledgerDeleteDialog(c, spec)
	case tabStockSettings:
		m.stockAccountDialog(c, spec)
		m.stockAccountDeleteDialog(c, spec)
		m.stockTemplateDialog(c, spec)
		m.stockFeeDialog(c, spec)
		m.stockOperationsDialog(c, spec)
		m.stockArchiveDialog(c, spec)
		m.stockResetDialog(c, spec)
	case tabDiary:
		m.bookDialog(c, spec)
		m.bookDeleteDialog(c, spec)
	case tabData:
		m.backupRestoreDialog(c, spec)
		m.backupDeleteDialog(c, spec)
	}
	ui.Toasts(c, &m.toaster)
}

// nav is the category list: the panel's name over one row per section, the
// chosen row filled and the others quiet.
func (m *Model) nav(c ui.C) {
	theme := c.Theme()
	layout.Rail(c, navWidth, func(c ui.C) {
		// The rail's own name starts on the same line as the section title in
		// the reading column, so the two 20px titles read as one header row.
		typography.Title(c, "设置").
			MarginSides(layout.GroupGap+layout.Gap, layout.Gap, layout.BlockGap, layout.GroupGap)
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Gap(navEntrySpace).MarginBottom(8).Children(func() {
				for index := range sections {
					entry := &sections[index]
					active := m.tab == entry.tab
					c.KeyInt(index)
					row := ui.Row(c).Height(navEntryHigh).Shrink(0).MarginX(layout.BlockGap).
						PadSides(0, layout.Gap, 0, layout.BlockGap).Items(ui.Center).
						Radius(theme.Metrics.RadiusControl)
					if active {
						row = row.Background(theme.Accent)
					}
					row = row.HitWith(ui.ID(c), entry.title,
						gfx.HitOptions{Role: gfx.RoleMenuItem, Selected: active}).
						Hover(ui.Look{}.Background(state.Hover(*theme))).
						Focus(ui.Look{}.Ring(2, theme.Ring))
					foreground := theme.MutedForeground
					if active {
						foreground = theme.AccentForeground
					}
					row.Children(func() {
						typography.Body(c, entry.title).
							Color(foreground).Grow(1).Ellipsis()
					})
					if row.Clicked() {
						m.tab = entry.tab
					}
				}
			})
		})
	})
}

// page is the chosen section: its title and its controls, in the section's own
// scroll viewport.
func (m *Model) page(c ui.C, entry section, spec Spec) {
	switch entry.tab {
	case tabGeneral:
		m.general(c, spec)
	case tabLedgers:
		m.ledgers(c, spec)
	case tabStockSettings:
		m.stockSettingsSection(c, spec)
	case tabDiary:
		m.diaryConfig(c, spec)
	case tabNotes:
		m.notesSettings(c, spec)
	case tabData:
		m.dataBackup(c, spec)
	case tabAbout:
		m.about(c, spec)
	}
}

// general is 通用设置: the application's own preferences and the optional features'
// switches, each its own named group — the same rhythm as 关于软件 (版本信息 / 更新 /
// 项目) and 日记配置 (日记本 / 导入导出). The switches used to be a section
// of their own; they act on the navigation rather than on a page of it, so they
// belong beside the other things the application itself sets. The update proxy is
// not here: it belongs to updating, so it is the second row of 关于软件's 更新 card.
func (m *Model) general(c ui.C, spec Spec) {
	controls.Page(c, &m.generalSection.scroll, "通用设置",
		controls.GroupSpec{Title: "常规", Body: func() { m.generalPreferences(c, spec) }},
		controls.GroupSpec{Title: "功能开关", Body: func() { m.featureSwitches(c, spec) }},
	)
}

// generalPreferences is 常规: the workspace, the appearance and the close
// behavior.
func (m *Model) generalPreferences(c ui.C, spec Spec) {
	trayNote := ""
	if !spec.General.TrayAvailable {
		trayNote = "当前系统没有可用的托盘，选「最小化到托盘」时关闭会直接退出。"
	}
	controls.Row(c, "工作空间", workspaceNote(spec.General.Workspace), func() {
		if ui.Button(c, "切换").Secondary().Clicked() {
			pick := spec.General.PickWorkspace
			c.After(func() { m.report("打开工作空间失败", pick) })
		}
	})
	ui.Divider(c)
	controls.Row(c, "外观", "", func() {
		value := spec.General.Appearance
		if ui.Choice(c, &value, appearanceOptions[:], appearanceLabel).Changed() {
			m.report("保存外观失败", func() error { return spec.General.SetAppearance(value) })
		}
	})
	ui.Divider(c)
	controls.Row(c, "关闭行为", trayNote, func() {
		value := spec.General.CloseBehavior
		if ui.Choice(c, &value, closeBehaviorOptions[:], closeBehaviorLabel).Changed() {
			m.report("保存关闭行为失败", func() error { return spec.General.SetCloseBehavior(value) })
		}
	})
}

// featureSwitches is 功能开关: one switch per optional feature. Turning one off
// takes its section out of the navigation at once, which is why the group says
// so rather than leaving the reader to discover it.
func (m *Model) featureSwitches(c ui.C, spec Spec) {
	for index, entry := range featureRows {
		if index > 0 {
			ui.Divider(c)
		}
		entry := entry
		controls.Row(c, entry.title, "", func() {
			on := spec.General.Features.Enabled(entry.key)
			// The row's title already says what this switch is; the label
			// stays for assistive technology and for the tests.
			if ui.Switch(c, &on, "").Label(entry.title + "功能开关").Changed() {
				m.report("保存功能开关失败", func() error { return spec.General.SetFeature(entry.key, on) })
			}
		})
	}
}

// ledgers is 账本管理, its own section of the panel: one card, one row per
// ledger with its description, an edit and a delete command, and 新增账本 as the
// card's last row. A ledger the accounting pages are reading is marked 当前; the
// last one cannot be deleted, because accounting always needs one to read.
func (m *Model) ledgers(c ui.C, spec Spec) {
	controls.Page(c, &m.ledgerSection.scroll, "账本管理", controls.GroupSpec{Body: func() { m.ledgerRows(c, spec) }})
}

func (m *Model) ledgerRows(c ui.C, spec Spec) {
	theme := c.Theme()
	metrics := theme.Metrics
	if len(spec.Ledgers.List) == 0 {
		controls.Row(c, "还没有账本", "打开工作空间后可以在这里新增、重命名或删除账本。", nil)
		return
	}
	for index := range spec.Ledgers.List {
		if index > 0 {
			ui.Divider(c)
		}
		one := spec.Ledgers.List[index]
		controls.Row(c, one.Name, describe(one.Description), func() {
			if spec.Ledgers.Active == one.ID {
				typography.Caption(c, "当前")
			}
			if ui.Button(c, "编辑账本 "+one.Name).Ghost().Icon(icons.Pencil).
				IconOnly().Tooltip("编辑名称与描述").Clicked() {
				m.openLedgerForm(spec, one.ID)
			}
			// The last ledger stays: a workspace without one would reopen on
			// a fresh 默认账本, as if the deletion had failed.
			last := len(spec.Ledgers.List) <= 1
			remove := ui.Button(c, "删除账本 "+one.Name).Ghost().Icon(icons.Trash2).
				IconOnly().Disabled(last)
			if last {
				remove = remove.Tooltip("至少保留一个账本")
			} else {
				remove = remove.Tooltip("删除账本")
			}
			if remove.Clicked() {
				m.ledgerSection.remove = deleteConfirm{open: true, id: one.ID, name: one.Name}
			}
		})
	}
	ui.Divider(c)
	// The action row is a 32 px button with a gap around it: shorter than a
	// settings row, because it acts on the list rather than setting it.
	ui.Row(c).Height(metrics.ControlHeight + 2*metrics.GapItem).FillWidth().
		PadX(metrics.PadSurface).Items(ui.Center).Children(func() {
		if ui.Button(c, "新增账本").Ghost().Icon(icons.Plus).Clicked() {
			m.openLedgerForm(spec, "")
		}
	})
}

// openLedgerForm raises the create dialog, or the edit dialog prefilled with the
// chosen ledger.
func (m *Model) openLedgerForm(spec Spec, id string) {
	name, description := "", ""
	for _, one := range spec.Ledgers.List {
		if one.ID == id {
			name, description = one.Name, one.Description
		}
	}
	m.ledgerSection.form.openWith(id, name, description)
}

// ledgerDialog is the shared 名称 + 描述 form for a ledger.
func (m *Model) ledgerDialog(c ui.C, spec Spec) {
	created := m.ledgerSection.form.id == ""
	if m.ledgerSection.form.dialog(c, ledgerNameForm, func(id, name, description string) error {
		if id == "" {
			if spec.Ledgers.Create == nil {
				return errNameFormKeepOpen
			}
			return spec.Ledgers.Create(name, description)
		}
		if spec.Ledgers.Update == nil {
			return errNameFormKeepOpen
		}
		return spec.Ledgers.Update(id, name, description)
	}) {
		if created {
			m.toaster.Show("账本已创建", "", ui.ToastSuccess)
		} else {
			m.toaster.Show("账本已保存", "", ui.ToastSuccess)
		}
	}
}

// ledgerDeleteDialog confirms the cascade before deleting a ledger.
func (m *Model) ledgerDeleteDialog(c ui.C, spec Spec) {
	if !m.ledgerSection.remove.open {
		return
	}
	ui.Modal(c, &m.ledgerSection.remove.open, "删除账本「"+m.ledgerSection.remove.name+"」？", ui.ModalSpec{
		Width:       420,
		Description: "记录、分类标签、模板与图表会一起删除，无法恢复。",
	}, nil, func() {
		if ui.Button(c, "取消").Outline().Clicked() {
			m.ledgerSection.remove.open = false
		}
		if ui.Button(c, "删除").Destructive().Clicked() {
			id := m.ledgerSection.remove.id
			if spec.Ledgers.Delete == nil {
				return
			}
			if err := spec.Ledgers.Delete(id); err != nil {
				m.toaster.Show("删除账本失败："+err.Error(), "", ui.ToastError)
				return
			}
			m.ledgerSection.remove.open = false
			m.toaster.Show("账本已删除", "", ui.ToastSuccess)
		}
	})
}

// stockAccounts is 设置 · 股票账户: a workspace-level list, managed exactly like
// the ledger list. The stock toolbar's 账户 selector reads the same list.
func (m *Model) stockAccountRows(c ui.C, spec Spec) {
	theme := c.Theme()
	metrics := theme.Metrics
	if len(spec.Stock.Accounts) == 0 {
		controls.Row(c, "还没有股票账户", "打开股票页时会自动创建一个默认股票账户。", nil)
	} else {
		for index := range spec.Stock.Accounts {
			if index > 0 {
				ui.Divider(c)
			}
			one := spec.Stock.Accounts[index]
			c.Key("stock-account-" + one.ID)
			controls.Row(c, one.Name, describe(one.Description), func() {
				if spec.Stock.Active == one.ID {
					typography.Caption(c, "当前")
				} else if ui.Button(c, "设为当前").Link().
					Tooltip("把「" + one.Name + "」设为股票页当前账户").Clicked() {
					if spec.Stock.SetActive != nil {
						if err := spec.Stock.SetActive(one.ID); err != nil {
							m.toaster.Show(err.Error(), "", ui.ToastError)
						}
					}
				}
				if ui.Button(c, "编辑股票账户 "+one.Name).Ghost().Icon(icons.Pencil).
					IconOnly().Tooltip("编辑名称与描述").Clicked() {
					m.openStockAccountForm(spec, one.ID)
				}
				last := len(spec.Stock.Accounts) <= 1
				remove := ui.Button(c, "删除股票账户 "+one.Name).Ghost().Icon(icons.Trash2).
					IconOnly().Disabled(last)
				if last {
					remove = remove.Tooltip("至少保留一个股票账户")
				} else {
					remove = remove.Tooltip("删除股票账户")
				}
				if remove.Clicked() {
					m.stock.remove = deleteConfirm{open: true, id: one.ID, name: one.Name}
				}
			})
		}
		ui.Divider(c)
	}
	ui.Row(c).Height(metrics.ControlHeight + 2*metrics.GapItem).FillWidth().
		PadX(metrics.PadSurface).Items(ui.Center).Children(func() {
		if ui.Button(c, "新增股票账户").Ghost().Icon(icons.Plus).Clicked() {
			m.openStockAccountForm(spec, "")
		}
	})
}

func (m *Model) openStockAccountForm(spec Spec, id string) {
	name, description := "", ""
	for _, one := range spec.Stock.Accounts {
		if one.ID == id {
			name, description = one.Name, one.Description
		}
	}
	m.stock.form.openWith(id, name, description)
}

// stockAccountDialog is the same shared form, worded for a stock account.
func (m *Model) stockAccountDialog(c ui.C, spec Spec) {
	created := m.stock.form.id == ""
	if m.stock.form.dialog(c, stockNameForm, func(id, name, description string) error {
		if id == "" {
			if spec.Stock.Create == nil {
				return errNameFormKeepOpen
			}
			return spec.Stock.Create(name, description)
		}
		if spec.Stock.Update == nil {
			return errNameFormKeepOpen
		}
		return spec.Stock.Update(id, name, description)
	}) {
		if created {
			m.toaster.Show("股票账户已创建", "", ui.ToastSuccess)
		} else {
			m.toaster.Show("股票账户已保存", "", ui.ToastSuccess)
		}
	}
}

func (m *Model) stockAccountDeleteDialog(c ui.C, spec Spec) {
	if !m.stock.remove.open {
		return
	}
	ui.Modal(c, &m.stock.remove.open, "删除股票账户「"+m.stock.remove.name+"」？", ui.ModalSpec{
		Width:       420,
		Description: "账户里的本金、资金记录、持仓、成交、轮次、复盘、心得、观察与观察笔记以及设置会一起删除，无法恢复。",
	}, nil, func() {
		if ui.Button(c, "取消").Outline().Clicked() {
			m.stock.remove.open = false
		}
		if ui.Button(c, "删除").Destructive().Clicked() {
			id := m.stock.remove.id
			if spec.Stock.Delete == nil {
				return
			}
			if err := spec.Stock.Delete(id); err != nil {
				m.toaster.Show("删除股票账户失败："+err.Error(), "", ui.ToastError)
				return
			}
			m.stock.remove.open = false
			m.toaster.Show("股票账户已删除", "", ui.ToastSuccess)
		}
	})
}

func workspaceNote(workspace string) string {
	if workspace == "" {
		return "还没有选择工作空间"
	}
	return workspace
}

// notesSettings is 笔记设置: how wide the note's page is. The measure belongs to
// the 笔记 page; this section only chooses it, and the row says what the choice
// does rather than naming a number the reader cannot see.
func (m *Model) notesSettings(c ui.C, spec Spec) {
	controls.Page(c, &m.notesSection.scroll, "笔记设置",
		controls.GroupSpec{Title: "页面", Body: func() { m.notesPageRows(c, spec) }},
	)
}

// notesPageRows is 页面: the mode, and the width slider the scaled mode owns. A4
// has no width row — its width is the sheet's, not a number to choose.
func (m *Model) notesPageRows(c ui.C, spec Spec) {
	page := spec.Notes.Page
	controls.Row(c, "页面大小", "A4 是一张纸的宽度（约 56 字一行）；按比例让页面占编辑器的 50% 到 100%。", func() {
		value := page.Mode
		if ui.Choice(c, &value, notePageModes[:], notePageModeLabel).Changed() {
			next := page
			next.Mode = value
			m.report("保存笔记页面大小失败", func() error { return spec.Notes.SetPageSize(next) })
		}
	})
	if page.Mode != config.NotePageRatio {
		return
	}
	ui.Divider(c)
	controls.Row(c, "页面宽度", "页面居中，两边留出写作边距。", func() {
		ui.Row(c).Gap(layout.Gap).Items(ui.Center).Children(func() {
			if ui.Slider(c, &m.notesSection.scale).
				Range(config.NotesScaleMin, config.NotesScaleMax).Step(5).Width(160).
				Label("页面宽度").Changed() {
				m.notesSection.pending = true
			}
			typography.Caption(c, fmt.Sprintf("%d%%", int(m.notesSection.scale.Value))).
				Mono().Width(36).TextEnd()
		})
	})
	// The drag reports every frame it moves; the width is written once the
	// pointer lets go, so one drag is one write.
	if !m.notesSection.pending || m.notesSection.scale.Dragging() {
		return
	}
	m.notesSection.pending = false
	next := page
	next.Scale = int(m.notesSection.scale.Value)
	m.report("保存笔记页面宽度失败", func() error { return spec.Notes.SetPageSize(next) })
}

// diaryConfig is 日记配置: the batch import and the scoped export. Both ask the
// shell for a directory; the section only reports what came of it, so the same
// card explains a failed file as it explains a finished batch.
//
// Each command sits on the row that names it, the way 通用设置 puts 切换 beside
// 工作空间: the icon-free buttons are quiet, and a finished batch reports itself
// on the line under the card.
func (m *Model) diaryConfig(c ui.C, spec Spec) {
	controls.Page(c, &m.diarySection.scroll, "日记配置",
		controls.GroupSpec{Title: "日记本", Body: func() { m.diaryBooks(c, spec) }},
		controls.GroupSpec{Title: "导入导出", Body: func() { m.diaryTransfer(c, spec) }},
	)
}

// diaryBooks is 日记本: the workspace's notebooks, one row each with its name,
// its description and its commands, then 新建日记本. It follows 账本管理 exactly,
// including the last-book rule: the diary page always needs one to show.
func (m *Model) diaryBooks(c ui.C, spec Spec) {
	theme := c.Theme()
	metrics := theme.Metrics
	if len(spec.Diary.Books) == 0 {
		controls.Row(c, "还没有日记本", "打开工作空间后可以在这里新建、重命名或删除日记本。", nil)
		return
	}
	for index := range spec.Diary.Books {
		if index > 0 {
			ui.Divider(c)
		}
		one := spec.Diary.Books[index]
		controls.Row(c, one.Name, describe(one.Description), func() {
			if spec.Diary.Active == one.ID {
				typography.Caption(c, "当前")
			}
			if ui.Button(c, "编辑日记本 "+one.Name).Ghost().Icon(icons.Pencil).
				IconOnly().Tooltip("编辑名称与描述").Clicked() {
				m.openBookForm(spec, one.ID)
			}
			last := len(spec.Diary.Books) <= 1
			remove := ui.Button(c, "删除日记本 "+one.Name).Ghost().Icon(icons.Trash2).
				IconOnly().Disabled(last)
			if last {
				remove = remove.Tooltip("至少保留一本日记本")
			} else {
				remove = remove.Tooltip("删除日记本")
			}
			if remove.Clicked() {
				m.diarySection.remove = deleteConfirm{open: true, id: one.ID, name: one.Name}
			}
		})
	}
	ui.Divider(c)
	ui.Row(c).Height(metrics.ControlHeight + 2*metrics.GapItem).FillWidth().
		PadX(metrics.PadSurface).Items(ui.Center).Children(func() {
		if ui.Button(c, "新建日记本").Ghost().Icon(icons.Plus).Clicked() {
			m.openBookForm(spec, "")
		}
	})
}

// openBookForm raises the create dialog, or the edit dialog prefilled with the
// chosen book.
func (m *Model) openBookForm(spec Spec, id string) {
	name, description := "", ""
	for _, one := range spec.Diary.Books {
		if one.ID == id {
			name, description = one.Name, one.Description
		}
	}
	m.diarySection.form.openWith(id, name, description)
}

// bookDialog is the shared 名称 + 描述 form, worded for a diary book.
func (m *Model) bookDialog(c ui.C, spec Spec) {
	created := m.diarySection.form.id == ""
	if m.diarySection.form.dialog(c, bookNameForm, func(id, name, description string) error {
		if id == "" {
			if spec.Diary.Create == nil {
				return errNameFormKeepOpen
			}
			return spec.Diary.Create(name, description)
		}
		if spec.Diary.Update == nil {
			return errNameFormKeepOpen
		}
		return spec.Diary.Update(id, name, description)
	}) {
		if created {
			m.toaster.Show("日记本已创建", "", ui.ToastSuccess)
		} else {
			m.toaster.Show("日记本已保存", "", ui.ToastSuccess)
		}
	}
}

// bookDeleteDialog confirms removing a book and every entry in it.
func (m *Model) bookDeleteDialog(c ui.C, spec Spec) {
	if !m.diarySection.remove.open {
		return
	}
	ui.Modal(c, &m.diarySection.remove.open, "删除日记本「"+m.diarySection.remove.name+"」？", ui.ModalSpec{
		Width:       420,
		Description: "这本日记本里的所有日记会一起删除，无法恢复。",
	}, nil, func() {
		if ui.Button(c, "取消").Outline().Clicked() {
			m.diarySection.remove.open = false
		}
		if ui.Button(c, "删除").Destructive().Clicked() {
			id := m.diarySection.remove.id
			if spec.Diary.Delete == nil {
				return
			}
			if err := spec.Diary.Delete(id); err != nil {
				m.toaster.Show("删除日记本失败："+err.Error(), "", ui.ToastError)
				return
			}
			m.diarySection.remove.open = false
			m.toaster.Show("日记本已删除", "", ui.ToastSuccess)
		}
	})
}

// diaryTransfer is 导入导出: the batch import and the scoped export of the book
// the 日记 page is showing.
func (m *Model) diaryTransfer(c ui.C, spec Spec) {
	ready := spec.Diary.Import != nil && spec.Diary.Export != nil
	controls.Row(c, "导入日记", importNote(spec), func() {
		button := ui.Button(c, "批量导入").Secondary().Disabled(!ready)
		if button.Clicked() {
			c.After(func() { m.importDiary(spec) })
		}
	})
	ui.Divider(c)
	controls.Row(c, "导出日记", exportNote(spec), func() {
		button := ui.Button(c, "批量导出").Secondary().Disabled(!ready)
		if button.Clicked() {
			c.After(func() { m.exportDiary(spec) })
		}
	})
	ui.Divider(c)
	controls.Row(c, "导出范围", "", func() {
		if ui.Choice(c, &m.diary.scope, domain.DiaryExportScopeNames[:],
			domain.DiaryExportScope.Label).Changed() {
			m.diary.status, m.diary.failure = "", ""
			m.ensurePeriod()
		}
		if m.diary.scope == domain.DiaryScopeAll {
			return
		}
		grain := datepicker.ByYear
		if m.diary.scope == domain.DiaryScopeMonth {
			grain = datepicker.ByMonth
		}
		datepicker.Picker(c, &m.diary.pick, datepicker.Spec{
			Label: "导出期间", Start: m.diary.period, Grain: grain,
			CloseOnPick: true, Viewport: c.Bounds(),
			OnRange: func(start, _ string) {
				m.diary.period, m.diary.status, m.diary.failure = start, "", ""
			},
		})
	})
	if m.diary.status != "" || m.diary.failure != "" || !ready {
		ui.Divider(c)
		m.diaryResultRow(c, ready)
	}
}

// diaryResultRow is the group's last row: what the last command did, or why the
// two commands are unavailable. It belongs to the 导入导出 card rather than
// floating under it, so a result reads as part of the group that produced it.
func (m *Model) diaryResultRow(c ui.C, ready bool) {
	theme := c.Theme()
	metrics := theme.Metrics
	ui.Row(c).Shrink(0).PadX(metrics.PadSurface).PadY(metrics.GapItem * 2).
		Children(func() {
			ui.Column(c).Grow(1).Children(func() {
				switch {
				case !ready:
					typography.Caption(c, "打开工作空间后才能导入 / 导出日记。").
						Color(theme.MutedForeground)
				case m.diary.status != "":
					typography.Caption(c, m.diary.status).Color(theme.MutedForeground)
				}
				if m.diary.failure != "" {
					typography.CaptionParagraph(c, m.diary.failure, 4).Color(theme.Danger)
				}
			})
		})
}

// describe is the second line of a list row (a ledger, a diary book): its own
// description, or a placeholder when it has none. A row without that line reads
// as if the thing had no description to give, which is not the same as "not
// written yet".
func describe(text string) string {
	if strings.TrimSpace(text) == "" {
		return "还没有描述"
	}
	return text
}

// importNote names the book an import writes into.
func importNote(spec Spec) string {
	if name := activeBookName(spec); name != "" {
		return "导入到「" + name + "」，文件名需为 YYYY-MM-DD.txt。"
	}
	return "按目录批量导入，文件名需为 YYYY-MM-DD.txt。"
}

// exportNote names the book an export reads.
func exportNote(spec Spec) string {
	if name := activeBookName(spec); name != "" {
		return "把「" + name + "」存成 YYYY-MM-DD.txt，之后可以再导入。"
	}
	return "存成 YYYY-MM-DD.txt，之后可以再导入。"
}

// activeBookName is the name of the book the diary page shows, "" when none is
// open.
func activeBookName(spec Spec) string {
	for _, book := range spec.Diary.Books {
		if book.ID == spec.Diary.Active {
			return book.Name
		}
	}
	return ""
}

// ensurePeriod gives the export a period to start from, at the scope's grain:
// the current year or the current month.
func (m *Model) ensurePeriod() {
	if m.diary.period != "" {
		return
	}
	today, ok := domain.ParseDiaryDate(domain.Today())
	if !ok {
		return
	}
	m.diary.period = today.Format("2006-01-02")
}

// importDiary runs the shell's import and reports what it did.
func (m *Model) importDiary(spec Spec) {
	if spec.Diary.Import == nil {
		return
	}
	m.diary.status, m.diary.failure = "", ""
	result, err := spec.Diary.Import()
	if err != nil {
		m.diary.failure = err.Error()
		return
	}
	if result.Canceled {
		return
	}
	m.diary.status = fmt.Sprintf("导入 %d/%d 篇", result.Imported, result.Total)
	m.diary.failure = strings.Join(result.Failures, "\n")
}

// exportDiary runs the shell's export for the chosen scope and period.
func (m *Model) exportDiary(spec Spec) {
	if spec.Diary.Export == nil {
		return
	}
	m.diary.status, m.diary.failure = "", ""
	m.ensurePeriod()
	result, err := spec.Diary.Export(m.diary.scope, m.diary.period)
	if err != nil {
		m.diary.failure = err.Error()
		return
	}
	if result.Canceled {
		return
	}
	m.diary.status = fmt.Sprintf("导出 %d/%d 篇", result.Written, result.Total)
	m.diary.failure = strings.Join(result.Failures, "\n")
}

// report runs one of the shell's commands and shows its failure as a toast.
func (m *Model) report(prefix string, action func() error) {
	if action == nil {
		return
	}
	if err := action(); err != nil {
		m.toaster.Show(prefix+"："+err.Error(), "", ui.ToastError)
	}
}
