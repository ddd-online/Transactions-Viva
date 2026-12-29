// Package desktop is the application shell: the window, the custom title bar,
// the left navigation rail and the section content. Feature pages live in
// internal/pages and know nothing about the shell.
package desktop

import (
	"context"
	"os"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/appicon"
	"transactions/internal/backup"
	"transactions/internal/components/state"
	"transactions/internal/components/typography"
	"transactions/internal/config"
	"transactions/internal/icons"
	"transactions/internal/pages/accounting"
	"transactions/internal/pages/accounting/ledger"
	"transactions/internal/pages/diary"
	"transactions/internal/pages/events"
	"transactions/internal/pages/notes"
	"transactions/internal/pages/page"
	"transactions/internal/pages/settings"
	"transactions/internal/pages/stock"
	"transactions/internal/pages/todo"
	"transactions/internal/stockquote"
	storepkg "transactions/internal/store"
)

// Model is the shell's state and the owners of every page's state. A page
// model is created once and kept, so switching sections preserves its tab,
// filters and scroll position.
type Model struct {
	section Section
	dark    bool
	theme   gfx.Theme

	// config is the loaded user configuration; configStore writes it back when
	// a setting changes. A model built by New has no store and keeps its
	// configuration in memory.
	config      config.AppConfig
	configStore configSaver

	// invalidator asks the window for a frame when something outside a click
	// changes what is painted (a system appearance change, a close prompt).
	invalidator *app.Invalidator
	// quit ends the application after an update's installer has started.
	quit func()
	// launchUpdate starts the downloaded installer; tests replace it.
	launchUpdate func(string) error
	// checkUpdateFn and downloadUpdateFn stand in for the GitHub client;
	// a run leaves them nil and they reach the real one.
	checkUpdateFn    func(context.Context) (settings.UpdateRelease, error)
	downloadUpdateFn func(context.Context, string, string, func(settings.UpdateProgress)) (string, error)

	// window and tray are the native handles Run opens; close.go and tray.go
	// use them. trayOK says the status area accepted the icon.
	window *app.Window
	tray   *app.StatusItem
	trayOK bool

	// development is true under `viva dev`'s reload host, which paints only on
	// its own requests; see requestClose.
	development bool

	// pickWorkspace chooses the workspace directory; tests replace it.
	pickWorkspace func() (string, error)

	// closeAsk is the 关闭窗口 dialog, raised by the close button when the
	// configuration asks every time. closeAllow is the pending close.
	closeAsk   bool
	closeAllow func()
	// exit is the one phase every real exit goes through; exitFocus is the
	// FocusBind value of its current action, and exitMinVisible lets tests
	// keep the finish step deterministic instead of racing a wall clock.
	exit           exitFlow
	after          exitScheduler
	exitFocus      string
	exitMinVisible time.Duration

	// tree is the page's identity tree. New names the page's feature in it so
	// this page's identities stay out of the development reload host's scope,
	// where its window buttons live.
	tree gfx.Tree

	// expanded is the section whose second-level entries are showing; only one
	// section is expanded at a time. A section without sub-functions closes the
	// open one.
	expanded     Section
	expandedOpen bool

	accounting *accounting.Model
	// ledgers is the list every ledger-aware page reads: 记账 and 日记.
	ledgers  *ledger.Store
	stock    *stock.Model
	todo     *todo.Model
	events   *events.Model
	diary    *diary.Model
	notes    *notes.Model
	settings *settings.Model
	backups  *backup.Service

	// settings snapshots are pushed, not pulled: the shell rebuilds the chosen
	// section's read snapshot when it is entered or written, never on a paint
	// that changed nothing.
	settingsSection         string
	settingsDirty           bool
	settingsSnapshotBuilder func(string) settings.Spec
	// pages is each section's page contract, resolved once when the shell was
	// built: View plus the optional capabilities the section declares.
	pages map[Section]page.Set

	// workspace is the open SQLite workspace; nil means the user still has to
	// choose one. workspaceErr is the last open failure, shown by the gate.
	workspace    *storepkg.Workspace
	workspaceErr string

	// pickDirectory is the platform's directory chooser, for the workspace and
	// the diary import / export; tests replace it.
	pickDirectory func(title string) (string, error)

	// pickImages and pickSaveFile are the platform's image dialogs for the 事件
	// page. Tests queue answers through the driver; a run opens the real
	// pickers.
	pickImages   func() ([]string, error)
	pickNoteFile func() (string, error)
	pickSaveFile func(options app.SaveFileOptions) (string, error)
	pickBackup   func() (string, error)
}

