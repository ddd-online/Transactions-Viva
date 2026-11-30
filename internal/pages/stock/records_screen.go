package stock

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/layout"
)

// recordsView is the merged 记录 screen's three panes: the closed stocks and
// their rounds, the settlement summary, or the per-settlement detail table.
type recordsView uint8

const (
	recordsHistory recordsView = iota
	recordsStatistics
	recordsDetail
)

var (
	recordsViewLabels = [...]string{"记录", "统计", "明细"}
	recordsViewValues = [...]recordsView{recordsHistory, recordsStatistics, recordsDetail}
)

// recordsScreen is the 记录 sub-function: one toolbar (the account picker, the
// 记录 / 统计 / 明细 switch and the statistics filters) over one of the three
// panes. Each pane keeps its state, reads and dialogs; the screen only decides
// which one is on screen.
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

// statistics reports whether the statistics side is on screen: the 统计 and 明细
// panes both paint it, with one of its two views.
func (s *recordsScreen) statistics() bool { return s.view != recordsHistory }

// syncStats tells the statistics pane which of its two views the switch chose;
// its strategy select and the curve's hover read that field.
func (s *recordsScreen) syncStats() {
	s.stats.view = statisticsSummary
	if s.view == recordsDetail {
		s.stats.view = statisticsDetail
	}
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
	s.syncStats()
	layout.Page(c, s.toolbar, func(c ui.C) {
		if s.statistics() {
			s.stats.body(c)
			return
		}
		s.history.body(c)
	})
	if s.view == recordsHistory {
		s.history.dialogs(c)
	}
}

// toolbar is the shared band: the account and the 记录 / 统计 / 明细 switch stay
// at the leading edge, and the statistics filters sit at the trailing edge.
func (s *recordsScreen) toolbar(c ui.C) {
	contents := func() {
		// The account and the switch stay together: a wrapped toolbar must not
		// separate the account from the pane looking at it.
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
				// survive the switch, and the curve's hover belongs to 统计.
				s.CloseOverlays()
				s.stats.clearHover()
			}
		})
		if !s.statistics() {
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
	if s.statistics() {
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
