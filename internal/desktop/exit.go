package desktop

import (
	"errors"
	"strings"
	"time"

	vivacomponents "github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/typography"
)

// exitMinimumVisible keeps the exit layer from flashing for one frame on a
// fast close. The work runs first; the remaining stay is measured from the
// request, so a slow workspace keeps the layer up for as long as it takes.
const exitMinimumVisible = 350 * time.Millisecond

// exitPaintDelay lets the frame carrying the exit layer be painted before the
// work runs on the window thread. Without it a fast local flush would close
// the window before the layer ever reached the screen.
const exitPaintDelay = 16 * time.Millisecond

// exitProgressHeight is the thickness of the exit layer's progress bar.
const exitProgressHeight float32 = 4

// exitCardWidth is the width of the exit layer's card: it is a dialog-width
// surface even though it has no title row, close button or footer.
const exitCardWidth float32 = 420

// exitFailureLines keeps a long failure reason inside the card and the card
// inside the smallest window. A filesystem error can carry a full path with no
// break to wrap at; the paragraph breaks those runs anywhere and shows up to
// these lines, so the retry actions remain reachable.
const exitFailureLines = 12

// The focus values the exit layer binds with ui.FocusBind. While the layer is
// up the focus belongs to the layer, never to the page it covers.
const (
	exitFocusWait   = "exit-wait"
	exitFocusRetry  = "exit-retry"
	exitFocusReturn = "exit-return"
)

// exitScheduler hands work to the window thread after a delay. Run sets it to
// the application's PostAfter; tests replace it to step the exit flow without
// a real window.
type exitScheduler func(time.Duration, func())

type exitStatus uint8

const (
	exitIdle exitStatus = iota
	exitWorking
	exitWaiting
	exitFailed
	exitDone
)

// exitFlow is the shell's one exit phase. All real exits (the window close
// under the configured behavior, the tray's 退出应用, the update installer,
// and a workspace-free close) enter through requestExit and end through
// finishExit; nothing else calls allow or Quit.
type exitFlow struct {
	status     exitStatus
	generation uint64
	finish     func()
	failure    error
	canReturn  bool
	openedAt   time.Time

	// focusCaptured and restoreFocus remember where the keyboard was before
	// the layer took it, so returning from a failed exit restores that control.
	focusCaptured bool
	restoreFocus  gfx.ID
}

// exiting reports whether the window belongs to the exit phase: its input is
// blocked, its page overlays are closed, and closing it again is ignored.
func (m *Model) exiting() bool { return m.exit.status != exitIdle }

// requestExit starts the one exit phase. finish is the native step that closes
// the window or ends the application; it is called only after the exit work
// succeeded and the layer stayed up long enough to be seen. A request while an
// exit is already running (or failed and waiting for a choice) is ignored.
func (m *Model) requestExit(finish func()) {
	if finish == nil || m.exit.status != exitIdle {
		return
	}
	if m.development {
		// The reload host paints on its own schedule, as requestClose notes.
		finish()
		return
	}
	m.closeAsk, m.closeAllow = false, nil
	// Viva's modal layers paint above an application overlay. Close the page's
	// own popups and dialogs so nothing is left above the exit layer.
	for _, entry := range sectionEntries {
		m.pageFor(entry.section).CloseOverlays()
	}
	generation := m.exit.generation + 1
	m.exit = exitFlow{
		status:     exitWorking,
		generation: generation,
		finish:     finish,
		openedAt:   time.Now(),
	}
	m.exitFocus = exitFocusWait
	if m.workspace == nil {
		// Nothing is bound: there is no draft or database to wait for, so the
		// common path finishes without showing the layer. A failure still
		// raises the failure layer because there is something to tell the user.
		if err := m.exitWork(); err != nil {
			m.failExit(err)
			return
		}
		m.finishExit()
		return
	}
	m.invalidate()
	m.afterExit(exitPaintDelay, generation, exitWorking, func() {
		m.runExitWork(generation)
	})
}

