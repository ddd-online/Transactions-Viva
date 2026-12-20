package settings

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/config"
)

// TestNotesSettingsChooseThePageSize: 笔记设置 offers the two modes, hides the
// width row on A4 (its width is the sheet's), and writes the mode it switched
// to. The width is written once the slider settles, not on every frame of a
// drag.
func TestNotesSettingsChooseThePageSize(t *testing.T) {
	var written []config.NotePage
	model := New()
	model.tab = tabNotes
	model.SetSnapshot(Spec{Notes: NotesSection{
		Page: config.NotePage{Mode: config.NotePageA4, Scale: 70},
		SetPageSize: func(page config.NotePage) error {
			written = append(written, page)
			return nil
		},
	}})
	page := ui.NewPage(ui.PageConfig{View: model.View})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1200, Height: 800}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	if !snapshotShows(driver, "页面大小") {
		t.Fatal("笔记设置 has no 页面大小 row")
	}
	if snapshotShows(driver, "页面宽度") {
		t.Fatal("A4 should not offer a width")
	}

	clickLabel(t, driver, "按比例")
	if len(written) != 1 || written[0].Mode != config.NotePageRatio {
		t.Fatalf("switching to 按比例 wrote %+v", written)
	}
	if written[0].Scale != 70 {
		t.Fatalf("the mode switch changed the scale too: %+v", written[0])
	}

	// The shell hands the written value back, and the section shows the slider.
	model.SetSnapshot(Spec{Notes: NotesSection{
		Page: written[0],
		SetPageSize: func(page config.NotePage) error {
			written = append(written, page)
			return nil
		},
	}})
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !snapshotShows(driver, "页面宽度") {
		t.Fatal("按比例 should offer a width")
	}

	// A settled change is written; the slider's own drag guard is its business.
	model.notesSection.scale.Value = 60
	model.notesSection.pending = true
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if len(written) != 2 || written[1].Scale != 60 || written[1].Mode != config.NotePageRatio {
		t.Fatalf("the settled width wrote %+v", written)
	}
	if model.notesSection.pending {
		t.Fatal("the written width is still pending")
	}
}

// TestNotesSectionIsInTheRailInOrder: 笔记设置 sits with the other page
// settings, between 日记配置 and 数据备份.
func TestNotesSectionIsInTheRailInOrder(t *testing.T) {
	var seen []string
	for _, entry := range sections {
		seen = append(seen, entry.title)
	}
	want := []string{"通用设置", "账本管理", "股票设置", "日记配置", "笔记设置", "数据备份", "关于软件"}
	if len(seen) != len(want) {
		t.Fatalf("sections = %v", seen)
	}
	for index := range want {
		if seen[index] != want[index] {
			t.Fatalf("sections = %v, want %v", seen, want)
		}
	}
}
