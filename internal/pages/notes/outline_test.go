package notes

import (
	"strconv"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"transactions/internal/domain"
	"transactions/internal/pages/pagetest"
)

// outlineTestPage opens the notes page at a size and opens one note with the
// given blocks. The page's first paint makes the default folder, so createNote
// has somewhere to put the note.
func outlineTestPage(t *testing.T, width, height int, blocks []domain.NoteBlock) (*app.Driver, *Model, *fakeWindow, *fakeRepository) {
	t.Helper()
	repo := newFakeRepository()
	window := &fakeWindow{}
	model := New()
	model.SetDataSource(Sources{Tree: repo, Window: window})
	model.SetCommands(repo.commands())
	driver := pagetest.RunWith(t, model.View, pagetest.Options{
		Width: width, Height: height, OnScroll: model.Scroll,
	})
	model.createNote()
	model.loadBlocks(blocks)
	model.titleText = "大纲测试"
	model.title.SetText("大纲测试")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	return driver, model, window, repo
}

// outlineFixture is a note with every heading level, one blank heading and text
// between them: the outline reads the six named headings and skips the blank.
func outlineFixture() []domain.NoteBlock {
	return []domain.NoteBlock{
		{ID: "h1", Kind: domain.NoteBlockHeading, Level: 1, Text: "第一章"},
		{ID: "p1", Kind: domain.NoteBlockText, Text: "正文一"},
		{ID: "h2", Kind: domain.NoteBlockHeading, Level: 2, Text: "第一节"},
		{ID: "h3", Kind: domain.NoteBlockHeading, Level: 3, Text: "小小节"},
		{ID: "blank", Kind: domain.NoteBlockHeading, Level: 2, Text: "   "},
		{ID: "h4", Kind: domain.NoteBlockHeading, Level: 4, Text: "四级"},
		{ID: "h5", Kind: domain.NoteBlockHeading, Level: 5, Text: "五级"},
		{ID: "h6", Kind: domain.NoteBlockHeading, Level: 1, Text: "第二章"},
	}
}

// scrollableOutlineFixture adds filler after the last heading, so a jump has
// room to move the body and the rail has to scroll too.
func scrollableOutlineFixture() []domain.NoteBlock {
	blocks := outlineFixture()
	for index := 0; index < 40; index++ {
		blocks = append(blocks, domain.NoteBlock{
			ID: "f" + strconv.Itoa(index), Kind: domain.NoteBlockText,
			Text: "填充正文，让这一页可以滚动。",
		})
	}
	return blocks
}

// manyHeadingsFixture is a note whose outline is taller than its rail: every
// heading gets one line of text, so the list must scroll to follow the reader.
func manyHeadingsFixture(count int) []domain.NoteBlock {
	blocks := make([]domain.NoteBlock, 0, count*2)
	for index := 0; index < count; index++ {
		number := strconv.Itoa(index + 1)
		blocks = append(blocks,
			domain.NoteBlock{ID: "h" + number, Kind: domain.NoteBlockHeading, Level: 1, Text: "第 " + number + " 节"},
			domain.NoteBlock{ID: "p" + number, Kind: domain.NoteBlockText, Text: "第 " + number + " 节的正文。"},
		)
	}
	return blocks
}