// New returns the shell with the default configuration, pinned to the light
// appearance. It owns no configuration file, which keeps tests independent of
// the machine and its user settings; Run loads the file and calls
// NewWithConfig.
func New() *Model {
	cfg := config.Default()
	cfg.Appearance = config.AppearanceLight
	return NewWithConfig(cfg, nil)
}

// NewWithConfig returns the shell over cfg and, when store is not nil, saves
// every later change through it. The shell opens on the first enabled feature.
func NewWithConfig(cfg config.AppConfig, store *config.Store) *Model {
	// The 记账 pages and the 日记 page read one ledger list, so switching 账本 on
	// either one is the same choice.
	ledgers := ledger.NewStore()
	quotes := &stockquote.TencentFetcher{Client: stockHTTPClient()}
	m := &Model{
		config:     cfg,
		accounting: accounting.NewWithLedgers(ledgers),
		ledgers:    ledgers,
		stock:      stock.New(quotes),
		todo:       todo.New(),
		events:     events.New(),
		diary:      diary.New(),
		notes:      notes.New(),
		settings:   settings.New(),
		backups:    backup.New(),
	}
	if store != nil {
		m.configStore = store
	}
	// The note page's width is a configuration value, so the page starts with it
	// rather than waiting for the first visit to 笔记设置.
	m.notes.SetPageSize(notesPageSize(cfg.NotesPage))
	m.stock.SetLadderExporter(openLadderDocument)
	// pickDirectory is the platform's directory chooser. Tests replace it, so a
	// run never opens a real dialog; the diary import and export use it too.
	m.pickDirectory = func(title string) (string, error) {
		return app.OpenDirectory(app.OpenDirectoryOptions{Title: title})
	}
	m.pickWorkspace = func() (string, error) { return m.pickDirectory("选择工作空间") }
	m.pickImages = func() ([]string, error) {
		return app.OpenFiles(app.OpenFileOptions{
			Title:         "添加事件图片",
			AllowMultiple: true,
			Filters: []app.FileFilter{{
				Name:    "图片与实况视频",
				Pattern: "*.png;*.jpg;*.jpeg;*.gif;*.webp;*.heic;*.heif;*.mov;*.mp4;*.m4v;*.webm",
			}},
		})
	}
	m.pickNoteFile = func() (string, error) {
		files, err := app.OpenFiles(app.OpenFileOptions{
			Title: "插入图片",
			Filters: []app.FileFilter{{
				Name:    "图片",
				Pattern: "*.png;*.jpg;*.jpeg;*.gif;*.webp;*.heic;*.heif",
			}},
		})
		if err != nil || len(files) == 0 {
			return "", err
		}
		return files[0], nil
	}
	m.pickSaveFile = func(options app.SaveFileOptions) (string, error) {
		return app.SaveFile(options)
	}
	m.pickBackup = func() (string, error) {
		files, err := app.OpenFiles(app.OpenFileOptions{
			Title: "选择备份文件",
			Filters: []app.FileFilter{{
				Name:    "SQLite 数据库",
				Pattern: "*.db",
			}},
		})
		if err != nil || len(files) == 0 {
			return "", err
		}
		return files[0], nil
	}
	m.events.SetLinksOpen(cfg.KeyEventLinkedOpen)
	m.events.SetCommands(m.eventCommands())
	m.notes.SetCommands(m.notesCommands())
	m.settingsDirty = true
	m.pages = make(map[Section]page.Set, len(sectionEntries))
	for _, entry := range sectionEntries {
		m.pages[entry.section] = page.New(entry.build(m))
	}
	m.refreshTheme()
	m.section = m.firstEnabledSection()
	if m.section != SectionSettings {
		m.expanded = m.section
		m.expandedOpen = len(m.pageFor(m.section).Tabs()) > 0
	}
	// The development reload host names its window buttons in a tree of its
	// own; its first feature is the buttons, at scope 2. Keep this page's
	// identities out of that scope so a host button cannot share an identity
	// with a sidebar control. A name-only feature shifts the page's tree by one.
	m.tree.Feature("transactions")
	return m
}

