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
func outlineTestPage(t *testing.T, width, height int, blocks []domain.NoteBlock) (*app.Driver, *Model) {
	t.Helper()
	repo := newFakeRepository()
	model := New()
	model.SetDataSource(Sources{Tree: repo, Window: &fakeWindow{}})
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
	return driver, model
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

// switchRail opens the header's mode menu and takes one of its two rows.
func switchRail(t *testing.T, driver *app.Driver, model *Model, item string) {
	t.Helper()
	if !pagetest.TryClick(t, driver, "切换侧栏视图") {
		t.Fatal("the rail header has no mode button")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !pagetest.TryClick(t, driver, item) {
		t.Fatalf("the mode menu has no %q row", item)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
}

// openOutlineRail switches the left rail from the directory to the note's
// outline.
func openOutlineRail(t *testing.T, driver *app.Driver, model *Model) {
	t.Helper()
	switchRail(t, driver, model, "大纲")
	if model.railView != railOutline {
		t.Fatal("the rail did not switch to the outline")
	}
}

// railShows reports whether the rail painted value: the same words may also be
// in the note's body, which is to the right of the split.
func railShows(driver *app.Driver, value string) bool {
	for _, text := range driver.Snapshot().Texts {
		if text.Value == value && text.Bounds.X < 240 {
			return true
		}
	}
	return false
}

// railTextBounds is the box of a text painted in the rail: the words also
// appear in the body, and the rail's copy is the one to the left of the split.
func railTextBounds(t *testing.T, driver *app.Driver, value string) gfx.Rect {
	t.Helper()
	for _, text := range driver.Snapshot().Texts {
		if text.Value == value && text.Bounds.X < 240 {
			return text.Bounds
		}
	}
	t.Fatalf("the rail painted no %q", value)
	return gfx.Rect{}
}

// railTextX is the left edge of a text painted in the rail.
func railTextX(t *testing.T, driver *app.Driver, value string) float32 {
	t.Helper()
	return railTextBounds(t, driver, value).X
}

// railHit is the bounds of a control in the rail, named by its accessible label.
func railHit(t *testing.T, driver *app.Driver, label string) gfx.Rect {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == label && hit.Bounds.X < 240 {
			return hit.Bounds
		}
	}
	t.Fatalf("the rail has no %q control", label)
	return gfx.Rect{}
}

// TestNotesRailModes: the left rail starts as the directory, its header cycles
// to the outline and back through one menu, and the outline brings none of the
// directory's four commands with it. The note's width is the same either way.
func TestNotesRailModes(t *testing.T) {
	driver, model := outlineTestPage(t, 749, 580, outlineFixture())
	if model.railView != railDirectory {
		t.Fatal("the page did not start in the directory")
	}
	if !railShows(driver, "目录") {
		t.Fatal("the directory mode did not name the header 目录")
	}
	mode := railHit(t, driver, "切换侧栏视图")
	if inset := railTextX(t, driver, "目录") - mode.X; inset < 4 {
		t.Fatalf("the mode label sits %.1f inside its button background, want padding", inset)
	}
	if !pagetest.HasControl(driver, "搜索笔记") || !pagetest.HasControl(driver, "新建笔记") ||
		!pagetest.HasControl(driver, "新建文件夹") {
		t.Fatal("the directory rail is missing one of its keys")
	}
	if !pagetest.HasControl(driver, "展开全部") && !pagetest.HasControl(driver, "收起全部") {
		t.Fatal("the directory rail has no expand key")
	}
	pane := model.bodyPane.Width

	// The title search belongs to the tree; switching away closes it.
	if !pagetest.TryClick(t, driver, "搜索笔记") {
		t.Fatal("the directory has no 搜索笔记 key")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	openOutlineRail(t, driver, model)
	if model.searchOpen {
		t.Fatal("the outline kept the directory's title search open")
	}
	if !railShows(driver, "大纲") {
		t.Fatal("the outline mode did not name the header 大纲")
	}
	for _, tool := range []string{"搜索笔记", "新建笔记", "新建文件夹", "展开全部", "收起全部"} {
		if pagetest.HasControl(driver, tool) {
			t.Fatalf("the outline rail still shows its %q key", tool)
		}
	}
	if !railShows(driver, "第一节") {
		t.Fatal("the outline rail painted no headings")
	}
	if model.bodyPane.Width != pane {
		t.Fatalf("switching the rail changed the note's width from %.1f to %.1f", pane, model.bodyPane.Width)
	}

	switchRail(t, driver, model, "目录")
	if model.railView != railDirectory {
		t.Fatal("the rail did not switch back to the directory")
	}
	if !railShows(driver, "目录") || !pagetest.HasControl(driver, "搜索笔记") {
		t.Fatal("the directory did not come back")
	}
	if railShows(driver, "第一节") {
		t.Fatal("the outline's rows stayed after switching back")
	}
}

// TestNotesOutlineListsHeadingsAtTheirLevels: the rail's outline is the note's
// heading blocks in document order, H1 through H5 indented by level, with blank
// headings left out and no count in the header.
func TestNotesOutlineListsHeadingsAtTheirLevels(t *testing.T) {
	driver, model := outlineTestPage(t, 1200, 800, outlineFixture())
	openOutlineRail(t, driver, model)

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
	first := railTextX(t, driver, "第一章")
	for index, text := range []string{"第一节", "小小节", "四级", "五级"} {
		x := railTextX(t, driver, text)
		wantX := first + float32(index+1)*outlineIndent
		if x != wantX {
			t.Fatalf("%q starts at %.1f, want %.1f", text, x, wantX)
		}
	}
	if last := railTextX(t, driver, "第二章"); last != first {
		t.Fatalf("a second H1 starts at %.1f, want the first H1's %.1f", last, first)
	}
	// The words sit on the row's vertical center, not at its top edge.
	for _, value := range []string{"第一章", "第一节", "小小节", "四级", "五级"} {
		row := railHit(t, driver, value)
		word := railTextBounds(t, driver, value)
		off := (word.Y + word.Height/2) - (row.Y + row.Height/2)
		if off > 1 || off < -1 {
			t.Fatalf("%q sits %.1f off the row's center", value, off)
		}
	}
}

// TestNotesOutlineWithoutHeadings: a note whose headings are all blank has an
// empty outline with its own sentence, not a blank rail.
func TestNotesOutlineWithoutHeadings(t *testing.T) {
	driver, model := outlineTestPage(t, 1200, 800, []domain.NoteBlock{
		{ID: "p", Kind: domain.NoteBlockText, Text: "只有正文的笔记。"},
	})
	openOutlineRail(t, driver, model)
	if !railShows(driver, "暂无标题") {
		t.Fatal("an empty outline painted no 暂无标题")
	}
	if len(model.outline) != 0 {
		t.Fatalf("outline = %+v, want none", model.outline)
	}
}

// TestNotesOutlineJumpsWithoutMovingTheCaret: clicking a heading scrolls it to
// the top of the body, makes it the active row and leaves the writing caret
// where it was.
func TestNotesOutlineJumpsWithoutMovingTheCaret(t *testing.T) {
	driver, model := outlineTestPage(t, 1200, 800, scrollableOutlineFixture())
	openOutlineRail(t, driver, model)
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
	want := min(titleRowHeight()+bodyTopInset+row.y, model.area.Max())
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
	driver, model := outlineTestPage(t, 1200, 800, scrollableOutlineFixture())
	openOutlineRail(t, driver, model)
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
	want := min(titleRowHeight()+bodyTopInset+row.y, model.area.Max())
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
	driver, model := outlineTestPage(t, 1200, 800, manyHeadingsFixture(count))
	openOutlineRail(t, driver, model)
	if len(model.outline) != count {
		t.Fatalf("outline = %d rows, want %d", len(model.outline), count)
	}
	const target = count - 10
	row, _ := model.rowOf(model.outline[target].block, 0)
	model.scroll = titleRowHeight() + bodyTopInset + row.y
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
// emptying a heading changes the rail on the next paint and is never written
// down.
func TestNotesOutlineUpdatesWithTheDraft(t *testing.T) {
	driver, model := outlineTestPage(t, 1200, 800, outlineFixture())
	openOutlineRail(t, driver, model)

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
	if !railShows(driver, "第一章 · 改名") {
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

// focusedLabel names the hit the keyboard is on, or "" when the focus is in a
// native field rather than a page control.
func focusedLabel(driver *app.Driver) string {
	focused := driver.Snapshot().Focused
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID == focused {
			return hit.Label
		}
	}
	return ""
}

// TestNotesRailModeMenuKeyboard: the mode button is in the tab order, Enter opens
// its menu and Escape closes it, so the switch does not need the pointer.
func TestNotesRailModeMenuKeyboard(t *testing.T) {
	driver, model := outlineTestPage(t, 1200, 800, outlineFixture())
	reached := false
	for index := 0; index < 24; index++ {
		if focusedLabel(driver) == "切换侧栏视图" {
			reached = true
			break
		}
		if err := driver.Key(gfx.KeyTab, 0); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	if !reached {
		t.Fatal("the mode button never took the keyboard")
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !model.railMenu {
		t.Fatal("Enter on the mode button did not open its menu")
	}
	if !pagetest.HasControl(driver, "目录") || !pagetest.HasControl(driver, "大纲") {
		t.Fatal("the keyboard-opened menu painted no rows")
	}
	if pagetest.HasControl(driver, "笔记目录") || pagetest.HasControl(driver, "笔记大纲") {
		t.Fatal("the keyboard-opened menu kept its old labels")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.railMenu {
		t.Fatal("Escape left the mode menu open")
	}
}

// TestNotesOutlineWithoutANote: with no note open, the outline rail asks for a
// note instead of claiming the note has no headings.
func TestNotesOutlineWithoutANote(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	switchRail(t, driver, model, "大纲")
	if !railShows(driver, "在「目录」里选择一篇笔记") {
		t.Fatal("the empty rail did not point at the directory")
	}
	if railShows(driver, "暂无标题") {
		t.Fatal("the rail claimed a note had no headings when no note was open")
	}
	if !pagetest.TryClick(t, driver, "回到笔记目录") {
		t.Fatal("the empty rail's hint is not a control")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.railView != railDirectory {
		t.Fatal("the empty rail's hint did not return to the directory")
	}
	if !pagetest.HasControl(driver, "搜索笔记") {
		t.Fatal("the directory did not come back after the hint")
	}
}

// TestNotesRailMenuClosesWithThePage: the mode menu is an overlay, so the shell's
// page-leave closes it with the note's own menu instead of reopening it later.
func TestNotesRailMenuClosesWithThePage(t *testing.T) {
	driver, model := outlineTestPage(t, 1200, 800, outlineFixture())
	if !pagetest.TryClick(t, driver, "切换侧栏视图") {
		t.Fatal("the rail header has no mode button")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !model.railMenu {
		t.Fatal("the mode button did not open its menu")
	}
	model.CloseOverlays()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.railMenu {
		t.Fatal("the mode menu stayed open after the page closed its overlays")
	}
}
