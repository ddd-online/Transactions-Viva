package desktop

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/state"
	"transactions/internal/components/typography"
	"transactions/internal/config"
)

// sidebarWidth is the navigation rail's expanded width, shared by every page.
const sidebarWidth = float32(204)

// The compact rail keeps the same 8px surface inset and 32px hit area as the
// expanded rail; removing the labels is what makes the column 48px. The
// second-level card adds its 1px border on each side, so its box is 50px.
const (
	sidebarCompactWidth   = float32(48)
	sidebarSecondaryWidth = float32(50)
)

// subItemIndent is how far a sub-function row is pushed in from its section
// row's leading edge. There is no matching inset on the trailing edge: both
// rows share the same right edge, so the indented list reads as one column with
// the section it belongs to.
const subItemIndent = float32(26)

// sidebar is the navigation column: one row per section, the expanded section's
// sub-functions under it, and the settings entry against the bottom edge. It is
// painted in the shell's tone, like the title bar above it: the chrome is one
// color and the workspace card is the only other surface, so the two never meet
// at a seam in the top-left corner.
func (m *Model) sidebar() {
	theme := ui.PageTheme()
	metrics := theme.Metrics
	gap := metrics.GapItem / 2
	compact := m.config.SidebarCollapsed
	width := sidebarWidth
	if compact {
		width = sidebarCompactWidth
	}
	ui.Key("sidebar-menu")
	sidebar := ui.Column().Width(width).MinWidth(width).Shrink(0).FillHeight().
		Background(theme.Muted).Pad(metrics.GapItem).Gap(gap).
		HitWith(ui.ID(), "侧栏", gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true}).
		Children(func() {
			// The sections scroll when the window is too short for them; the
			// settings entry stays against the bottom edge.
			ui.Scroll().Grow(1).Children(func() {
				ui.Column().FillWidth().Gap(gap).Children(func() {
					m.navList()
				})
			})
			current := m.section == SectionSettings
			settingsEntry := sectionEntryOf(SectionSettings)
			settings := m.navRow(len(railEntries()), settingsEntry.label,
				settingsEntry.icon, current, current, compact)
			if settings.Clicked() {
				m.openSection(SectionSettings)
			}
		})
	m.sidebarContextMenu(sidebar, compact)
}

// sidebarContextMenu puts the expand / collapse command on the rail's empty
// surface, not on a permanent control. The hit behind the rows is the menu
// target, so a secondary press on a row still belongs to that row. The same
// command is available on the secondary card while the rail is compact.
func (m *Model) sidebarContextMenu(target ui.Box, compact bool) {
	label := "收起侧栏"
	if compact {
		label = "展开侧栏"
	}
	ui.ContextMenu(target, func(items *ui.MenuItems) {
		if items.Item(label).Clicked() {
			_ = m.setSidebarCollapsed(!compact)
		}
	})
}

// secondaryRail is the compact rail's second-level card, on the trailing edge
// of the window: the open section's tabs as icon buttons. Sections without
// tabs do not paint an empty card, so the main card keeps the room instead. The
// card is a surface like the main card, separated from it by secondaryRailGap;
// its outer edge keeps the wider contentCardMargin from the window.
func (m *Model) secondaryRail() {
	if !m.hasSecondaryRail() {
		return
	}
	set := m.pageFor(m.section)
	labels := set.Tabs()
	glyphs := set.TabIcons()
	theme := ui.PageTheme()
	metrics := theme.Metrics
	gap := metrics.GapItem / 2
	selected := set.Tab()
	ui.Key("secondary-sidebar-menu")
	card := ui.Column().Width(sidebarSecondaryWidth).MinWidth(sidebarSecondaryWidth).Shrink(0).FillHeight().
		MarginSides(0, contentCardMargin, contentCardMargin, 0).
		// The 1px border takes the first pixel of the surface's inset; one
		// fewer pixel of top padding puts the first icon on the same line as
		// the primary rail's first icon.
		PadX(metrics.GapItem).PadY(metrics.GapItem-1).Gap(gap).
		Radius(metrics.RadiusSurface).Border(1, theme.Border).Background(theme.Background).
		HitWith(ui.ID(), "二级导航", gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true}).
		Children(func() {
			ui.Scroll().Grow(1).Children(func() {
				// The list is keyed apart from the primary rows, as its expanded
				// counterpart is, so the two columns never share control IDs.
				ui.KeyInt(len(railEntries())*2 + int(m.section))
				ui.Column().FillWidth().Gap(gap).Children(func() {
					for index, label := range labels {
						glyph := sectionEntryOf(m.section).icon
						if index < len(glyphs) {
							glyph = glyphs[index]
						}
						ui.KeyInt(index)
						row := m.compactNavButton(label, glyph, index == selected, index == selected, true)
						if row.Clicked() {
							m.openTab(m.section, index)
						}
					}
				})
			})
		})
	m.sidebarContextMenu(card, true)
}

// hasSecondaryRail reports whether the compact second-level card is present
// for the current section.
func (m *Model) hasSecondaryRail() bool {
	return m.config.SidebarCollapsed && len(m.pageFor(m.section).Tabs()) > 0
}

