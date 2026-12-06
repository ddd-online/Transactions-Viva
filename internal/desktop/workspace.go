package desktop

import (
	"fmt"
	"strings"

	"github.com/vivaui/viva/ui"

	"transactions/internal/components/typography"
	"transactions/internal/config"
	"transactions/internal/pages/accounting"
	"transactions/internal/pages/notes"
	"transactions/internal/pages/stock"

	storepkg "transactions/internal/store"
)

// accountingSources is the 记账 section's seams over one workspace: the ledger
// commands the section uses itself and the four pages' own contracts.
func accountingSources(workspace *storepkg.Workspace) accounting.Sources {
	return accounting.Sources{
		Ledgers:   workspace,
		Records:   workspace,
		Tags:      workspace,
		Templates: workspace,
		Analysis:  workspace,
	}
}

// stockSources is the 股票 section's seams over one workspace: its own account
// and settings seam plus the six screens' contracts.
func stockSources(workspace *storepkg.Workspace) stock.Sources {
	return stock.Sources{
		Section:       workspace,
		AccountScreen: workspace,
		Positions:     workspace,
		Records:       workspace,
		Watch:         workspace,
		Lessons:       workspace,
		Statistics:    workspace,
	}
}

// notesSources is the 笔记 page's tree and window seams over one workspace.
func notesSources(workspace *storepkg.Workspace) notes.Sources {
	return notes.Sources{Tree: workspace, Window: workspace}
}

// openConfiguredWorkspace opens the workspace remembered in the configuration.
// A missing or unopenable workspace leaves the model without one and records
// why; the content area then shows the workspace gate.
func (m *Model) openConfiguredWorkspace() {
	directory := strings.TrimSpace(m.config.WorkspaceDir)
	if directory == "" {
		return
	}
	if err := m.openWorkspaceWith(directory, false, true); err != nil {
		m.workspaceErr = err.Error()
	}
}

// openWorkspace opens a user-chosen directory and remembers it.
func (m *Model) openWorkspace(directory string) error {
	return m.openWorkspaceWith(directory, true, true)
}

// workspaceChange is one replacement of the open workspace: the directory to
// open, whether to remember it, and whether the day's automatic backup runs
// once it succeeded.
type workspaceChange struct {
	directory string
	remember  bool
	backup    bool
	// replaceFiles runs after the pages left and the previous database closed,
	// while nothing is bound: a restore swaps the files there. The verb then
	// opens and binds whatever is on disk, even when the swap failed.
	replaceFiles func() error
}

// openWorkspaceWith opens a workspace and optionally remembers it and runs the
// day's automatic backup.
func (m *Model) openWorkspaceWith(directory string, remember, backup bool) error {
	return m.replaceWorkspace(workspaceChange{directory: directory, remember: remember, backup: backup})
}

// replaceWorkspace is the one way the open workspace changes: the pages leave
// the workspace that is still bound (so a draft is written there), then the
// candidate is opened — Open checks the schema and, for an existing database,
// runs quick_check — bound, and only after a successful bind made current,
// closing the previous database. A failed open or bind leaves the previous
// workspace bound.
func (m *Model) replaceWorkspace(change workspaceChange) error {
	directory := strings.TrimSpace(change.directory)
	m.leavePages()
	if change.replaceFiles != nil {
		return m.replaceOpenWorkspace(directory, change)
	}
	workspace, err := storepkg.Open(directory)
	if err != nil {
		return err
	}
	previous := m.workspace
	if err := m.bindWorkspace(workspace); err != nil {
		_ = workspace.Close()
		_ = m.bindWorkspace(previous)
		return err
	}
	if change.remember {
		if err := m.updateConfig(func(c *config.AppConfig) error {
			c.WorkspaceDir = directory
			c.RecentWorkspaces = prependWorkspace(directory, c.RecentWorkspaces)
			return nil
		}); err != nil {
			_ = m.bindWorkspace(previous)
			_ = workspace.Close()
			return err
		}
	}
	m.commitWorkspace(workspace)
	if change.backup {
		m.autoBackupIfNeeded()
	}
	return nil
}

