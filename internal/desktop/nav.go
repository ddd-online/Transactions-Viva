package desktop

import (
	"transactions/internal/pages/page"
)

// Section is one entry of the left navigation rail. The order here is also the
// order the rail shows, and the fallback order when a feature is switched off.
type Section uint8

const (
	SectionAccounting Section = iota
	SectionStock
	SectionTodo
	SectionEvents
	SectionDiary
	SectionNotes
	SectionSettings
)

// pageFor is the section's page contract, resolved once when the shell was
// built: View plus the optional capabilities the section declared.
func (m *Model) pageFor(section Section) page.Set { return m.pages[section] }

// openSection shows a section and, when it has sub-functions, expands its
// second-level entries and closes the list of the section that was open.
func (m *Model) openSection(section Section) {
	previous, tab := m.section, m.pageFor(m.section).Tab()
	if previous != section {
		if err := m.pageFor(previous).Leave(); err != nil {
			return
		}
	}
	m.section = section
	if len(m.pageFor(section).Tabs()) > 0 {
		// A section with sub-functions opens them and closes any other
		// section's list; its current sub-function stays selected.
		m.expanded, m.expandedOpen = section, true
	} else {
		m.expandedOpen = false
	}
	if previous != section {
		// Entering a section that rereads the workspace asks its page to do so;
		// a click on the section already open keeps the draft being edited.
		m.pageFor(section).ReloadOnEnter()
		if section == SectionSettings {
			m.settingsDirty = true
		}
	}
	m.closeLeft(previous, tab)
}

// openTab shows one of the expanded section's sub-functions.
func (m *Model) openTab(section Section, index int) {
	previous, tab := m.section, m.pageFor(m.section).Tab()
	if previous != section {
		if err := m.pageFor(previous).Leave(); err != nil {
			return
		}
	}
	m.section = section
	m.pageFor(section).SelectTab(index)
	m.closeLeft(previous, tab)
}

// closeLeft closes the floating panels of the screen the navigation leaves, so
// a picker or popup does not follow the user to another section or sub-function.
func (m *Model) closeLeft(previous Section, previousTab int) {
	if m.section != previous || m.pageFor(m.section).Tab() != previousTab {
		m.pageFor(previous).CloseOverlays()
	}
}

// Label is the section's name in the title bar and accessible labels.
func (s Section) Label() string { return sectionEntryOf(s).label }
