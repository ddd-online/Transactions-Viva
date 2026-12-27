package desktop

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/config"
	"transactions/internal/pages/page"
)

// exitTestScheduler collects the exit phase's delayed steps so a test can
// inspect what will happen next and run it after painting the state it belongs
// to. The delay itself is not waited for: the flow under test is the order and
// the state, not a real clock.
type exitTestScheduler struct {
	pending []func()
}

func (s *exitTestScheduler) after(_ time.Duration, fn func()) {
	s.pending = append(s.pending, fn)
}

func (s *exitTestScheduler) runNext(t *testing.T) {
	t.Helper()
	if len(s.pending) == 0 {
		t.Fatal("no exit step is scheduled")
	}
	fn := s.pending[0]
	s.pending = s.pending[1:]
	fn()
}

// exitProbePage stands in for a page with unsaved work: it counts Leave calls
// and reports the error the test gives it without depending on a page package.
type exitProbePage struct {
	left int
	err  error
	fn   func() error
}

func (p *exitProbePage) View() {}

func (p *exitProbePage) Leave() error {
	p.left++
	if p.fn != nil {
		if err := p.fn(); err != nil {
			return err
		}
	}
	return p.err
}

// exitInputProbePage is the page underneath the exit layer: its button and
// page-wide shortcut must not see input while the layer is up, but the same
// shortcut works before the layer appears.
type exitInputProbePage struct {
	clicks    int
	shortcuts int
}

func (p *exitInputProbePage) View() {
	ui.Text("底层内容")
	if ui.Button("底层按钮").Clicked() {
		p.clicks++
	}
	if ui.Shortcut(ui.Primary, "z") {
		p.shortcuts++
	}
}

// controlBoundsOf returns the first non-text hit with the given label.
func controlBoundsOf(t *testing.T, driver *app.Driver, label string) gfx.Rect {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if !hit.IsLabel && hit.Label == label {
			return hit.Bounds
		}
	}
	t.Fatalf("no control named %q", label)
	return gfx.Rect{}
}

// TestExitShowsTheLayerUntilItsWorkFinishes drives the happy path: a close
// request paints the exit layer, every page's draft is committed before the
// workspace closes, the native close runs only after the work and the minimum
// stay, and another close request while the phase is running changes nothing.
func TestExitShowsTheLayerUntilItsWorkFinishes(t *testing.T) {
	driver, model := open(t)
	model.config.WorkspaceDir = t.TempDir()
	model.config.CloseBehavior = config.CloseQuit
	model.exitMinVisible = time.Hour
	scheduler := &exitTestScheduler{}
	model.after = scheduler.after

	sawWorkspace := false
	probe := &exitProbePage{fn: func() error {
		sawWorkspace = model.workspace != nil
		return nil
	}}
	model.pages[SectionDiary] = page.New(probe)

	closed := 0
	model.requestClose(func() {
		closed++
		if model.workspace != nil {
			t.Error("the native close ran while the workspace was still open")
		}
	})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !shows(driver, "正在退出，请稍候…") {
		t.Fatal("the exit layer did not appear")
	}
	if !hasControl(driver, "退出进度") {
		t.Fatal("the exit layer has no accessible progress bar")
	}

	// A second close while the layer is up is the same request, not a new one.
	model.requestClose(func() { closed++ })
	if len(scheduler.pending) != 1 || closed != 0 || probe.left != 0 {
		t.Fatalf("after a duplicate close: pending=%d closed=%d leave=%d", len(scheduler.pending), closed, probe.left)
	}

	scheduler.runNext(t)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !sawWorkspace {
		t.Fatal("the page left after the workspace had already been closed")
	}
	if probe.left != 1 || model.workspace != nil {
		t.Fatalf("after the exit work: leave=%d workspace=%v", probe.left, model.workspace)
	}
	if closed != 0 {
		t.Fatal("the native close ran before the exit layer's minimum stay")
	}
	if !shows(driver, "正在退出，请稍候…") {
		t.Fatal("the exit layer disappeared while the close was still scheduled")
	}
	scheduler.runNext(t)
	if closed != 1 {
		t.Fatalf("native close calls = %d, want 1", closed)
	}
}