// Run opens the application window and blocks until it closes. It loads the
// configuration, follows the system appearance while the configuration asks
// for it, and keeps one status-area icon so closing to the tray has a way back.
// dev selects the development config for a native window, as `go run . -dev`
// does; the reload host (`viva dev`) always counts as development, and so does a
// headless test build, which additionally refuses the production workspace.
func Run(dev bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	reloadHost := devMode()
	development := usesDevelopmentConfig(dev, reloadHost)
	// A second launch must not open a second window onto the same workspace:
	// it asks the running instance to come forward and leaves without touching
	// the database. The reload host draws its own window and restarts this
	// process on every change, and a headless build is a test instrument, so
	// neither takes part.
	if !reloadHost && !headlessConfig {
		if !claimInstance(instanceName(development)) {
			return nil
		}
		defer releaseInstance()
	}
	store := config.Load(config.Path(home, development))
	cfg := store.Config()
	if headlessConfig {
		// A test build never opens the workspace the production config names,
		// even when the development config was pointed at it.
		cfg = guardWorkspace(cfg, home)
	}
	model := NewWithConfig(cfg, store)
	// Only the reload host needs its own close behavior: it paints on the
	// host's schedule, so a native prompt could wait for an unrelated frame.
	model.development = reloadHost
	model.openConfiguredWorkspace()
	defer func() {
		model.settings.CancelUpdate()
		_ = model.closeWorkspace()
	}()
	page := ui.NewPage(ui.PageConfig{Tree: &model.tree, View: model.page, Theme: &model.theme})
	if reloadHost {
		// `viva dev` drives the page through the reload worker inside
		// RunCanvas. RunApplication has no such worker: it would open a native
		// window and the reload host would time out waiting for the connection.
		// The development host draws its own window, so the tray and the native
		// close prompt stay a release-build feature; closing in dev uses the
		// same configured behavior, with "tray" falling back to quit.
		return app.RunCanvas(model.pageConfig(page, newConfig(model)), new(gfx.Canvas))
	}
	invalidator := &app.Invalidator{}
	model.invalidator = invalidator
	return app.RunApplication(func(application *app.Application) error {
		windowConfig := newConfig(model)
		windowConfig.Invalidator = invalidator
		windowConfig.OnClosed = application.Quit
		window, err := application.OpenWindow(model.pageConfig(page, windowConfig), new(gfx.Canvas))
		if err != nil {
			return err
		}
		// All deferred exit work runs on the window thread.
		model.after = func(delay time.Duration, fn func()) {
			application.PostAfter(delay, fn)
		}
		model.window = window
		model.quit = application.Quit
		// A later launch of the same configuration brings this window forward.
		listenForLaunch(func() { window.Show() })
		model.trayOK = model.addTray(application)
		app.WatchSystemAppearance(func() {
			model.refreshTheme()
			invalidator.Invalidate()
		})
		return nil
	})
}

// devMode reports whether the development reload host is running this build:
// it sets VIVA_RELOAD_ADDRESS for the worker it launches.
func devMode() bool { return os.Getenv("VIVA_RELOAD_ADDRESS") != "" }

