package settings

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/config"
)

// TestProxyTestResultPaintsItsStatusDot drives 检测 to its result: the row then
// shows the dot that says how the last check went, and that dot has to carry an
// identity, because its tooltip is what explains it. A dot declared without one
// panicked the paint the moment a result arrived.
func TestProxyTestResultPaintsItsStatusDot(t *testing.T) {
	model := New()
	// The proxy lives on 关于软件 beside the update row: only the update check and
	// the download go through it.
	model.tab = tabAbout
	var tested int
	spec := Spec{
		About: AboutSection{
			Proxy: config.ProxySetting{Mode: config.ProxyAuto},
			TestProxy: func(config.ProxySetting) (ProxyTestResult, error) {
				tested++
				return ProxyTestResult{OK: true, Message: "代理连通"}, nil
			},
		},
	}
	model.SetSnapshot(spec)
	page := ui.NewPage(ui.PageConfig{View: model.View})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1200, Height: 800}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	clickLabel(t, driver, "检测")
	waitForHit(t, driver, "上次检测：连通")
	if tested != 1 {
		t.Fatalf("proxy was tested %d times, want 1", tested)
	}

	// The dot explains itself on hover: the tooltip is the only place the
	// result is written, so it has to open.
	var dot gfx.Rect
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "上次检测：连通" {
			dot = hit.Bounds
		}
	}
	if err := driver.Move(dot.X+dot.Width/2, dot.Y+dot.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	for _, label := range driver.Snapshot().Labels {
		if label.Value == "上次检测：连通" {
			return
		}
	}
	t.Fatal("the status dot opened no tooltip")
}

// TestProxyModeLoadsWithTheRealSnapshot: the first 关于软件 paint can still carry
// the previous section's zero snapshot. A later snapshot with the configured mode
// must fill the segmented control, and auto mode must name the resolved address.
func TestProxyModeLoadsWithTheRealSnapshot(t *testing.T) {
	model := New()
	model.tab = tabAbout
	page := ui.NewPage(ui.PageConfig{View: model.View})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1200, Height: 800}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	// The accidental first paint, before the shell rebuilt 关于软件's snapshot.
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.proxyLoaded {
		t.Fatal("a zero proxy snapshot marked the draft loaded")
	}

	model.SetSnapshot(Spec{
		About: AboutSection{
			Proxy:         config.ProxySetting{Mode: config.ProxyAuto},
			ProxyResolved: "http://127.0.0.1:7890",
		},
	})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.proxyMode != config.ProxyAuto {
		t.Fatalf("proxy mode = %q, want auto", model.proxyMode)
	}
	if !snapshotShows(driver, "自动探测：http://127.0.0.1:7890") {
		t.Fatal("auto mode should show the address it resolved")
	}
}