// navList declares the rail's sections and the sub-functions of the one that is
// expanded.
func (m *Model) navList() {
	metrics := ui.PageTheme().Metrics
	gap := metrics.GapItem / 2
	compact := m.config.SidebarCollapsed
	for _, entry := range railEntries() {
		if !m.sectionEnabled(entry.section) {
			continue
		}
		// A section that has sub-functions is a group heading while its children
		// are showing: the filled row is the selected child, so the heading keeps
		// no wash of its own. Only a section without children (事件 / 日记) is
		// filled as the page it opens.
		current := m.section == entry.section
		labels := m.pageFor(entry.section).Tabs()
		// In the compact rail the section icon stands alone, so it carries the
		// selected wash even when a second-level card shows the chosen tab.
		filled := current && (compact || len(labels) == 0)
		row := m.navRow(int(entry.section), entry.label, entry.icon, current, filled, compact)
		if row.Clicked() {
			m.openSection(entry.section)
		}

		// Only the expanded section declares a sub-menu: one row per
		// sub-function, directly under the section it belongs to.
		if compact || !m.expandedOpen || m.expanded != entry.section {
			continue
		}
		if len(labels) == 0 {
			continue
		}
		section, selected := entry.section, m.pageFor(entry.section).Tab()
		// The list is keyed apart from the rows and the settings entry, so
		// opening another section does not hand its state to this column.
		ui.KeyInt(len(railEntries())*2 + int(section))
		ui.Column().Gap(gap).PadY(metrics.GapItem / 4).
			MarginLeft(subItemIndent).Children(func() {
			for tabIndex, label := range labels {
				sub := m.navSubRow(tabIndex, label, tabIndex == selected)
				if sub.Clicked() {
					m.openTab(section, tabIndex)
				}
			}
		})
	}
}

// navRow is one section row: its icon and label, the highlighted background
// while it is the page the column shows (filled), and the hover, press and
// focus looks the rest of the application's rows use. active marks the row as
// the current section even when a selected child carries the fill, which is
// what a screen reader hears. The caller reads Clicked from the row it
// declared, so the paint itself changes no state.
func (m *Model) navRow(key int, label string, icon gfx.Icon, active, filled, compact bool) ui.Box {
	theme := ui.PageTheme()
	metrics := theme.Metrics
	ui.KeyInt(key)
	if compact {
		return m.compactNavButton(label, icon, active, filled, false)
	}
	row := ui.Row().Height(metrics.ControlHeight).FillWidth().
		PadX(metrics.GapItem).Gap(metrics.GapItem).Items(ui.Center).
		Radius(metrics.RadiusItem()).
		HitWith(ui.ID(), label, gfx.HitOptions{Role: gfx.RoleMenuItem, Selected: active}).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Pressed(ui.Look{}.Background(state.Pressed(*theme))).
		Focus(ui.Look{}.Ring(3, theme.Ring))
	if filled {
		row = row.Background(theme.Accent)
	}
	foreground := theme.Foreground
	if active {
		foreground = theme.AccentForeground
	}
	row.Children(func() {
		ui.Icon(icon).Color(foreground)
		// The fill and the ink carry the active state: a half weight would
		// read as no weight change at all on a Chinese face.
		typography.Body(label).Color(foreground)
	})
	return row
}

// compactNavButton is one icon-only entry of the compact rail. The same 32px
// hit area and state recipe as a full row keep the targets stable. The primary
// rail's tooltip opens to the right and the trailing card's opens to the left,
// always toward the room it has to show the full label.
func (m *Model) compactNavButton(label string, icon gfx.Icon, active, filled, tipsLeft bool) ui.Box {
	theme := ui.PageTheme()
	metrics := theme.Metrics
	row := ui.Row().Height(metrics.ControlHeight).Width(metrics.ControlHeight).
		Items(ui.Center).Justify(ui.Center).
		Radius(metrics.RadiusItem()).
		HitWith(ui.ID(), label, gfx.HitOptions{Role: gfx.RoleMenuItem, Selected: active}).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Pressed(ui.Look{}.Background(state.Pressed(*theme))).
		Focus(ui.Look{}.Ring(3, theme.Ring)).
		Tooltip(label)
	if tipsLeft {
		row = row.TooltipOn(ui.TooltipLeft)
	} else {
		row = row.TooltipOn(ui.TooltipRight)
	}
	if filled {
		row = row.Background(theme.Accent)
	}
	foreground := theme.Foreground
	if active {
		foreground = theme.AccentForeground
	}
	row.Children(func() {
		ui.Icon(icon).Color(foreground)
	})
	return row
}

// setSidebarCollapsed persists the user's rail preference. It changes only the
// shell's layout: pages, tabs, drafts and scroll state stay where they are.
func (m *Model) setSidebarCollapsed(collapsed bool) error {
	if m.config.SidebarCollapsed == collapsed {
		return nil
	}
	return m.updateConfig(func(c *config.AppConfig) error {
		c.SidebarCollapsed = collapsed
		return nil
	})
}

// navSubRow is one sub-function row: shorter than a section row and without an
// icon, but the same highlight and interaction.
func (m *Model) navSubRow(key int, label string, active bool) ui.Box {
	theme := ui.PageTheme()
	metrics := theme.Metrics
	ui.KeyInt(key)
	row := ui.Row().Height(metrics.ControlHeight-4).FillWidth().
		PadX(metrics.GapItem).Items(ui.Center).
		Radius(metrics.RadiusItem()).
		HitWith(ui.ID(), label, gfx.HitOptions{Role: gfx.RoleMenuItem, Selected: active}).
		Hover(ui.Look{}.Background(state.Hover(*theme))).
		Pressed(ui.Look{}.Background(state.Pressed(*theme))).
		Focus(ui.Look{}.Ring(3, theme.Ring))
	if active {
		row = row.Background(theme.Accent)
	}
	foreground := theme.Foreground
	if active {
		foreground = theme.AccentForeground
	}
	row.Children(func() {
		typography.Body(label).Color(foreground)
	})
	return row
}