// newConfig is the one place the native window is described. Tests build the
// same window without opening one.
func newConfig(m *Model) app.Config {
	// The window's edge is the shell around the workspace card: the title bar
	// and the navigation rail. Windows 11 composites its border around a
	// custom-titlebar window against the desktop, so the border has to name the
	// surface it meets or the desktop shows through as a white seam.
	edge := m.theme.Muted
	width, height := m.config.Width, m.config.Height
	if width <= 0 {
		width = 1500
	}
	if height <= 0 {
		height = 1000
	}
	width = max(width, MinimumWindowWidth)
	height = max(height, MinimumWindowHeight)
	icon, _ := appicon.Load()
	config := app.Config{
		Title:     "Transactions",
		Icon:      icon,
		Width:     width,
		Height:    height,
		MinWidth:  MinimumWindowWidth,
		MinHeight: MinimumWindowHeight,
		// The application draws its own 36px title bar; Viva draws the
		// window buttons on Windows and Linux, and keeps the macOS traffic lights.
		WindowMode:     app.WindowCustomTitlebar,
		TitlebarHeight: 36,
		// The buttons Viva draws follow the theme, and are named in Chinese for
		// assistive technology. A development reload host does not receive this
		// callback, so it falls back to ClearColor to pick the button ink; a
		// clear color from the light theme keeps those buttons visible there.
		WindowControls: m.windowControls,
		ClearColor:     windowColor(edge),
		// A release window reads this on every paint, so the border follows the
		// appearance toggle; a development reload host uses ClearColor here.
		WindowBorderColor: m.windowBorderColor,
		OnKey:             m.key,
		OnPointer:         m.pointer,
		OnScroll:          m.scroll,
		TextInput:         m.textInput,
		// The close button saves the frame and applies the configured behavior.
		// Tests call this callback directly to exercise the prompt.
		OnCloseRequest: func(allow func()) { m.requestClose(allow) },
	}
	if m.config.X != nil && m.config.Y != nil {
		config.Origin = &gfx.Point{X: float32(*m.config.X), Y: float32(*m.config.Y)}
	}
	return config
}

// pageConfig wires page into the window. It goes through Viva's desktop.Configure for
// everything, then puts the section's own wheel routing in front of the
// framework's: an open dialog is a wheel panel, and the page stops a wheel over
// it before its OnScroll fallback, so a popup inside a dialog — the record
// form's 标签 list — would never scroll. A dialog is modal, so with one open
// the wheel can only be for that dialog.
func (m *Model) pageConfig(page *ui.Page, config app.Config) app.Config {
	configured := desktop.Configure(page, config)
	pageWheel := configured.OnScroll
	configured.OnScroll = func(event gfx.ScrollEvent) gfx.EventResult {
		if m.exiting() {
			return gfx.EventResult{Handled: true}
		}
		if !page.Overlay() {
			return pageWheel(event)
		}
		if result := m.scroll(event); result.Handled || result.Repaint {
			return result
		}
		// RouteWheel, not pageWheel: the page has now had the wheel and must
		// not hand the same event back to the shell's handler.
		return page.RouteWheel(event)
	}
	pageKey := configured.OnKey
	configured.OnKey = func(event gfx.KeyEvent) gfx.EventResult {
		if m.exiting() {
			return m.guardExitKey(event)
		}
		return pageKey(event)
	}
	pageShortcut := configured.OnShortcut
	configured.OnShortcut = func(event gfx.KeyEvent) gfx.EventResult {
		if m.exiting() {
			return gfx.EventResult{Handled: true}
		}
		if pageShortcut == nil {
			return gfx.EventResult{}
		}
		return pageShortcut(event)
	}
	pageText := configured.TextInput
	configured.TextInput = func(ctx app.TextInputContext) *app.TextInput {
		if m.exiting() {
			return nil
		}
		return pageText(ctx)
	}
	pageDrop := configured.OnFileDrop
	configured.OnFileDrop = func(event gfx.FileDropEvent) gfx.EventResult {
		if m.exiting() {
			return gfx.EventResult{Handled: true}
		}
		if pageDrop == nil {
			return gfx.EventResult{}
		}
		return pageDrop(event)
	}
	return configured
}