// requestQuit is the tray and update exits' entry point: it goes through the
// same exit phase and closes the window only when the phase finishes. Closing
// the window is what runs OnClosed's application.Quit; a model without a
// window (tests) uses its quit hook.
func (m *Model) requestQuit() {
	m.requestExit(func() {
		if m.window != nil && !m.window.Closed() {
			m.window.Close()
			return
		}
		if m.quit != nil {
			m.quit()
		}
	})
}

// runExitWork performs the exit work once the layer has been painted, then
// holds the layer for the rest of the minimum duration before closing.
func (m *Model) runExitWork(generation uint64) {
	if err := m.exitWork(); err != nil {
		m.failExit(err)
		return
	}
	m.exit.status = exitWaiting
	wait := m.exitMinDuration() - time.Since(m.exit.openedAt)
	if wait <= 0 {
		m.finishExit()
		return
	}
	m.invalidate()
	m.afterExit(wait, generation, exitWaiting, func() {
		m.finishExit()
	})
}

// exitWork is the ordered set of end-of-application actions. It is the only
// list of them: saving the window frame, committing every page's drafts and
// closing the workspace database all happen before the window may close, and
// the first failure stops the exit with the draft and the connection intact.
// Cancelling the update task is last because it cannot fail and must not run
// when an earlier step may still be retried from the open window.
func (m *Model) exitWork() error {
	if err := m.saveWindowBounds(); err != nil {
		return err
	}
	if err := m.closeWorkspace(); err != nil {
		return err
	}
	m.settings.CancelUpdate()
	return nil
}

// exitMinDuration is the floor for how long the layer stays visible; tests set
// Model.exitMinVisible so that the scheduled finish is deterministic.
func (m *Model) exitMinDuration() time.Duration {
	if m.exitMinVisible > 0 {
		return m.exitMinVisible
	}
	return exitMinimumVisible
}

// afterExit schedules one step for the current generation and phase. A stale
// timer from a previous attempt (or a previous failure that was dismissed) is
// ignored when it fires.
func (m *Model) afterExit(delay time.Duration, generation uint64, status exitStatus, fn func()) {
	run := func() {
		if m.exit.generation != generation || m.exit.status != status {
			return
		}
		fn()
	}
	if m.after != nil {
		m.after(delay, run)
		return
	}
	time.AfterFunc(delay, run)
}

// failExit keeps the window and the draft and raises the failure state on the
// layer. A draft write failure leaves the workspace open, so 返回 is safe; a
// failed database Close leaves a closed handle behind, so that failure offers
// only 重试.
func (m *Model) failExit(err error) {
	m.exit.status = exitFailed
	m.exit.failure = err
	var closed *workspaceCloseError
	m.exit.canReturn = !errors.As(err, &closed)
	m.exitFocus = exitFocusRetry
	m.invalidate()
}

// retryExit reruns the failed exit work. The layer is repainted in its working
// state first, so the user sees the retry rather than the stale error.
func (m *Model) retryExit() {
	if m.exit.status != exitFailed {
		return
	}
	m.exit.generation++
	generation := m.exit.generation
	m.exit.status = exitWorking
	m.exit.failure = nil
	m.exit.canReturn = false
	m.exitFocus = exitFocusWait
	m.invalidate()
	m.afterExit(exitPaintDelay, generation, exitWorking, func() {
		m.runExitWork(generation)
	})
}

// returnFromExit dismisses the failure layer and gives the window back to the
// user with the workspace still open. Only failures before the database was
// released allow this.
func (m *Model) returnFromExit() {
	if m.exit.status != exitFailed || !m.exit.canReturn {
		return
	}
	m.exit.generation++
	m.exit.status = exitIdle
	m.exit.finish = nil
	m.exit.failure = nil
	m.exit.canReturn = false
	m.exitFocus = ""
	m.exit.focusCaptured = false
	m.invalidate()
}

// finishExit performs the native close. Its status changes first, so a close
// request arriving while the native message is in flight is ignored.
func (m *Model) finishExit() {
	if m.exit.status != exitWorking && m.exit.status != exitWaiting {
		return
	}
	finish := m.exit.finish
	m.exit.status = exitDone
	m.exit.finish = nil
	m.exit.failure = nil
	m.exit.canReturn = false
	if finish != nil {
		finish()
	}
}

