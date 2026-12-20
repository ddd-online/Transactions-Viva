package settings

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// TestAboutLinksOpenAfterThePaint is the crash behind clicking 项目主页: the
// browser is started by ShellExecute, whose own message loop pumps the window's
// messages. A link handled in the middle of a paint is therefore re-entered by a
// nested repaint, and the outer declaration ends with "an element was declared
// after the page was laid out" — taking the window down after the browser
// opened. Every command that leaves the application for the shell has to run in
// the frame after the click, through c.After.
func TestAboutLinksOpenAfterThePaint(t *testing.T) {
	model := New()
	model.tab = tabAbout
	declaring := false
	insidePaint := false
	var opened []string
	spec := Spec{
		About: AboutSection{
			OpenURL: func(target string) error {
				opened = append(opened, target)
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

	for _, link := range []struct{ label, target string }{
		{"项目主页", projectURL},
		{"问题反馈", issuesURL},
		{"界面由 Viva 绘制", vivaURL},
	} {
		clickLabel(t, driver, link.label)
		if insidePaint {
			t.Fatalf("%s opened while the page was declaring; the browser's message loop would re-enter the paint", link.label)
		}
		if len(opened) == 0 || opened[len(opened)-1] != link.target {
			t.Fatalf("%s opened %q, want %q", link.label, opened, link.target)
		}
	}
	if len(opened) != 3 {
		t.Fatalf("the links opened %q, want three", opened)
	}
}
