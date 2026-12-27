package notes

import (
	"testing"

	"transactions/internal/domain"
	"transactions/internal/pages/pagetest"
)

// TestNotesInfoMenuExportsEachFormat: the note's info menu opens an 导出
// submenu, and choosing a format hands the current title and draft blocks to
// the shell in that format. The command is the page's only export seam.
func TestNotesInfoMenuExportsEachFormat(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("导出标题"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("导出正文"); err != nil {
		t.Fatal(err)
	}
	calls := 0
	var gotNote domain.Note
	var gotFormat domain.NoteExportFormat
	model.cmds.ExportNote = func(note domain.Note, format domain.NoteExportFormat) (string, error) {
		calls++
		gotNote, gotFormat = note, format
		return "C:/exports/导出." + format.Extension(), nil
	}

	for _, format := range domain.NoteExportFormats {
		click(t, driver, "笔记信息")
		if !painted(driver, "导出") {
			t.Fatal("the note info menu has no 导出 entry")
		}
		parent := noteControlBounds(t, driver, "导出")
		if err := driver.Move(parent.X+parent.Width/2, parent.Y+parent.Height/2); err != nil {
			t.Fatal(err)
		}
		pagetest.Settle(t, driver)
		if !painted(driver, format.Label()) {
			t.Fatalf("the 导出 submenu did not offer %s", format.Label())
		}
		click(t, driver, format.Label())
		if calls != 1 || gotFormat != format {
			t.Fatalf("after %s: calls=%d format=%q", format.Label(), calls, gotFormat)
		}
		if gotNote.Node.Title != "导出标题" {
			t.Fatalf("exported title = %q", gotNote.Node.Title)
		}
		if len(gotNote.Blocks) == 0 || gotNote.Blocks[0].Text != "导出正文" {
			t.Fatalf("exported blocks = %+v", gotNote.Blocks)
		}
		calls = 0
	}
}

// TestNotesExportCancelIsQuiet: the shell returning an empty path is the
// canceled save dialog, and it leaves the note and its draft untouched.
func TestNotesExportCancelIsQuiet(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	model.cmds.ExportNote = func(domain.Note, domain.NoteExportFormat) (string, error) {
		return "", nil
	}
	before := model.draft.dirty
	click(t, driver, "笔记信息")
	parent := noteControlBounds(t, driver, "导出")
	if err := driver.Move(parent.X+parent.Width/2, parent.Y+parent.Height/2); err != nil {
		t.Fatal(err)
	}
	pagetest.Settle(t, driver)
	click(t, driver, "Markdown")
	if model.draft.dirty != before {
		t.Fatal("a canceled export changed the draft's dirty state")
	}
	if painted(driver, "已导出到") {
		t.Fatal("a canceled export showed a success toast")
	}
}
