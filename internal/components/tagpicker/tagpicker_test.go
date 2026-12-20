package tagpicker

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// paint drives one field through the real painter and returns its driver.
func paint(t *testing.T, field *Field, spec Spec) *app.Driver {
	t.Helper()
	view := func() { field.View(spec) }
	page := ui.NewPage(ui.PageConfig{View: view})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 800, Height: 400}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	return driver
}

// onePickerServesAllThreeForms is the shared case set for the three call sites:
// the record form (creation allowed, seven rows), the template form (creation
// off, seven rows) and the analysis curve (its own label, five rows). Each case
// opens the popup, counts its rows and chooses a tag.
func TestOnePickerServesAllThreeForms(t *testing.T) {
	options := []string{"外卖", "咖啡", "三餐", "零食", "买菜", "水果", "奶茶", "饮料"}
	cases := []struct {
		name     string
		label    string
		spec     Spec
		wantRows int
	}{
		{
			name: "记一笔", label: "标签",
			spec:     Spec{Options: func() []string { return options }, AllowCreate: true},
			wantRows: 7,
		},
		{
			name: "模板", label: "标签",
			spec:     Spec{Options: func() []string { return options }},
			wantRows: 7,
		},
		{
			name: "曲线", label: "曲线标签",
			spec:     Spec{Options: func() []string { return options }, Label: "曲线标签", MaxRows: 5},
			wantRows: 5,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			field := New()
			var chosen []string
			tc.spec.OnChange = func(values []string) { chosen = values }
			driver := paint(t, &field, tc.spec)

			clickRole(t, driver, tc.label, gfx.RoleCombobox)
			rows := 0
			for _, hit := range driver.Snapshot().Hits {
				if hit.Role == gfx.RoleOption {
					rows++
				}
			}
			if rows != tc.wantRows {
				t.Fatalf("popup rows = %d, want %d", rows, tc.wantRows)
			}
			if !painted(driver, "外卖") {
				t.Fatal("the picker did not offer its options")
			}
			clickLabel(t, driver, "外卖")
			if len(chosen) != 1 || chosen[0] != "外卖" {
				t.Fatalf("chosen = %v", chosen)
			}
		})
	}
}

// TestSelectedValueStaysVisibleOutsideItsOptions is the edited-line rule: a tag
// the form already holds stays painted (chip and popup row) even when the
// current category no longer offers it, so it can be removed.
func TestSelectedValueStaysVisibleOutsideItsOptions(t *testing.T) {
	field := New()
	field.SetValues([]string{"已删除的标签"})
	driver := paint(t, &field, Spec{
		Options: func() []string { return []string{"外卖"} },
	})
	if !painted(driver, "已删除的标签") {
		t.Fatal("the chosen chip disappeared from the field")
	}
	clickRole(t, driver, "标签", gfx.RoleCombobox)
	if !painted(driver, "已删除的标签") {
		t.Fatal("the chosen value disappeared from the popup")
	}
}

func TestDisabledFieldExplainsItself(t *testing.T) {
	field := New()
	driver := paint(t, &field, Spec{Placeholder: "请先选择分类", Disabled: true})
	if !painted(driver, "请先选择分类") {
		t.Fatal("a disabled field did not paint its hint")
	}
}

func TestKeyChoosesAndCloses(t *testing.T) {
	field := New()
	driver := paint(t, &field, Spec{
		Options: func() []string { return []string{"外卖", "咖啡"} },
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
