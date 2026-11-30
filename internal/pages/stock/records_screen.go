package stock

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/layout"
)

// recordsView is the merged 记录 screen's two panes: the closed stocks and their
// rounds, or the settlement statistics.
type recordsView uint8

const (
	recordsHistory recordsView = iota
	recordsStatistics
)

var (
	recordsViewLabels = [...]string{"记录", "统计"}
	recordsViewValues = [...]recordsView{recordsHistory, recordsStatistics}
)

// recordsScreen is the 记录 sub-function: one toolbar (the account picker, the
// 记录 / 统计 switch and the statistics pane's own switch and filters) over one
// of the two panes. Each pane keeps its state, reads and dialogs; the screen
// only decides which one is on screen.
type recordsScreen struct {
	accounts *accountStore
	history  *recordsPanel
	stats    *statisticsPanel
	view     recordsView
	onChange func()
}

func newRecordsScreen(history *recordsPanel, stats *statisticsPanel) *recordsScreen {
	return &recordsScreen{
		accounts: history.accounts,
		history:  history,
		stats:    stats,
	}
}

var _ panel = (*recordsScreen)(nil)

// active is the account both panes read.
func (s *recordsScreen) active() string {
	if s.accounts == nil {
		return ""
	}
	return s.accounts.activeID()
}

// View declares the merged screen: the toolbar, then the chosen pane and only
// that pane's dialogs.
func (s *recordsScreen) View(c ui.C) {
	if s.active() == "" || (s.history.repo == nil && s.stats.repo == nil) {
		emptyAccountPage(c)
		return
	}
	// The statistics pane's month picker floats over the page, so its viewport
	// is the page's own area, read from the declaration still in progress.
	s.stats.bounds = c.Bounds()
	layout.Page(c, s.toolbar, func(c ui.C) {
		if s.view == recordsStatistics {
			s.stats.body(c)
			return
		}
		s.history.body(c)
	})
	if s.view == recordsHistory {
		s.history.dialogs(c)
	}
}

// toolbar is the shared band: the account and the 记录 / 统计 switch stay at the
// leading edge, the statistics pane's 汇总 / 明细 switch follows them, and its
// filters sit at the trailing edge.
func (s *recordsScreen) toolbar(c ui.C) {
	contents := func() {
		// The account and the two switches stay together: a wrapped toolbar
		// must not separate the account from the pane looking at it.
		ui.Row(c).Gap(layout.Gap).Items(ui.Center).Children(func() {
			if s.accounts.picker(c) {
				s.CloseOverlays()
				s.history.resetForAccount()
				if s.onChange != nil {
					s.onChange()
				} else {
					s.Reload()
				}
			}
			ui.Divider(c).Height(24)
			if ui.Choice(c, &s.view, recordsViewValues[:], func(value recordsView) string {
				return recordsViewLabels[value]
			}).Changed() {
				// A dialog or picker opened on the pane being left must not
				// survive the switch.
				s.CloseOverlays()
			}
			if s.view == recordsStatistics {
				s.stats.viewChoice(c)
			}
		})
		if s.view == recordsHistory {
			return
		}
		s.stats.filters(c)
	}
	// Below this width the statistics pane's controls do not fit one line;
	// the flow keeps the same height and wraps them.
	if c.Bounds().Width >= 1100 {
		layout.Toolbar(c, contents)
		return
	}
	layout.FlowToolbar(c, contents)
}

// Reload rereads both panes, so the one behind the switch is current when it is
// chosen.
func (s *recordsScreen) Reload() {
	s.history.Reload()
	s.stats.Reload()
}

// Key gives the pane on screen its scroller's PageUp and PageDown.
func (s *recordsScreen) Key(event gfx.KeyEvent) gfx.EventResult {
	if s.view == recordsStatistics {
		return s.stats.Key(event)
	}
	// The 记录 pane's rail and round list own their wheel and rows; the page
	// has no scroller of its own.
	return gfx.EventResult{}
}

// CloseOverlays closes every dialog and picker of both panes.
func (s *recordsScreen) CloseOverlays() {
	s.history.CloseOverlays()
	s.stats.CloseOverlays()
}

// showHistory selects the 记录 pane: the 统计 jump to a round and the 心得 jump
// open the round there.
func (s *recordsScreen) showHistory() { s.view = recordsHistory }