// guardExitKey runs before Viva routes a key to the page. While the exit layer
// is up the page sees no keys at all; the failure layer's two actions use Tab
// to move between them and Enter/Space to choose.
func (m *Model) guardExitKey(event gfx.KeyEvent) gfx.EventResult {
	if m.exit.status != exitFailed {
		return gfx.EventResult{Handled: true}
	}
	switch event.Key {
	case gfx.KeyTab:
		if m.exit.canReturn {
			if m.exitFocus == exitFocusReturn {
				m.exitFocus = exitFocusRetry
			} else {
				m.exitFocus = exitFocusReturn
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	case gfx.KeyEnter, gfx.KeySpace:
		switch m.exitFocus {
		case exitFocusRetry:
			m.retryExit()
			return gfx.EventResult{Handled: true, Repaint: true}
		case exitFocusReturn:
			if m.exit.canReturn {
				m.returnFromExit()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
	}
	return gfx.EventResult{Handled: true}
}

// exitOverlay is the exit phase's one visual state. It blocks the page's
// pointer surface, keeps the focus on its card (or its failure actions), and
// paints the same letterboxed card in both themes. The key and shortcut guards
// are installed before Viva's page routing, so page-wide shortcuts cannot fire
// against the page underneath either.
func (m *Model) exitOverlay() {
	if m.exit.status == exitIdle {
		if id := m.exit.restoreFocus; !id.IsZero() {
			m.exit.restoreFocus = gfx.ID{}
			ui.Canvas().RequestFocus(id)
		}
		return
	}
	if !m.exit.focusCaptured {
		m.exit.restoreFocus = ui.Canvas().Focused()
		m.exit.focusCaptured = true
	}
	theme := ui.PageTheme()
	bounds := ui.PageBounds()
	scrim := gfx.Color{Alpha: 0.40}
	if theme.Background.Red < 0.5 {
		scrim.Alpha = 0.50
	}
	look := vivacomponents.DialogRecipe(*theme)
	padding := theme.Metrics.PadSurface + theme.Metrics.GapItem
	gap := theme.Metrics.GapItem * 2
	ui.Overlay(ui.OverlaySpec{Band: ui.LayerPaneChrome, Bounds: bounds}).Children(func() {
		ui.Column().Fill().Center().Draw(func(d *ui.DrawContext) {
			d.Canvas.Fill(d.Rect, scrim)
			d.Canvas.Block(d.Rect)
		}).Children(func() {
			card := ui.Column().Width(exitCardWidth).
				MaxWidth(max(bounds.Width-32, 0)).
				Pad(padding).Gap(gap).Items(ui.Start).
				Radius(look.Radius).Border(1, look.Border).Background(look.Fill)
			if m.exit.status == exitFailed {
				card.Children(func() {
					typography.BodyParagraph("退出失败："+exitFailureText(m.exit.failure), exitFailureLines).
						Color(theme.Danger).
						OverflowWrap(ui.OverflowWrapAnywhere).
						FillWidth()
					ui.Row().FillWidth().Gap(theme.Metrics.GapItem).Justify(ui.End).Items(ui.Center).
						Children(func() {
							if m.exit.canReturn {
								button := ui.FocusBind(ui.Button("返回").Secondary(), &m.exitFocus, exitFocusReturn)
								if button.Clicked() {
									m.returnFromExit()
								}
							}
							button := ui.FocusBind(ui.Button("重试").Primary(), &m.exitFocus, exitFocusRetry)
							if button.Clicked() {
								m.retryExit()
							}
						})
				})
				return
			}
			card.Children(func() {
				ui.Progress(0).Indeterminate().FillWidth().Height(exitProgressHeight).Label("退出进度")
				typography.Body("正在退出，请稍候…").Muted()
			})
			ui.FocusBind(card.Hit(ui.ID(), "正在退出"), &m.exitFocus, exitFocusWait)
		})
	})
}

// exitFailureText folds the errors.Join separator into the sentence the card
// shows. The underlying page already reports its own save failure; this line
// says why the window is still here.
func exitFailureText(err error) string {
	if err == nil {
		return "未知错误"
	}
	return strings.ReplaceAll(err.Error(), "\n", "；")
}