// TestExitFailureKeepsTheWindowForRetry puts a failed draft write in front of
// the exit: the layer shows the error, the workspace stays open, and 重试 runs
// the same work again without the window closing first.
func TestExitFailureKeepsTheWindowForRetry(t *testing.T) {
	driver, model := open(t)
	model.config.WorkspaceDir = t.TempDir()
	model.config.CloseBehavior = config.CloseQuit
	model.exitMinVisible = time.Hour
	scheduler := &exitTestScheduler{}
	model.after = scheduler.after
	probe := &exitProbePage{err: errors.New("磁盘已满")}
	model.pages[SectionDiary] = page.New(probe)
	closed := 0
	model.requestClose(func() { closed++ })
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	scheduler.runNext(t)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !shows(driver, "退出失败：磁盘已满") {
		t.Fatal("the exit layer did not show the failed write")
	}
	if !hasControl(driver, "重试") || !hasControl(driver, "返回") {
		t.Fatal("the failed exit layer is missing its actions")
	}
	if closed != 0 || model.workspace == nil {
		t.Fatalf("after a failed exit: closed=%d workspace=%v", closed, model.workspace)
	}

	probe.err = nil
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !shows(driver, "正在退出，请稍候…") {
		t.Fatal("重试 did not return to the working exit layer")
	}
	scheduler.runNext(t)
	if model.workspace != nil {
		t.Fatal("retry did not close the workspace")
	}
	scheduler.runNext(t)
	if closed != 1 {
		t.Fatalf("native close calls = %d, want 1", closed)
	}
}

// TestExitFailureCanReturnToTheApp chooses 返回 on a failed draft write: the
// layer goes away, nothing closes, and closing again later takes the normal
// exit path.
func TestExitFailureCanReturnToTheApp(t *testing.T) {
	driver, model := open(t)
	model.config.WorkspaceDir = t.TempDir()
	model.config.CloseBehavior = config.CloseQuit
	model.exitMinVisible = time.Hour
	scheduler := &exitTestScheduler{}
	model.after = scheduler.after
	probe := &exitProbePage{err: errors.New("磁盘已满")}
	model.pages[SectionDiary] = page.New(probe)
	closed := 0
	model.requestClose(func() { closed++ })
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	scheduler.runNext(t)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "返回")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if closed != 0 || model.exiting() {
		t.Fatalf("返回 did not return to the app: closed=%d exiting=%v", closed, model.exiting())
	}
	if shows(driver, "正在退出，请稍候…") || shows(driver, "退出失败") {
		t.Fatal("the exit layer stayed after 返回")
	}
	if model.workspace == nil {
		t.Fatal("返回 left the workspace closed")
	}

	probe.err = nil
	model.requestClose(func() { closed++ })
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !shows(driver, "正在退出，请稍候…") {
		t.Fatal("a second close after 返回 did not raise the exit layer")
	}
	scheduler.runNext(t)
	scheduler.runNext(t)
	if closed != 1 {
		t.Fatalf("native close calls after retrying the close = %d, want 1", closed)
	}
}

