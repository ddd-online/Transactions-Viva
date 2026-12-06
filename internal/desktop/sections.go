package desktop

import (
	"github.com/vivaui/viva/gfx"

	"transactions/internal/config"
	"transactions/internal/icons"
	"transactions/internal/pages/accounting"
	"transactions/internal/pages/notes"
	"transactions/internal/pages/page"
	"transactions/internal/pages/stock"

	storepkg "transactions/internal/store"
)

// sectionEntry is one section of the shell: what it is called, how the rail
// shows it, the page it is, the feature switch that hides it, and how it binds
// to a workspace. Navigation, the page map, workspace binding and leaving are
// derived from this table, so adding a section is one entry — and a section
// without a binding cannot be forgotten.
type sectionEntry struct {
	section Section
	label   string
	icon    gfx.Icon
	// bottom puts the entry against the rail's bottom edge (设置); it is not
	// part of the scrolling list and has no feature switch.
	bottom  bool
	feature config.FeatureKey
	build   func(*Model) page.Page
	// bind gives the section its workspace; a nil workspace clears it, the same
	// way the application does when a workspace closes.
	bind func(*Model, *storepkg.Workspace) error
}

// sectionEntries is the one registration table. Its order is the rail's order
// and the fallback order when a feature switch hides a section.
var sectionEntries = [...]sectionEntry{
	{
		section: SectionAccounting, label: "记账", icon: icons.Wallet,
		feature: config.FeatureAccounting,
		build:   func(m *Model) page.Page { return m.accounting },
		bind: func(m *Model, workspace *storepkg.Workspace) error {
			if workspace == nil {
				return m.accounting.SetRepository(accounting.Sources{})
			}
			return m.accounting.SetRepository(accountingSources(workspace))
		},
	},
	{
		section: SectionStock, label: "股票", icon: icons.ChartCandlestick,
		feature: config.FeatureStock,
		build:   func(m *Model) page.Page { return m.stock },
		bind: func(m *Model, workspace *storepkg.Workspace) error {
			if workspace == nil {
				m.stock.SetLimitService(nil)
				return m.stock.SetRepository(stock.Sources{})
			}
			// Stock accounts belong to the workspace too; the section keeps its
			// own account list and reads no ledger.
			if err := m.stock.SetRepository(stockSources(workspace)); err != nil {
				return err
			}
			m.stock.SetLimitService(m.stockLimitService(workspace))
			return nil
		},
	},
	{
		section: SectionTodo, label: "待办", icon: icons.Todo,
		feature: config.FeatureTodo,
		build:   func(m *Model) page.Page { return m.todo },
		bind:    func(m *Model, workspace *storepkg.Workspace) error { m.todo.SetRepository(workspace); return nil },
	},
	{
		section: SectionEvents, label: "事件", icon: icons.Events,
		feature: config.FeatureKeyEvent,
		build:   func(m *Model) page.Page { return m.events },
		bind: func(m *Model, workspace *storepkg.Workspace) error {
			// Events belong to the workspace itself, so the page reads it and
			// nothing about a ledger.
			m.events.SetDataSource(workspace)
			return nil
		},
	},
	{
		section: SectionDiary, label: "日记", icon: icons.Diary,
		feature: config.FeatureDiary,
		build:   func(m *Model) page.Page { return m.diary },
		bind:    func(m *Model, workspace *storepkg.Workspace) error { m.diary.SetDataSource(workspace); return nil },
	},
	{
		section: SectionNotes, label: "笔记", icon: icons.Notebook,
		feature: config.FeatureNotes,
		build:   func(m *Model) page.Page { return m.notes },
		bind: func(m *Model, workspace *storepkg.Workspace) error {
			if workspace == nil {
				m.notes.SetDataSource(notes.Sources{})
				return nil
			}
			m.notes.SetDataSource(notesSources(workspace))
			return nil
		},
	},
	{
		section: SectionSettings, label: "设置", icon: icons.Settings,
		bottom: true,
		build:  func(m *Model) page.Page { return m.settings },
		bind:   func(*Model, *storepkg.Workspace) error { return nil },
	},
}

// sectionEntryOf is the table entry for a section.
func sectionEntryOf(section Section) sectionEntry {
	for _, entry := range sectionEntries {
		if entry.section == section {
			return entry
		}
	}
	return sectionEntry{}
}

// railEntries are the sections in the scrolling list: everything but 设置, which
// sits against the bottom edge.
func railEntries() []sectionEntry {
	rail := make([]sectionEntry, 0, len(sectionEntries))
	for _, entry := range sectionEntries {
		if !entry.bottom {
			rail = append(rail, entry)
		}
	}
	return rail
}
