package tagpicker

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// paint drives one field through the real painter and returns its driver.
func paint(t *testing.T, field *Field, spec Spec) *app.Driver {
	t.Helper()
	view := func(c ui.C) { field.View(c, spec) }
	page := ui.NewPage(ui.PageConfig{View: view})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 800, Height: 400}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	return driver
}

func TestFieldOffersItsOptionsAndReportsAChoice(t *testing.T) {
	field := New()
	var values []string
	spec := Spec{
		Options:     func() []string { return []string{"外卖", "咖啡"} },
		AllowCreate: true,
		OnChange:    func(next []string) { values = next },
	}
	driver := paint(t, &field, spec)

	clickRole(t, driver, "标签", gfx.RoleCombobox)
	if !painted(driver, "外卖") {
		t.Fatal("the picker did not offer its options")
	}
	clickLabel(t, driver, "外卖")
	if len(values) != 1 || values[0] != "外卖" {
		t.Fatalf("values = %v", values)
	}
}

func TestKeyChoosesAndCloses(t *testing.T) {
	field := New()
	driver := paint(t, &field, Spec{
		Options:     func() []string { return []string{"外卖", "咖啡"} },
		AllowCreate: true,
	})

	field.state.Open = true
	for i := 0; i < 2; i++ {
		if _, handled := field.Key(gfx.KeyEvent{Target: field.input, Key: gfx.KeyDown}); !handled {
			t.Fatal("the field did not own Down while its popup was open")
		}
	}
	if _, handled := field.Key(gfx.KeyEvent{Target: field.input, Key: gfx.KeyEnter}); !handled {
		t.Fatal("the field did not own Enter while its popup was open")
	}
	if got := field.Values(); len(got) != 1 || got[0] != "外卖" {
		t.Fatalf("keyboard chose %v", got)
	}
	if _, handled := field.Key(gfx.KeyEvent{Target: field.input, Key: gfx.KeyEscape}); !handled {
		t.Fatal("the field did not own Escape")
	}
	if field.state.Open {
		t.Fatal("Escape left the popup open")
	}
	_ = driver
}

func TestCreateRowFollowsAllowCreate(t *testing.T) {
	createRow := func(allow bool) bool {
		field := New()
		driver := paint(t, &field, Spec{
			Options:     func() []string { return []string{"外卖"} },
			AllowCreate: allow,
		})
		field.state.Open = true
		query := &field.state.Query
		query.ReplaceRange(text.Range{Start: 0, End: query.RuneCount()}, "新标签")
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		return painted(driver, "创建：新标签")
	}
	if !createRow(true) {
		t.Fatal("an allowed create row was not painted")
	}
	if createRow(false) {
		t.Fatal("a create row was painted when creation is off")
	}
}

func painted(driver *app.Driver, want string) bool {
	for _, label := range driver.Snapshot().Labels {
		if label.Value == want {
			return true
		}
	}
	return false
}

func clickLabel(t *testing.T, driver *app.Driver, name string) {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label != name || hit.IsLabel {
			continue
		}
		bounds := hit.Bounds
		if err := driver.Click(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("no control named %q on screen", name)
}

func clickRole(t *testing.T, driver *app.Driver, name string, role gfx.Role) {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label != name || hit.Role != role {
			continue
		}
		bounds := hit.Bounds
		if err := driver.Click(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("no %s named %q on screen", role, name)
}