// TestExitFailureWrapsALongReasonInsideTheCard gives the layer an error with a
// long path and no break opportunity: the reason must wrap inside the card and
// keep its tail, where the operating system's actual reason often lives.
func TestExitFailureWrapsALongReasonInsideTheCard(t *testing.T) {
	driver, model := open(t)
	model.config.WorkspaceDir = t.TempDir()
	model.config.CloseBehavior = config.CloseQuit
	model.exitMinVisible = time.Hour
	scheduler := &exitTestScheduler{}
	model.after = scheduler.after
	const tail = "TAILMARKER"
	probe := &exitProbePage{err: errors.New(`保存窗口位置失败：C:\` + strings.Repeat("long-folder\\", 24) + " " + tail)}
	model.pages[SectionDiary] = page.New(probe)
	model.requestClose(func() {})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	scheduler.runNext(t)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}

	retry := controlBoundsOf(t, driver, "重试")
	rightEdge := retry.X + retry.Width
	sawReason, sawTail := false, false
	for _, label := range driver.Snapshot().Labels {
		if !strings.Contains(label.Value, "退出失败") && !strings.Contains(label.Value, tail) {
			continue
		}
		if strings.Contains(label.Value, "退出失败") {
			sawReason = true
		}
		if strings.Contains(label.Value, tail) {
			sawTail = true
		}
		if label.Bounds.X+label.Bounds.Width > rightEdge+0.5 {
			t.Fatalf("the failure reason runs past the card: label %q ends at %.1f, card content ends at %.1f",
				label.Value, label.Bounds.X+label.Bounds.Width, rightEdge)
		}
	}
	if !sawReason || !sawTail {
		t.Fatalf("the failure layer did not show the whole reason: reason=%v tail=%v", sawReason, sawTail)
	}
}

// TestExitWithoutWorkspaceFinishesWithoutTheLayer keeps the workspace gate's
// close immediate: there is no draft or database to wait for, so the layer
// would only add latency.
func TestExitWithoutWorkspaceFinishesWithoutTheLayer(t *testing.T) {
	model := New()
	closed := 0
	model.requestClose(func() { closed++ })
	if closed != 1 {
		t.Fatalf("a workspace-free close called finish %d times, want 1", closed)
	}
	if model.exiting() && model.exit.status != exitDone {
		t.Fatalf("workspace-free close left status %v", model.exit.status)
	}
}

// TestExitLayerBlocksThePageUnderIt checks both input paths that bypass the
// pointer: a press on a page button and a page-wide keyboard shortcut. The
// shortcut works before the layer, proving the test is looking at the route
// the guard is meant to close.
func TestExitLayerBlocksThePageUnderIt(t *testing.T) {
	driver, model := open(t)
	model.config.WorkspaceDir = t.TempDir()
	model.config.CloseBehavior = config.CloseQuit
	model.exitMinVisible = time.Hour
	scheduler := &exitTestScheduler{}
	model.after = scheduler.after
	probe := &exitInputProbePage{}
	model.pages[SectionAccounting] = page.New(probe)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Chord(ui.Primary, "z"); err != nil {
		t.Fatal(err)
	}
	if probe.shortcuts != 1 {
		t.Fatalf("page shortcut before exit = %d, want 1", probe.shortcuts)
	}
	button := controlBoundsOf(t, driver, "底层按钮")
	probe.shortcuts = 0

	model.requestClose(func() {})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !shows(driver, "正在退出，请稍候…") {
		t.Fatal("the exit layer did not appear")
	}
	if err := driver.Click(button.X+button.Width/2, button.Y+button.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Chord(ui.Primary, "z"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if probe.clicks != 0 || probe.shortcuts != 0 {
		t.Fatalf("page saw input under the exit layer: clicks=%d shortcuts=%d", probe.clicks, probe.shortcuts)
	}
}

// TestTrayQuitUsesTheExitLayer drives the tray's 退出应用 through the same
// phase: the layer is painted before the workspace closes and the quit hook
// runs only after the work and the minimum stay.
func TestTrayQuitUsesTheExitLayer(t *testing.T) {
	driver, model := open(t)
	model.exitMinVisible = time.Hour
	scheduler := &exitTestScheduler{}
	model.after = scheduler.after
	quit := 0
	model.quit = func() { quit++ }
	model.requestQuit()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !shows(driver, "正在退出，请稍候…") {
		t.Fatal("the tray exit did not paint the exit layer")
	}
	if quit != 0 || model.workspace == nil {
		t.Fatalf("before the work: quit=%d workspace=%v", quit, model.workspace)
	}
	scheduler.runNext(t)
	if model.workspace != nil || quit != 0 {
		t.Fatalf("after the work: quit=%d workspace=%v", quit, model.workspace)
	}
	scheduler.runNext(t)
	if quit != 1 {
		t.Fatalf("quit calls = %d, want 1", quit)
	}
}

// TestLeavingASectionStopsWhenItsDraftCannotBeSaved applies the same Leave
// contract to ordinary navigation: a page that could not write its draft stays
// on screen instead of being hidden with the unsaved text.
func TestLeavingASectionStopsWhenItsDraftCannotBeSaved(t *testing.T) {
	model := New()
	probe := &exitProbePage{err: errors.New("磁盘已满")}
	model.pages[SectionAccounting] = page.New(probe)
	model.section = SectionAccounting
	model.openSection(SectionDiary)
	if model.section != SectionAccounting {
		t.Fatalf("navigation left the section with an unsaved draft: section = %v", model.section)
	}
	if probe.left != 1 {
		t.Fatalf("Leave calls = %d, want 1", probe.left)
	}
}