// key gives the visible section the keys the page itself did not take.
func (m *Model) key(event gfx.KeyEvent) gfx.EventResult {
	if m.exiting() {
		return m.guardExitKey(event)
	}
	return m.pageFor(m.section).Key(event)
}

// pointer gives the visible section the pointer over its own hit regions.
func (m *Model) pointer(event gfx.PointerEvent) gfx.EventResult {
	if m.exiting() {
		return gfx.EventResult{}
	}
	return m.pageFor(m.section).Pointer(event)
}

// scroll gives the visible section the wheel over its own scroll areas.
func (m *Model) scroll(event gfx.ScrollEvent) gfx.EventResult {
	if m.exiting() {
		return gfx.EventResult{Handled: true}
	}
	return m.pageFor(m.section).Scroll(event)
}

// textInput supplies the native editor of the tags multi-select; the page
// answers for its ordinary TextFields before asking this provider.
func (m *Model) textInput(ctx app.TextInputContext) *app.TextInput {
	if m.exiting() || m.section != SectionAccounting {
		return nil
	}
	editor := m.accounting.TagsEditor(ctx.ID)
	if editor == nil {
		return nil
	}
	return &app.TextInput{Editor: editor}
}

// windowBorderColor is the color of the system-drawn border around the window:
// the shell surface the window's own edge is painted with, so the border does
// not read as a white ring (ClearColor's default) in either appearance.
func (m *Model) windowBorderColor() app.Color {
	return windowColor(m.theme.Muted)
}

// windowColor converts a theme color to the window config's color type.
func windowColor(color gfx.Color) app.Color {
	return app.Color{
		Red: float64(color.Red), Green: float64(color.Green),
		Blue: float64(color.Blue), Alpha: float64(color.Alpha),
	}
}

// windowControls is read on every paint, so the window buttons follow the
// appearance toggle as the rest of the window does.
func (m *Model) windowControls() app.WindowControlsStyle {
	theme := m.theme
	// The buttons sit on the title bar, so their feedback has to read on the
	// chrome's tone: the same ink washes the page rows use, one step stronger
	// than a row's hover because these targets are small.
	return app.WindowControlsStyle{
		Foreground:      theme.Foreground,
		Hover:           state.Selected(theme),
		Pressed:         state.Pressed(theme),
		Close:           theme.Danger,
		CloseForeground: theme.DangerForeground,
		Minimize:        "最小化",
		Maximize:        "最大化",
		Restore:         "还原",
		CloseName:       "关闭",
	}
}

// contentCardMargin is the outer room a card keeps from the window's right and
// bottom edges. The workspace card's right margin becomes secondaryRailGap
// while the compact second-level card is beside it.
const contentCardMargin = float32(7)

// secondaryRailGap is the tighter space between the workspace card and the
// compact second-level navigation card. It uses the spacing scale's 4px step;
// the 7px card margin is for the window edge, not between two parallel cards.
const secondaryRailGap = float32(4)

// MinimumWindowWidth and MinimumWindowHeight keep the navigation, titlebar
// controls and accounting content usable at this size. Viva reduces a minimum
// only when the display's work area is smaller.
const (
	MinimumWindowWidth  = 960
	MinimumWindowHeight = 620
)

// page declares the whole window: title bar, navigation and content. The
// window's own surface is the shell the card floats on.
func (m *Model) page() {
	leading, trailing := m.titlebarInsets()
	theme := ui.PageTheme()
	ui.Column().Fill().Background(theme.Muted).Children(func() {
		m.titlebar(leading, trailing)
		ui.Row().Grow(1).FillWidth().Children(func() {
			m.sidebar()
			m.content()
			m.secondaryRail()
		})
	})
	m.exitOverlay()
}

