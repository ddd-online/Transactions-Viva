package notes

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/domain"
)

// TestNotesTypesTitleAndBlocks writes a title and two text blocks, waits for the
// autosave and reads them back from the workspace.
func TestNotesTypesTitleAndBlocks(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("周会"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("第一行"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("第二行"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	note := noteByTitle(t, fake, "周会")
	if len(note.Blocks) != 2 {
		t.Fatalf("blocks = %d, want 2: %+v", len(note.Blocks), note.Blocks)
	}
	if note.Blocks[0].Text != "第一行" || note.Blocks[1].Text != "第二行" {
		t.Fatalf("blocks = %+v", note.Blocks)
	}
	if note.Blocks[0].Kind != domain.NoteBlockText {
		t.Fatalf("first block kind = %q", note.Blocks[0].Kind)
	}
}

// TestNotesHeadingMarkNamesTheLevel: a heading's grip carries the icon of its
// level in the gutter left of it, and a paragraph's grip carries none.
func TestNotesHeadingMarkNamesTheLevel(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("标题标"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("小节"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("正文"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	hoverBlock(t, driver, "小节")
	click(t, driver, "块操作")
	click(t, driver, "转为标题 2")
	advance(t, driver)

	// The pointer over the heading paints its grip and the mark beside it.
	hoverBlock(t, driver, "小节")
	grip := noteControlBounds(t, driver, "块操作")
	mark, ok := markLeftOfGrip(driver, grip)
	if !ok {
		t.Fatal("a heading's grip should carry a mark left of it")
	}
	if mark.Width < 8 || mark.Height < 8 || mark.Width > grip.Width || mark.Height > grip.Width {
		t.Fatalf("the heading mark = %v, want an icon in the gutter left of the grip", mark)
	}
	if mark.X+mark.Width > grip.X+1 {
		t.Fatalf("the heading mark %v runs into the grip %v", mark, grip)
	}

	// The paragraph under it has no mark.
	hoverBlock(t, driver, "正文")
	grip = noteControlBounds(t, driver, "块操作")
	if mark, ok := markLeftOfGrip(driver, grip); ok {
		t.Fatalf("a paragraph should carry no mark, got %v", mark)
	}

	// A narrow window narrows the page, not the gutter: the mark stays beside the
	// grip because the page gives up its width first (pageMargin).
	// The page-level driver is the shell's content column, 204px narrower than
	// the window it drove before.
	if err := driver.Resize(749, 580); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	hoverBlock(t, driver, "小节")
	grip = noteControlBounds(t, driver, "块操作")
	if _, ok := markLeftOfGrip(driver, grip); !ok {
		t.Fatal("a narrow window should keep the heading's mark by narrowing the page")
	}
}

// TestNotesTitleIsAField drives the band's title: it is a field from the start,
// Enter in it leaves for the body, and what is typed is the note's title.
func TestNotesTitleIsAField(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if role := noteHitRole(t, driver, "笔记标题"); role != gfx.RoleTextField {
		t.Fatalf("the title has role %v, want a field", role)
	}
	if err := driver.Type("周会"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	// Enter leaves the title for the body, so the next words are the note's.
	if err := driver.Type("第一行"); err != nil {
		t.Fatalf("typing after Enter in the title: %v", err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "周会")
	if len(note.Blocks) == 0 || note.Blocks[0].Text != "第一行" {
		t.Fatalf("blocks = %+v", note.Blocks)
	}

	// The title is edited by clicking it, with no mode to enter first.
	click(t, driver, "笔记标题")
	if err := driver.Key(gfx.KeyEnd, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("纪要"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if note := noteByTitle(t, fake, "周会纪要"); note.Node.Title != "周会纪要" {
		t.Fatalf("stored title = %q", note.Node.Title)
	}
}

// TestNotesTitleScrollsWithTheDocument: the note's name is the first line of the
// document, in the same column as the body and below the editor band, and the
// document's scroll moves it like any other line instead of leaving it pinned
// above the writing surface.
func TestNotesTitleScrollsWithTheDocument(t *testing.T) {
	driver, model := outlineTestPage(t, 1200, 800, scrollableOutlineFixture())
	title := noteControlBounds(t, driver, "笔记标题")
	body := noteControlBounds(t, driver, "笔记正文")
	band := noteControlBounds(t, driver, "笔记信息")
	if title.Y < band.Y+band.Height {
		t.Fatalf("title %v should sit below the editor band %v", title, band)
	}
	if title.Y+title.Height > body.Y {
		t.Fatalf("title %v should sit above the body %v, inside the document", title, body)
	}
	if !nearPixel(float64(title.X), float64(model.bodyLayout.column)) ||
		!nearPixel(float64(title.X+title.Width), float64(model.bodyLayout.column+model.bodyLayout.width)) {
		t.Fatalf("title %v, want the body's text column at %.1f", title, model.bodyLayout.column)
	}
	if err := driver.Scroll(gfx.ScrollEvent{
		X: title.X + 24, Y: title.Y + title.Height/2, DeltaY: 24,
	}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.scroll <= 0 {
		t.Fatal("the wheel over the title did not scroll the document")
	}
	after := noteControlBounds(t, driver, "笔记标题")
	if after.Y >= title.Y {
		t.Fatalf("title stayed at y=%.1f after the document scrolled to %.1f", after.Y, model.scroll)
	}
}

// TestNotesBackspaceMergesAndUndoRestores drives the block semantics and the
// snapshot undo: Enter splits, Backspace at the start merges, Ctrl+Z restores.
func TestNotesBackspaceMergesAndUndoRestores(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("会"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("一二"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("三四"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "会")
	if len(note.Blocks) != 2 {
		t.Fatalf("after Enter blocks = %d, want 2", len(note.Blocks))
	}

	// Backspace at the second block's start joins it into the first.
	if err := driver.Key(gfx.KeyHome, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note = noteByTitle(t, fake, "会")
	if len(note.Blocks) != 1 || note.Blocks[0].Text != "一二三四" {
		t.Fatalf("after merge = %+v", note.Blocks)
	}

	// Ctrl+Z restores both the text and the block list.
	if err := driver.Chord(gfx.ModifierControl, "z"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note = noteByTitle(t, fake, "会")
	if len(note.Blocks) != 2 || note.Blocks[0].Text != "一二" || note.Blocks[1].Text != "三四" {
		t.Fatalf("after undo = %+v", note.Blocks)
	}
}

// TestNotesSlashMenuTurnsABlockIntoAHeading opens the "/" menu and takes 标题 1.
func TestNotesSlashMenuTurnsABlockIntoAHeading(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("大纲"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("/"); err != nil {
		t.Fatal(err)
	}
	// The band carries its own 标题 1 button; the menu row that belongs to this
	// slash is the one painted last.
	clickLast(t, driver, "标题 1")
	if err := driver.Type("开会"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "大纲")
	if len(note.Blocks) != 1 {
		t.Fatalf("blocks = %+v", note.Blocks)
	}
	if note.Blocks[0].Kind != domain.NoteBlockHeading || note.Blocks[0].Level != 1 || note.Blocks[0].Text != "开会" {
		t.Fatalf("heading block = %+v", note.Blocks[0])
	}
}

// TestNotesCommandMenuOpensOnTheDunhao types "、" in an empty block: Chinese
// prose reaches for 顿号 where a form reaches for "/", so the same menu opens,
// the mark itself is never inserted, and the note keeps its text.
func TestNotesCommandMenuOpensOnTheDunhao(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("顿号"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("、"); err != nil {
		t.Fatal(err)
	}
	if !painted(driver, "标题 1") {
		t.Fatal("typing 、 should open the command menu")
	}
	if err := driver.Key(gfx.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("小节"); err != nil {
		t.Fatalf("typing after the command menu: %v", err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "顿号")
	if len(note.Blocks) != 1 || note.Blocks[0].Kind != domain.NoteBlockHeading ||
		note.Blocks[0].Level != 1 || note.Blocks[0].Text != "小节" {
		t.Fatalf("blocks after the command menu = %+v", note.Blocks)
	}
}

// TestNotesBlockBandWaitsForTheGrip: a pointer over a block paints its grip and
// nothing else; only a pointer on the grip itself washes the block, and the wash
// covers that block alone.
func TestNotesBlockBandWaitsForTheGrip(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("底色"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("甲"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("乙"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	first := noteTextBounds(t, driver, "甲")
	if err := driver.Move(first.X+first.Width/2, first.Y+first.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if band, ok := blockBand(driver, first); ok {
		t.Fatalf("the band %v should wait for the pointer to reach the grip", band)
	}

	hoverBlock(t, driver, "甲")
	band, ok := blockBand(driver, first)
	if !ok {
		t.Fatal("a pointer on the grip should wash the block it drags")
	}
	second := noteTextBounds(t, driver, "乙")
	if band.Y+band.Height > second.Y {
		t.Fatalf("the band %v runs into the block below it %v", band, second)
	}
}

// TestNotesGripStandsClearOfTheBlockWash: the handle and the band behind its block
// are two shapes. The band starts to the right of the grip's box, so nothing of the
// wash runs under the handle and cuts its corner off.
func TestNotesGripStandsClearOfTheBlockWash(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("间隙"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("甲"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	// The pointer comes onto the block first, so its grip is declared, and then
	// onto the grip itself.
	row := noteTextBounds(t, driver, "甲")
	if err := driver.Move(row.X+row.Width/2, row.Y+row.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	hoverBlock(t, driver, "甲")
	band, ok := blockBand(driver, noteTextBounds(t, driver, "甲"))
	if !ok {
		t.Fatal("a pointer on the grip should wash the block it drags")
	}
	grip := noteControlBounds(t, driver, "块操作")
	// The hit target reaches past the painted box so a miss does not become a
	// dead drag; the painted handle and the wash must still stay apart.
	painted := gfx.Rect{
		X: grip.X + gripHitOutset, Y: grip.Y + gripHitOutset,
		Width: grip.Width - 2*gripHitOutset, Height: grip.Height - 2*gripHitOutset,
	}
	if band.X < painted.X+painted.Width {
		t.Fatalf("the band %v runs under the painted grip %v", band, painted)
	}
}

// TestNotesDividerFromMarks types "---" on an empty line: the marks are the
// command, so the block becomes a rule, the text keeps no dashes, a text line
// opens under it, and the next keystroke lands there.
func TestNotesDividerFromMarks(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("横线"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	typeDivider(t, driver)
	if err := driver.Type("下一段"); err != nil {
		t.Fatalf("typing under the rule: %v", err)
	}
	advance(t, driver)
	blocks := noteByTitle(t, fake, "横线").Blocks
	if len(blocks) != 2 || blocks[0].Kind != domain.NoteBlockDivider || blocks[0].Text != "" {
		t.Fatalf("blocks after --- = %+v", blocks)
	}
	if blocks[1].Kind != domain.NoteBlockText || blocks[1].Text != "下一段" {
		t.Fatalf("the text under the rule = %+v", blocks[1])
	}
}

// TestNotesDividerFromTheCommandMenu chooses 分隔线 in the "/" menu: the block it
// was opened on becomes a rule, and the note takes the keyboard back for the line
// under it.
func TestNotesDividerFromTheCommandMenu(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("斜线"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("/"); err != nil {
		t.Fatal(err)
	}
	if !painted(driver, "分隔线") {
		t.Fatal("the command menu should offer 分隔线")
	}
	click(t, driver, "分隔线")
	if err := driver.Type("下一段"); err != nil {
		t.Fatalf("typing after the command menu: %v", err)
	}
	advance(t, driver)
	blocks := noteByTitle(t, fake, "斜线").Blocks
	if len(blocks) != 2 || blocks[0].Kind != domain.NoteBlockDivider {
		t.Fatalf("blocks after the menu = %+v", blocks)
	}
	if blocks[1].Kind != domain.NoteBlockText || blocks[1].Text != "下一段" {
		t.Fatalf("the text under the rule = %+v", blocks[1])
	}
}

// TestNotesDividerInTheMiddleKeepsTheLineUnderIt: a rule made on an empty line
// between two lines takes that line's place. The line under it is the note's own,
// so no empty block follows the rule, and the next word goes to that line.
func TestNotesDividerInTheMiddleKeepsTheLineUnderIt(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("夹线"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("上"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := driver.Key(gfx.KeyEnter, 0); err != nil {
			t.Fatal(err)
		}
	}
	// The caret goes back to the empty block between 上 and the one below it.
	if err := driver.Key(gfx.KeyUp, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("/"); err != nil {
		t.Fatal(err)
	}
	if !painted(driver, "分隔线") {
		t.Fatal("the command menu should offer 分隔线")
	}
	click(t, driver, "分隔线")
	if err := driver.Type("下"); err != nil {
		t.Fatalf("typing under the rule: %v", err)
	}
	advance(t, driver)
	blocks := noteByTitle(t, fake, "夹线").Blocks
	if len(blocks) != 3 || blocks[1].Kind != domain.NoteBlockDivider || blocks[1].Text != "" {
		t.Fatalf("blocks around the rule = %+v", blocks)
	}
	if blocks[2].Kind != domain.NoteBlockText || blocks[2].Text != "下" {
		t.Fatalf("the word under the rule landed in %+v", blocks[2])
	}
}

// TestNotesDividerAfterALineKeepsTheNextLine: a rule put under a line of text
// leaves the line under it alone, so the note gains the rule and nothing else.
func TestNotesDividerAfterALineKeepsTheNextLine(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("分界"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("甲"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("乙"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	// The caret goes to the end of 甲, then the grip's menu inserts the rule
	// there: between the two lines.
	line := noteTextBounds(t, driver, "甲")
	if err := driver.Click(line.X+line.Width-1, line.Y+line.Height/2); err != nil {
		t.Fatal(err)
	}
	hoverBlock(t, driver, "甲")
	click(t, driver, "块操作")
	// The band carries its own 插入分隔线 button; the menu row that belongs to
	// this block is the one painted last.
	clickLast(t, driver, "插入分隔线")
	advance(t, driver)

	blocks := noteByTitle(t, fake, "分界").Blocks
	if len(blocks) != 3 {
		t.Fatalf("blocks = %+v, want 甲, the rule and 乙", blocks)
	}
	if blocks[0].Text != "甲" || blocks[1].Kind != domain.NoteBlockDivider ||
		blocks[1].Text != "" || blocks[2].Text != "乙" {
		t.Fatalf("blocks = %+v, want 甲, the rule and 乙", blocks)
	}
	if err := driver.Type("下"); err != nil {
		t.Fatalf("typing under the rule: %v", err)
	}
	advance(t, driver)
	blocks = noteByTitle(t, fake, "分界").Blocks
	if len(blocks) != 3 || blocks[2].Text != "下乙" {
		t.Fatalf("the word typed under the rule landed in %+v", blocks)
	}
}

// TestNotesBandInsertsADivider presses the band's 插入分隔线: it puts a rule at
// the caret and leaves a text line under it for the next word.
func TestNotesBandInsertsADivider(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("带线"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("上"); err != nil {
		t.Fatal(err)
	}
	if !hasControl(driver, "插入图片") {
		t.Fatal("the band should offer 插入图片")
	}
	click(t, driver, "插入分隔线")
	advance(t, driver)

	blocks := noteByTitle(t, fake, "带线").Blocks
	if len(blocks) != 3 || blocks[0].Text != "上" ||
		blocks[1].Kind != domain.NoteBlockDivider || blocks[1].Text != "" {
		t.Fatalf("blocks after the band's rule = %+v", blocks)
	}
	if blocks[2].Kind != domain.NoteBlockText {
		t.Fatalf("the rule should end with a text line under it: %+v", blocks)
	}
}

// TestNotesBandKeepsInsertCommandsAtNarrowWidth: the band drops the path and the
// kind keys when the window narrows; the insert commands and the two list keys
// stay available.
func TestNotesBandKeepsInsertCommandsAtNarrowWidth(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("窄窗"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if err := driver.Resize(689, 720); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"插入代码块", "插入图片", "插入分隔线", "无序列表", "有序列表"} {
		if !hasControl(driver, name) {
			t.Fatalf("the narrow band lost %q", name)
		}
	}
	for _, name := range []string{"正文", "标题 1", "标题 2", "标题 3"} {
		if hasControl(driver, name) {
			t.Fatalf("the band still shows the old block key %q", name)
		}
	}
}

// TestNotesDividerTakesTheCaretBelowIt: a rule holds no caret, so a press on it
// puts the caret at the start of the text line under it, and the next word goes
// there rather than into the rule's own line.
func TestNotesDividerTakesTheCaretBelowIt(t *testing.T) {
	driver, model, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("点击"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("上"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	typeDivider(t, driver)
	if err := driver.Type("下"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	// The rule is as wide as the body's text column, which is the body pane's
	// share of the width — read from the body itself, not from a painted word.
	pane := noteControlBounds(t, driver, "笔记正文")
	column, _ := model.bodyColumn(pane.Width)
	line, ok := dividerRule(driver, column)
	if !ok {
		t.Fatal("a divider should paint one hairline across the text column")
	}
	if err := driver.Click(line.X+40, line.Y+0.5); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("先"); err != nil {
		t.Fatalf("typing after a press on the rule: %v", err)
	}
	advance(t, driver)
	blocks := noteByTitle(t, fake, "点击").Blocks
	if len(blocks) != 3 || blocks[1].Kind != domain.NoteBlockDivider || blocks[1].Text != "" {
		t.Fatalf("blocks around the rule = %+v", blocks)
	}
	if blocks[2].Text != "先下" {
		t.Fatalf("the word typed after the press landed in %q", blocks[2].Text)
	}
}

// TestNotesBackspaceUnderADividerTakesTheRule: a rule holds no words, so a backspace
// at the start of the line under it cannot join the two — it takes the rule away
// instead, leaving the line and its words where they were, and undo brings it back.
func TestNotesBackspaceUnderADividerTakesTheRule(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("退格"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	typeDivider(t, driver)
	if err := driver.Type("保住了"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	text := noteTextBounds(t, driver, "保住了")
	if err := driver.Click(text.X+2, text.Y+text.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	blocks := noteByTitle(t, fake, "退格").Blocks
	if len(blocks) != 1 || blocks[0].Kind != domain.NoteBlockText || blocks[0].Text != "保住了" {
		t.Fatalf("blocks after the backspace = %+v", blocks)
	}

	// Undo puts the rule back under the same line.
	if err := driver.Chord(gfx.ModifierControl, "z"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	blocks = noteByTitle(t, fake, "退格").Blocks
	if len(blocks) != 2 || blocks[0].Kind != domain.NoteBlockDivider || blocks[1].Text != "保住了" {
		t.Fatalf("blocks after the undo = %+v", blocks)
	}

	// Take it away again: the caret comes back to the start of the line it was over,
	// so the next word lands before the words already there.
	text = noteTextBounds(t, driver, "保住了")
	if err := driver.Click(text.X+2, text.Y+text.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("前"); err != nil {
		t.Fatalf("typing after the backspace: %v", err)
	}
	advance(t, driver)
	blocks = noteByTitle(t, fake, "退格").Blocks
	if len(blocks) != 1 || blocks[0].Text != "前保住了" {
		t.Fatalf("the word typed after the backspace landed in %+v", blocks)
	}
}

// TestNotesBackspaceUnderAMiddleDivider: a rule between two lines goes the same way,
// and the two lines are left as neighbours.
func TestNotesBackspaceUnderAMiddleDivider(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("夹住"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("上"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("下"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	// The rule is put after 上, so it lands between the two lines and the caret comes
	// to rest at the start of 下.
	line := noteTextBounds(t, driver, "上")
	if err := driver.Click(line.X+line.Width-1, line.Y+line.Height/2); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "插入分隔线")
	advance(t, driver)
	blocks := noteByTitle(t, fake, "夹住").Blocks
	if len(blocks) != 3 || blocks[1].Kind != domain.NoteBlockDivider {
		t.Fatalf("blocks before the backspace = %+v", blocks)
	}

	if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	blocks = noteByTitle(t, fake, "夹住").Blocks
	if len(blocks) != 2 || blocks[0].Text != "上" || blocks[1].Text != "下" {
		t.Fatalf("blocks after the backspace = %+v", blocks)
	}
}

// TestNotesWheelScrollsAwayFromTheCaret: the wheel moves the note, and the caret
// — which did not move — must not pull the view back to itself. The caret sits on
// the first line, so a scroll down is away from it.
func TestNotesWheelScrollsAwayFromTheCaret(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	writeLongNote(t, driver, "滚轮", 40)

	first := noteTextBounds(t, driver, "第1行")
	if err := driver.Click(first.X+20, first.Y+first.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	line := noteTextBounds(t, driver, "第10行")
	if err := driver.Scroll(gfx.ScrollEvent{
		X: line.X + 40, Y: line.Y + line.Height/2, DeltaY: 160,
	}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if after := noteTextBounds(t, driver, "第10行"); after.Y >= line.Y-100 {
		t.Fatalf("the wheel did not move the note: 第10行 at y=%v, then y=%v", line.Y, after.Y)
	}
}

// TestNotesBodyShowsAScrollbar: a note taller than its pane has the scroll area's
// bar, named for the note, instead of scrolling with nothing to show for it.
func TestNotesBodyShowsAScrollbar(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	writeLongNote(t, driver, "滚动条", 40)

	first := noteTextBounds(t, driver, "第1行")
	if err := driver.Move(first.X+40, first.Y+first.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !hasControl(driver, "笔记滚动条") {
		t.Fatalf("the note has no scrollbar over its long body")
	}
}

// TestNotesBlockGripMenuTakesTheArrows opens the grip's menu from a focused
// body and picks a command with the keyboard: the menu's keys must not reach
// the note's text.
func TestNotesBlockGripMenuTakesTheArrows(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("按键"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("一段"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	hoverBlock(t, driver, "一段")
	click(t, driver, "块操作")
	if !shows(driver, "转为标题 2") {
		t.Fatal("the grip's menu did not open")
	}
	for range 3 {
		if err := driver.Key(gfx.KeyDown, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "按键")
	if len(note.Blocks) != 1 || note.Blocks[0].Kind != domain.NoteBlockHeading || note.Blocks[0].Level != 2 {
		t.Fatalf("blocks after the keys = %+v", note.Blocks)
	}
}

// TestNotesBlockGripMenuClosesOnEscape: Escape closes the grip's menu and the
// note takes the keyboard back, so the next keystroke is text again.
func TestNotesBlockGripMenuClosesOnEscape(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("撤退"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("一"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	hoverBlock(t, driver, "一")
	click(t, driver, "块操作")
	if !shows(driver, "转为标题 2") {
		t.Fatal("the grip's menu did not open")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if shows(driver, "转为标题 2") {
		t.Fatal("Escape should close the grip's menu")
	}
	if err := driver.Type("二"); err != nil {
		t.Fatalf("typing after the menu closed: %v", err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "撤退")
	if len(note.Blocks) != 1 || note.Blocks[0].Text != "一二" {
		t.Fatalf("blocks after Escape = %+v", note.Blocks)
	}
}

// TestNotesBlockGripMenuKeepsTheKeyboard chooses a command from the grip's menu
// and then types: the keyboard belongs to the note again, not to the menu's
// rows that just went away.
func TestNotesBlockGripMenuKeepsTheKeyboard(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("键盘"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("一段"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	hoverBlock(t, driver, "一段")
	click(t, driver, "块操作")
	click(t, driver, "转为标题 2")
	advance(t, driver)

	if err := driver.Type("续写"); err != nil {
		t.Fatalf("typing after the block command: %v", err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "键盘")
	if len(note.Blocks) == 0 || !strings.Contains(note.Blocks[0].Text, "续写") {
		t.Fatalf("blocks after the command = %+v", note.Blocks)
	}
	if note.Blocks[0].Kind != domain.NoteBlockHeading || note.Blocks[0].Level != 2 {
		t.Fatalf("block = %+v", note.Blocks[0])
	}
}

// TestNotesBlockGripDragReorders drags the grip of the first block under the
// second one.
func TestNotesBlockGripDragReorders(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("drag"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("甲"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("乙"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	hoverBlock(t, driver, "甲")
	var grip gfx.Rect
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "块操作" {
			grip = hit.Bounds
		}
	}
	if grip.Width == 0 {
		t.Fatal("the block grip was not painted")
	}
	second := noteTextBounds(t, driver, "乙")
	if err := driver.Press(grip.X+grip.Width/2, grip.Y+grip.Height/2, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(second.X+40, second.Y+second.Height-3); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(second.X+40, second.Y+second.Height-3); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(second.X+40, second.Y+second.Height-3, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	note := noteByTitle(t, fake, "drag")
	if len(note.Blocks) != 2 || note.Blocks[0].Text != "乙" || note.Blocks[1].Text != "甲" {
		t.Fatalf("blocks after drag = %+v", note.Blocks)
	}
}

// TestNotesBlockShortcuts is the chord the block menus print on their rows: the
// block the caret is in becomes the kind the row promises, without touching the
// menu. The rows and the shortcut read the same table, so they cannot disagree.
func TestNotesBlockShortcuts(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	// The new note's band takes the keyboard; the body is the control the block
	// commands act on, so the caret goes there first.
	click(t, driver, "笔记正文")
	if err := driver.Type("第一行"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	// A chord with Control is a raw key: it reaches the page's Shortcut and there is
	// no terminal to type into, which the driver reports as ErrNoTerminal.
	if err := driver.Chord(ui.Primary|ui.Alt, "2"); err != nil && !errors.Is(err, app.ErrNoTerminal) {
		t.Fatal(err)
	}
	advance(t, driver)

	nodes, err := fake.NoteTree(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	noteID := ""
	for _, node := range nodes {
		if node.Kind == domain.NoteKindNote {
			noteID = node.ID
		}
	}
	if noteID == "" {
		t.Fatalf("the tree holds no note: %+v", nodes)
	}
	note, err := fake.Note(context.Background(), noteID)
	if err != nil {
		t.Fatal(err)
	}
	if len(note.Blocks) != 1 {
		t.Fatalf("the note holds %+v", note.Blocks)
	}
	if block := note.Blocks[0]; block.Kind != domain.NoteBlockHeading || block.Level != 2 {
		t.Fatalf("the block is %+v, want a level-2 heading", block)
	}
}

// TestNotesPastesMultipleLinesAtABlockBoundary drives a two-line paste at the
// end of the first block: the page has to add exactly the block the pasted
// second line needs and keep the block under it.
func TestNotesPastesMultipleLinesAtABlockBoundary(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("粘贴"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("a"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("b"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	bounds := noteTextBounds(t, driver, "a")
	if err := driver.Click(bounds.X+bounds.Width-1, bounds.Y+bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	driver.SetClipboard("x\ny")
	if handled, err := driver.ShortcutChord(ui.Primary, 'v'); err != nil || !handled {
		t.Fatalf("paste: handled=%v err=%v", handled, err)
	}
	advance(t, driver)

	note := noteByTitle(t, fake, "粘贴")
	if len(note.Blocks) != 3 {
		t.Fatalf("blocks = %+v, want the pasted second line to add one", note.Blocks)
	}
	for index, want := range []string{"ax", "y", "b"} {
		if note.Blocks[index].Text != want {
			t.Fatalf("block %d = %q, want %q: %+v", index, note.Blocks[index].Text, want, note.Blocks)
		}
	}
}

// menuEntry is one of the two places a block kind can still be chosen: the
// grip's menu and the "/" menu. Each keeps its own commands; the menuEntry is one
// of the entries of TestNotesBlockMenusAgree.
type menuEntry struct {
	name string
	// run performs the conversion and returns the note's title.
	run func(t *testing.T, driver *app.Driver, fake *fakeRepository) string
	// extra is the behavior only this entry owns, such as the band's selected
	// fill or the keyboard coming back to the note.
	extra func(t *testing.T, driver *app.Driver, fake *fakeRepository)
}

// TestNotesBlockMenusAgree drives the grip's menu and the "/" menu through the
// same kind change; one shared check is the behavior assertion both entries have
// to satisfy.
func TestNotesBlockMenusAgree(t *testing.T) {
	entries := []menuEntry{
		{
			name: "grip",
			run: func(t *testing.T, driver *app.Driver, fake *fakeRepository) string {
				createNote(t, driver)
				if err := driver.Type("grip"); err != nil {
					t.Fatal(err)
				}
				click(t, driver, "笔记正文")
				if err := driver.Type("小节"); err != nil {
					t.Fatal(err)
				}
				advance(t, driver)
				hoverBlock(t, driver, "小节")
				click(t, driver, "块操作")
				click(t, driver, "转为标题 2")
				advance(t, driver)
				return "grip"
			},
		},
		{
			name: "slash",
			run: func(t *testing.T, driver *app.Driver, fake *fakeRepository) string {
				createNote(t, driver)
				if err := driver.Type("斜杠"); err != nil {
					t.Fatal(err)
				}
				click(t, driver, "笔记正文")
				if err := driver.Type("/"); err != nil {
					t.Fatal(err)
				}
				for range 2 {
					if err := driver.Key(gfx.KeyDown, 0); err != nil {
						t.Fatal(err)
					}
				}
				if err := driver.Key(gfx.KeyEnter, 0); err != nil {
					t.Fatal(err)
				}
				if err := driver.Type("小节"); err != nil {
					t.Fatal(err)
				}
				advance(t, driver)
				return "斜杠"
			},
		},
	}
	for _, entry := range entries {
		t.Run(entry.name, func(t *testing.T) {
			driver, _, fake := newNotesPage(t)
			title := entry.run(t, driver, fake)
			note := noteByTitle(t, fake, title)
			if len(note.Blocks) != 1 || note.Blocks[0].Kind != domain.NoteBlockHeading ||
				note.Blocks[0].Level != 2 || note.Blocks[0].Text != "小节" {
				t.Fatalf("%s converted the block to %+v", entry.name, note.Blocks)
			}
			if entry.extra != nil {
				entry.extra(t, driver, fake)
			}
		})
	}
}

// TestNotesBandShowsBlockKeysWhenWide: the 正文 key and the heading dropdown
// return with the path when the band has room, and act on the caret's block.
func TestNotesBandShowsBlockKeysWhenWide(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("带键"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if !hasControl(driver, "标题") || !hasControl(driver, "正文") {
		t.Fatal("the wide band should paint the block type keys")
	}
	click(t, driver, "标题")
	advance(t, driver)
	if !hasControl(driver, "标题 4") {
		t.Fatal("the heading dropdown should offer all five levels")
	}
	click(t, driver, "标题 2")
	advance(t, driver)
	note := noteByTitle(t, fake, "带键")
	if len(note.Blocks) != 1 || note.Blocks[0].Kind != domain.NoteBlockHeading || note.Blocks[0].Level != 2 {
		t.Fatalf("band key made %+v", note.Blocks)
	}
	if err := driver.Resize(689, 720); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if hasControl(driver, "标题") || hasControl(driver, "正文") {
		t.Fatal("the narrow band should hide the block type keys")
	}
}
