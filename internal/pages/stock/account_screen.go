package stock

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/layout"
	"transactions/internal/domain"
)

// accountView is the merged 账户 screen's two panes: the asset summary with the
// fund records, or the open positions.
type accountView uint8

const (
	accountAssets accountView = iota
	accountPositions
)

var (
	accountViewLabels = [...]string{"资产", "持仓"}
	accountViewValues = [...]accountView{accountAssets, accountPositions}
)

// accountScreen is the 账户 sub-function: one toolbar (the account picker, the
// 资产 / 持仓 switch and the chosen pane's action) over one of the two panes.
// Each pane keeps its own state, reads and dialogs; the screen only decides
// which one is on screen, so switching never throws either away.
type accountScreen struct {
	accounts  *accountStore
	overview  *accountPanel
	positions *positionsPanel
	view      accountView
	onChange  func()
}

func newAccountScreen(overview *accountPanel, positions *positionsPanel) *accountScreen {
	return &accountScreen{
		accounts:  overview.accounts,
		overview:  overview,
		positions: positions,
	}
}

// active is the account both panes read.
func (s *accountScreen) active() string {
	if s.accounts == nil {
		return ""
	}
	return s.accounts.activeID()
}

// View declares the merged screen: the toolbar, then the chosen pane and only
// that pane's dialogs.
func (s *accountScreen) View(c ui.C) {
	if s.active() == "" || (s.overview.repo == nil && s.positions.repo == nil) {
		emptyAccountPage(c)
		return
	}
	layout.Page(c, s.toolbar, func(c ui.C) {
		if s.view == accountPositions {
			s.positions.body(c)
			return
		}
		s.overview.body(c)
	})
	if s.view == accountPositions {
		s.positions.dialogs(c)
		return
	}
	s.overview.amountModal(c)
}

// toolbar is the shared band: the account stays at the leading edge, the
// 资产 / 持仓 switch follows it, and the trailing edge carries the action of
// the pane on screen. A long account name wraps the band instead of pushing the
// actions off it.
func (s *accountScreen) toolbar(c ui.C) {
	layout.FlowToolbar(c, func() {
		if s.accounts.picker(c) {
			s.CloseOverlays()
			if s.onChange != nil {
				s.onChange()
			} else {
				s.Reload()
			}
		}
		// The picker and the switch stay together: a wrapped toolbar must not
		// separate the account from the pane looking at it.
		ui.Divider(c).Height(24)
		if ui.Choice(c, &s.view, accountViewValues[:], func(value accountView) string {
			return accountViewLabels[value]
		}).Changed() {
			// A dialog opened on the pane being left must not survive the switch.
			s.CloseOverlays()
		}
		ui.Spacer(c)
		switch s.view {
		case accountPositions:
			if ui.Button(c, "建仓").Clicked() {
				s.positions.openTrade(domain.TradeOpen, nil)
			}
		default:
			if ui.Button(c, "支取").Outline().Clicked() {
				s.overview.openAmount(actionWithdraw)
			}
			if ui.Button(c, "利息归本").Outline().Clicked() {
				s.overview.openAmount(actionInterest)
			}
			if ui.Button(c, "追加本金").Clicked() {
				s.overview.openAmount(actionPrincipal)
			}
		}
	})
}

// Reload rereads both panes, so the one behind the switch is current when it
// is chosen.
func (s *accountScreen) Reload() {
	s.overview.Reload()
	s.positions.Reload()
}

// showPositions opens the 持仓 pane with one stock chosen: the jump a watched
// 持仓中 name makes.
func (s *accountScreen) showPositions(code string) {
	s.CloseOverlays()
	s.view = accountPositions
	s.positions.selectPosition(code)
}

// Key gives the pane on screen its scroller's PageUp and PageDown.
func (s *accountScreen) Key(event gfx.KeyEvent) gfx.EventResult {
	if s.view == accountPositions {
		return s.positions.Key(event)
	}
	return s.overview.Key(event)
}

// CloseOverlays closes every dialog and picker of both panes.
func (s *accountScreen) CloseOverlays() {
	s.overview.CloseOverlays()
	s.positions.CloseOverlays()
}