// openOutline presses the band's outline key and waits for the paint it asks
// for.
func openOutline(t *testing.T, driver *app.Driver, model *Model) {
	t.Helper()
	if !pagetest.TryClick(t, driver, "显示大纲") {
		t.Fatal("the band has no outline toggle")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !model.outlineShown {
		t.Fatal("pressing 显示大纲 did not show the outline")
	}
}

// outlineTextX is the left edge of a text painted in the outline rail, whose
// words also appear in the body: only the rail's copy is to the right of the
// body.
func outlineTextX(t *testing.T, driver *app.Driver, pageWidth int, value string) float32 {
	t.Helper()
	left := float32(pageWidth) - outlineWidth
	for _, text := range driver.Snapshot().Texts {
		if text.Value == value && text.Bounds.X > left {
			return text.Bounds.X
		}
	}
	t.Fatalf("the outline painted no %q", value)
	return 0
}

// TestNotesOutlineListsHeadingsAtTheirLevels: the outline is the note's heading
// blocks in document order, H1 through H5 indented by level, with blank headings
// left out and the count saying how many rows there are.
func TestNotesOutlineListsHeadingsAtTheirLevels(t *testing.T) {
	driver, model, _, _ := outlineTestPage(t, 1200, 800, outlineFixture())
	openOutline(t, driver, model)

	want := []struct {
		level int
		text  string
	}{
		{1, "第一章"}, {2, "第一节"}, {3, "小小节"},
		{4, "四级"}, {5, "五级"}, {1, "第二章"},
	}
	if len(model.outline) != len(want) {
		t.Fatalf("outline = %+v, want %d named headings", model.outline, len(want))
	}
	for index, item := range want {
		if model.outline[index].level != item.level || model.outline[index].text != item.text {
			t.Fatalf("outline[%d] = %+v, want level %d %q", index, model.outline[index], item.level, item.text)
		}
	}
	if !pagetest.Shows(driver, "大纲") || !pagetest.Shows(driver, "6") {
		t.Fatal("the header did not name the rail and count its rows")
	}

	first := outlineTextX(t, driver, 1200, "第一章")
	for index, text := range []string{"第一节", "小小节", "四级", "五级"} {
		x := outlineTextX(t, driver, 1200, text)
		wantX := first + float32(index+1)*outlineIndent
		if x != wantX {
			t.Fatalf("%q starts at %.1f, want %.1f", text, x, wantX)
		}
	}
	last := outlineTextX(t, driver, 1200, "第二章")
	if last != first {
		t.Fatalf("a second H1 starts at %.1f, want the first H1's %.1f", last, first)
	}
}

// TestNotesOutlineWithoutHeadings: a note whose headings are all blank has an
// empty rail with its own sentence, not an empty white column.
func TestNotesOutlineWithoutHeadings(t *testing.T) {
	driver, model, _, _ := outlineTestPage(t, 1200, 800, []domain.NoteBlock{
		{ID: "p", Kind: domain.NoteBlockText, Text: "只有正文的笔记。"},
	})
	openOutline(t, driver, model)
	if !pagetest.Shows(driver, "暂无标题") {
		t.Fatal("an empty outline painted no 暂无标题")
	}
	if len(model.outline) != 0 {
		t.Fatalf("outline = %+v, want none", model.outline)
	}
}

// TestNotesOutlineTradesPlacesWithTheTree: at the minimum window the tree, the
// note and the outline do not fit together. Opening the outline lends it the
// tree's room, showing the tree takes the room back, and both states are what
// the workspace remembers.
func TestNotesOutlineTradesPlacesWithTheTree(t *testing.T) {
	driver, model, window, _ := outlineTestPage(t, 749, 580, outlineFixture())
	if model.outlineShown || model.railHidden {
		t.Fatal("the page did not start with the tree and no outline")
	}
	if !pagetest.TryClick(t, driver, "显示大纲") {
		t.Fatal("the outline toggle is not reachable at the minimum width")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !model.outlineShown || !model.railHidden {
		t.Fatalf("outline shown=%v tree hidden=%v, want both, both open", model.outlineShown, model.railHidden)
	}
	if !window.outlineOpen || !window.railHidden {
		t.Fatalf("remembered outline=%v tree hidden=%v, want both true", window.outlineOpen, window.railHidden)
	}
	if !pagetest.Shows(driver, "第一节") {
		t.Fatal("the open outline painted no headings")
	}

	// The tree's key takes the room back; the outline yields.
	if !pagetest.TryClick(t, driver, "显示目录") {
		t.Fatal("the hidden tree has no key to bring it back")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.railHidden || model.outlineShown || model.outlineOpen || window.outlineOpen {
		t.Fatalf("after showing the tree: hidden=%v shown=%v open=%v remembered=%v",
			model.railHidden, model.outlineShown, model.outlineOpen, window.outlineOpen)
	}

	// Opening it again lends it the tree's room again.
	openOutline(t, driver, model)
	if !model.railHidden {
		t.Fatal("the second opening did not lend the tree's room")
	}
	// Closing the outline leaves the tree as the user left it.
	if !pagetest.TryClick(t, driver, "隐藏大纲") {
		t.Fatal("the open outline has no key to close it")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.outlineShown || window.outlineOpen {
		t.Fatal("closing the outline was not remembered")
	}
	if !model.railHidden {
		t.Fatal("closing the outline also restored the tree, which the user did not ask for")
	}
}

// TestNotesOutlineYieldsToANarrowWindowWithoutForgetting: the layout closes the
// outline when the window cannot hold three columns, but the remembered choice
// stays open; widening the window brings it back.
func TestNotesOutlineYieldsToANarrowWindowWithoutForgetting(t *testing.T) {
	driver, model, window, _ := outlineTestPage(t, 1200, 800, outlineFixture())
	openOutline(t, driver, model)
	if model.railHidden {
		t.Fatal("the tree hid at 1200, where all three columns fit")
	}
	if err := driver.Resize(749, 580); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.outlineShown {
		t.Fatal("the outline stayed at a width where three columns cannot fit")
	}
	if !model.outlineOpen || !window.outlineOpen {
		t.Fatal("a resize forgot the open outline")
	}
	if model.railHidden {
		t.Fatal("a resize hid the tree instead of the outline")
	}
	if err := driver.Resize(1200, 800); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !model.outlineShown {
		t.Fatal("the outline did not come back when the room did")
	}
}

// TestNotesOutlineJumpsWithoutMovingTheCaret: clicking a heading scrolls it to
// the top of the body, makes it the active row and leaves the writing caret
// where it was.
func TestNotesOutlineJumpsWithoutMovingTheCaret(t *testing.T) {
	driver, model, _, _ := outlineTestPage(t, 1200, 800, scrollableOutlineFixture())
	openOutline(t, driver, model)
	caret := model.draft.editor().Caret()

	if !pagetest.TryClick(t, driver, "第二章") {
		t.Fatal("the outline has no 第二章 row")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	row, ok := model.rowOf(model.outline[len(model.outline)-1].block, 0)
	if !ok {
		t.Fatal("the last heading has no body row")
	}
	want := min(bodyTopInset+row.y, model.area.Max())
	if model.scroll != want {
		t.Fatalf("scroll = %.1f, want the heading at the top, %.1f", model.scroll, want)
	}
	if model.draft.editor().Caret() != caret {
		t.Fatal("the outline moved the writing caret")
	}
	if model.outlineActive != len(model.outline)-1 {
		t.Fatalf("active row = %d, want the jumped heading %d", model.outlineActive, len(model.outline)-1)
	}
}

// TestNotesOutlineKeyboardMovesThenJumps: the arrows only move the rail's
// keyboard row; Enter is what takes the note there.
func TestNotesOutlineKeyboardMovesThenJumps(t *testing.T) {
	driver, model, _, _ := outlineTestPage(t, 1200, 800, scrollableOutlineFixture())
	openOutline(t, driver, model)
	if !pagetest.TryClick(t, driver, "第一章") {
		t.Fatal("the outline has no 第一章 row")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.outlineList.Selected() != 0 {
		t.Fatalf("selected row = %d, want the clicked first row", model.outlineList.Selected())
	}
	scrolled := model.scroll
	if err := driver.Key(gfx.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.outlineList.Selected() != 1 {
		t.Fatalf("selected row after Down = %d, want 1", model.outlineList.Selected())
	}
	if model.scroll != scrolled {
		t.Fatal("an arrow key moved the note; only Enter should")
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	row, _ := model.rowOf(model.outline[1].block, 0)
	want := min(bodyTopInset+row.y, model.area.Max())
	if model.scroll != want {
		t.Fatalf("scroll after Enter = %.1f, want %.1f", model.scroll, want)
	}
	if model.outlineActive != 1 {
		t.Fatalf("active row = %d, want 1", model.outlineActive)
	}
}

// TestNotesOutlineFollowsTheReadingPosition: scrolling the note moves the fill,
// and the rail scrolls itself when that row leaves its viewport.
func TestNotesOutlineFollowsTheReadingPosition(t *testing.T) {
	const count = 40
	driver, model, _, _ := outlineTestPage(t, 1200, 800, manyHeadingsFixture(count))
	openOutline(t, driver, model)
	if len(model.outline) != count {
		t.Fatalf("outline = %d rows, want %d", len(model.outline), count)
	}
	const target = count - 10
	row, _ := model.rowOf(model.outline[target].block, 0)
	model.scroll = bodyTopInset + row.y
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.outlineActive != target {
		t.Fatalf("active row = %d, want %d", model.outlineActive, target)
	}
	first, last := model.outlineList.Visible()
	if target < first || target > last {
		t.Fatalf("the rail shows rows %d..%d, so its active row %d is out of sight", first, last, target)
	}
}

// TestNotesOutlineUpdatesWithTheDraft: the outline is derived, so renaming or
// re-leveling a heading, or emptying it, changes the rail on the next paint and
// is never written down.
func TestNotesOutlineUpdatesWithTheDraft(t *testing.T) {
	driver, model, _, _ := outlineTestPage(t, 1200, 800, outlineFixture())
	openOutline(t, driver, model)

	blocks := outlineFixture()
	blocks[0].Text = "第一章 · 改名"
	blocks[6].Text = ""
	model.loadBlocks(blocks)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.outline[0].text != "第一章 · 改名" {
		t.Fatalf("renamed heading = %q", model.outline[0].text)
	}
	if !pagetest.Shows(driver, "第一章 · 改名") {
		t.Fatal("the rail did not paint the renamed heading")
	}
	for _, item := range model.outline {
		if item.text == "五级" {
			t.Fatal("an emptied heading stayed in the rail")
		}
	}
	if len(model.outline) != 5 {
		t.Fatalf("outline = %d rows, want 5 after one heading was emptied", len(model.outline))
	}
}
