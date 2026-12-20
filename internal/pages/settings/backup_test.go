package settings

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// TestBackupPickerOpensAfterThePaint is the crash behind 选择工作空间… opening
// twice: the picker is a native modal, and a modal loop pumps the window's
// messages, so a click handled in the middle of a paint is delivered again to the
// nested repaint. Every command that opens a system dialog has to run in the frame
// after the click — this test fails if one runs while the page is declaring.
func TestBackupPickerOpensAfterThePaint(t *testing.T) {
	model := New()
	model.tab = tabData
	declaring := false
	insidePaint := false
	opened := 0
	spec := Spec{
		Data: DataSection{
			Workspace: t.TempDir(),
			PickWorkspace: func() error {
				opened++
				insidePaint = declaring
				return nil
			},
		},
	}
	model.SetSnapshot(spec)
	page := ui.NewPage(ui.PageConfig{View: func() {
		declaring = true
		defer func() { declaring = false }()
		model.View()
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1100, Height: 1600}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	clickLabel(t, driver, "选择工作空间…")
	if opened != 1 {
		t.Fatalf("the picker opened %d times", opened)
	}
	if insidePaint {
		t.Fatal("the picker opened while the page was declaring: its modal loop would deliver the click twice")
	}
}

// TestBackupOpenRunsAfterThePaint: the 打开 keys hand a directory to the system
// file manager, whose native call waits by pumping the window's messages. Run
// from inside the paint, that call lets a nested repaint end the frame the page
// is still declaring. Both keys run their command after the click's paint, with
// the directory the row names.
func TestBackupOpenRunsAfterThePaint(t *testing.T) {
	model := New()
	model.tab = tabData
	declaring := false
	insidePaint := false
	var revealed []string
	spec := Spec{
		Data: DataSection{
			Workspace: t.TempDir(),
			Directory: t.TempDir(),
			Reveal: func(path string) error {
				revealed = append(revealed, path)
				if declaring {
					insidePaint = true
				}
				return nil
			},
		},
	}
	model.SetSnapshot(spec)
	page := ui.NewPage(ui.PageConfig{View: func() {
		declaring = true
		defer func() { declaring = false }()
		model.View()
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1100, Height: 1600}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	for i, want := range []string{spec.Data.Directory, spec.Data.Workspace} {
		clickNthLabel(t, driver, "打开", i)
		if insidePaint {
			t.Fatalf("打开 #%d revealed a directory while the page was declaring", i)
		}
		if len(revealed) != i+1 || revealed[i] != want {
			t.Fatalf("打开 #%d revealed %q, want %q", i, revealed, want)
		}
	}
}

// clickNthLabel presses the nth enabled control painted with this name, in the
// order the page declared them: 数据备份 has two keys called 打开.
func clickNthLabel(t *testing.T, driver *app.Driver, name string, n int) {
	t.Helper()
	seen := 0
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label != name || hit.IsLabel || hit.Disabled {
			continue
		}
		if seen == n {
			b := hit.Bounds
			if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
			return
		}
		seen++
	}
	t.Fatalf("no control #%d named %q", n, name)
}