// titlebarInsets is the room the window buttons take at the ends of the titlebar
// strip, as this page has to keep its own content clear of them.
func (m *Model) titlebarInsets() (leading, trailing float32) {
	leading, trailing = ui.TitlebarInsets()
	return windowInsets(leading, trailing, m.development)
}

// windowInsets fills in the window buttons for a page the development reload
// host drives: that host owns the window and paints the buttons for it, but the
// page it renders sees a canvas without insets, so without the strip they take
// the appearance toggle would sit under the close button. A window of this
// process reports its own insets, which are used as they are.
func windowInsets(leading, trailing float32, development bool) (float32, float32) {
	if leading == 0 && trailing == 0 && development {
		return windowButtonStrip()
	}
	return leading, trailing
}

// titlebar is the 36px application band: the product name at the left and the
// appearance toggle at the right, clear of the window buttons.
func (m *Model) titlebar(leading, trailing float32) {
	theme := ui.PageTheme()
	ui.Row().Height(36).FillWidth().Background(theme.Muted).
		PadLeft(leading + 12).PadRight(trailing + 8).Gap(8).Items(ui.Center).
		MovesWindow().Children(func() {
		typography.Caption("Transactions").Bold()
		ui.Spacer()
		icon, tip := icons.Moon, "切换到深色模式"
		if m.dark {
			icon, tip = icons.Sun, "切换到浅色模式"
		}
		button := ui.ButtonBase(tip).Size(32, 32).
			Radius(theme.Metrics.RadiusControl).
			Hover(ui.Look{}.Background(state.Hover(*theme))).
			Pressed(ui.Look{}.Background(state.Pressed(*theme))).
			Focus(ui.Look{}.Ring(2, theme.Ring)).
			Tooltip(tip)
		button.Children(func() {
			ui.Icon(icon).Size(16, 16)
		})
		if button.Clicked() {
			m.toggleTheme()
		}
	})
}

// content is the active section, in the rounded workspace card the reference
// application floats on its shell: flush under the title bar and against the
// navigation rail, with room on the right and at the bottom.
func (m *Model) content() {
	theme := ui.PageTheme()
	ui.Column().Grow(1).
		MarginSides(0, m.contentTrailingMargin(), contentCardMargin, 0).
		Radius(theme.Metrics.RadiusSurface).
		Border(1, theme.Border).
		Background(theme.Background).
		Clip().
		Children(func() {
			if m.workspace == nil && m.section != SectionSettings {
				m.workspaceGate()
				return
			}
			if m.section == SectionSettings {
				m.ensureSettingsSnapshot(m.settings.Section())
			}
			m.pageFor(m.section).View()
		})
	m.closeModal()
}

// contentTrailingMargin keeps the outer card margin, unless the compact
// second-level card is beside the workspace card; then the right margin becomes
// the tighter inter-card gap.
func (m *Model) contentTrailingMargin() float32 {
	if m.hasSecondaryRail() {
		return secondaryRailGap
	}
	return contentCardMargin
}

// toggleTheme switches between the light and dark palettes, as an explicit
// appearance choice; from 跟随系统 the first click pins the opposite of what is
// on screen, as the titlebar toggle did.
func (m *Model) toggleTheme() {
	next := config.AppearanceDark
	if m.dark {
		next = config.AppearanceLight
	}
	_ = m.setAppearance(next)
}

// effectiveDark resolves the configured appearance against the system.
func (m *Model) effectiveDark() bool {
	switch m.config.Appearance {
	case config.AppearanceDark:
		return true
	case config.AppearanceLight:
		return false
	}
	return app.SystemAppearance() == app.AppearanceDark
}

// refreshTheme recomputes the palette. The page holds &m.theme, so the next
// paint uses the new one.
func (m *Model) refreshTheme() {
	m.dark = m.effectiveDark()
	m.theme = newTheme(m.dark)
	if app.HighContrast() {
		m.theme = highContrastTheme(m.theme)
	}
}