// replaceOpenWorkspace is the replacement whose files change on disk: the pages
// left, the previous database closed, the caller's step swapped the files, and
// the workspace is opened and bound again. A failed swap still reopens what is
// on disk — the swap itself restored the pre-restore snapshot — and is reported
// after the window has a workspace again.
func (m *Model) replaceOpenWorkspace(directory string, change workspaceChange) error {
	previous := m.workspace
	m.workspace = nil
	if previous != nil {
		_ = previous.Close()
	}
	swapErr := change.replaceFiles()
	workspace, err := storepkg.Open(directory)
	if err != nil {
		m.workspaceErr = err.Error()
		if swapErr != nil {
			return fmt.Errorf("%w；重新打开工作空间失败：%v", swapErr, err)
		}
		return fmt.Errorf("重新打开工作空间失败：%w", err)
	}
	if err := m.bindWorkspace(workspace); err != nil {
		_ = workspace.Close()
		m.workspaceErr = err.Error()
		return err
	}
	m.commitWorkspace(workspace)
	if change.remember {
		if err := m.updateConfig(func(c *config.AppConfig) error {
			c.WorkspaceDir = directory
			c.RecentWorkspaces = prependWorkspace(directory, c.RecentWorkspaces)
			return nil
		}); err != nil {
			return err
		}
	}
	if change.backup {
		m.autoBackupIfNeeded()
	}
	return swapErr
}

// adoptWorkspace makes an already-open workspace current, without touching the
// configuration or the automatic backup. The desktop's own tests start over a
// fixture through it; the product always opens a workspace first.
func (m *Model) adoptWorkspace(workspace *storepkg.Workspace) error {
	if err := m.bindWorkspace(workspace); err != nil {
		return err
	}
	m.commitWorkspace(workspace)
	return nil
}

// commitWorkspace makes workspace current and closes the previous database.
func (m *Model) commitWorkspace(workspace *storepkg.Workspace) {
	previous := m.workspace
	m.workspace = workspace
	m.workspaceErr = ""
	if previous != nil && previous != workspace {
		_ = previous.Close()
	}
}

// bindWorkspace assembles every page over ws. A nil workspace clears the
// bindings; nothing is closed here, so a caller can restore the old bindings.
func (m *Model) bindWorkspace(workspace *storepkg.Workspace) error {
	if workspace == nil {
		m.accounting.SetRepository(accounting.Sources{})
		m.todo.SetRepository(nil)
		m.diary.SetDataSource(nil)
		m.events.SetDataSource(nil)
		m.notes.SetDataSource(notes.Sources{})
		_ = m.stock.SetRepository(stock.Sources{})
		m.stock.SetLimitService(nil)
		return nil
	}
	if err := m.accounting.SetRepository(accountingSources(workspace)); err != nil {
		return err
	}
	// The 日记 page reads the same workspace and the same ledger list.
	m.todo.SetRepository(workspace)
	m.diary.SetDataSource(workspace)
	m.notes.SetDataSource(notesSources(workspace))
	// Events belong to the workspace itself, so the page reads it and nothing
	// about a ledger.
	m.events.SetDataSource(workspace)
	// Stock accounts belong to the workspace too; the section keeps its own
	// account list and reads no ledger.
	if err := m.stock.SetRepository(stockSources(workspace)); err != nil {
		return err
	}
	m.stock.SetLimitService(m.stockLimitService(workspace))
	return nil
}

// closeWorkspace releases the SQLite connection when the application exits.
func (m *Model) closeWorkspace() {
	m.leavePages()
	if m.workspace == nil {
		return
	}
	_ = m.workspace.Close()
	m.workspace = nil
}

// leavePages commits every page's draft before a workspace is replaced or the
// app exits. A page without unsaved work does nothing.
func (m *Model) leavePages() {
	for _, section := range []Section{
		SectionAccounting, SectionStock, SectionTodo, SectionEvents,
		SectionDiary, SectionNotes, SectionSettings,
	} {
		m.pageFor(section).Leave()
	}
}

// workspaceGate is the content shown while no workspace is open: the app cannot
// read or write accounting data until the user chooses a directory. Settings
// stays reachable from the navigation rail.
func (m *Model) workspaceGate(c ui.C) {
	theme := c.Theme()
	ui.Column(c).Fill().Center().Pad(32).Children(func() {
		ui.Column(c).Width(470).Gap(14).Pad(28).
			Radius(theme.Metrics.RadiusSurface).
			Border(1, theme.Border).
			Background(theme.Card).Children(func() {
			typography.Title(c, "打开工作空间")
			typography.BodyParagraph(c, "账本、记录、分类标签与模板都保存在你选择的本地目录里。选择一个目录开始使用。", 3).Muted()
			if m.workspaceErr != "" {
				// A backend message can be a sentence or three; let it wrap
				// instead of running off the card.
				typography.CaptionParagraph(c, "打开失败："+m.workspaceErr, 4).Color(theme.Danger)
			}
			if ui.Button(c, "选择工作空间").Clicked() {
				c.After(func() {
					if err := m.pickWorkspaceDir(); err != nil {
						m.workspaceErr = err.Error()
					}
				})
			}
			typography.CaptionParagraph(c, "也可以从左侧进入「设置 → 通用设置 → 工作空间」选择目录。", 2)
		})
	})
}
