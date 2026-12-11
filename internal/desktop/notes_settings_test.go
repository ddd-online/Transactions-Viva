package desktop

import (
	"testing"

	"transactions/internal/config"
)

// TestNotesPageSizeIsSavedAndApplied: 笔记设置 writes the note page's width into
// the configuration, and the 笔记 page wraps at it in the same session — the
// setting is a measure, so no note is reloaded for it.
func TestNotesPageSizeIsSavedAndApplied(t *testing.T) {
	driver, m := open(t)
	click(t, driver, "笔记")
	click(t, driver, "新建笔记")
	settle(t, driver)

	// The body's hit is the pane; the title's is the page, so the title is what
	// says how wide the note's page is — and it starts where the text starts.
	pane, ok := controlBounds(driver, "笔记正文")
	if !ok {
		t.Fatal("the note has no body")
	}
	title, ok := controlBounds(driver, "笔记标题")
	if !ok {
		t.Fatal("the note has no title")
	}
	if !closeEnough(title.Width, 794) {
		t.Fatalf("the A4 page is %v wide, want the 794 px sheet", title.Width)
	}

	// 按比例, chosen in the panel, keeps the slider's default and reaches the
	// configuration.
	click(t, driver, "设置")
	click(t, driver, "笔记设置")
	if shows(driver, "页面宽度") {
		t.Fatal("A4 should not offer a width")
	}
	click(t, driver, "按比例")
	settle(t, driver)
	if m.config.NotesPage.Mode != config.NotePageRatio {
		t.Fatalf("the mode was not saved: %+v", m.config.NotesPage)
	}

	click(t, driver, "笔记")
	settle(t, driver)
	wide, ok := controlBounds(driver, "笔记标题")
	if !ok {
		t.Fatal("the note has no title after the change")
	}

	// Half the pane is half of four fifths: the percentage is the pane's share.
	if err := m.setNotesPageSize(config.NotePage{Mode: config.NotePageRatio, Scale: 50}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	half, ok := controlBounds(driver, "笔记标题")
	if !ok {
		t.Fatal("the note has no title at half width")
	}
	if !closeEnough(wide.Width, half.Width*8/5) {
		t.Fatalf("80%% of the pane is %v wide against %v at 50%%, want eight fifths", wide.Width, half.Width)
	}
	if wide.Width >= 794 {
		t.Fatalf("the scaled page is %v wide, want less than the A4 sheet", wide.Width)
	}
	if !closeEnough(wide.X+wide.Width/2, pane.X+pane.Width/2) {
		t.Fatalf("the page is not centred in its pane: title %v, pane %v", wide, pane)
	}
}

// closeEnough compares two layout measurements to within a pixel.
func closeEnough(got, want float32) bool {
	return got > want-1 && got < want+1
}
