package notes

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"transactions/internal/domain"
	"transactions/internal/pages/pagetest"
)

func dragTestNote(t *testing.T, lines ...string) (*app.Driver, *Model) {
	t.Helper()
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("拖动笔记"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	for index, line := range lines {
		if index > 0 {
			if err := driver.Key(gfx.KeyEnter, 0); err != nil {
				t.Fatal(err)
			}
		}
		if err := driver.Type(line); err != nil {
			t.Fatal(err)
		}
	}
	advance(t, driver)
	return driver, model
}

func dragTestGrip(t *testing.T, driver *app.Driver, text string) gfx.Rect {
	t.Helper()
	hoverBlock(t, driver, text)
	return noteControlBounds(t, driver, "块操作")
}

func dragTestPress(t *testing.T, driver *app.Driver, grip gfx.Rect) {
	t.Helper()
	if err := driver.Press(grip.X+grip.Width/2, grip.Y+grip.Height/2, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
}

func dragTestLineCount(driver *app.Driver, value string) int {
	count := 0
	for _, label := range driver.Snapshot().Labels {
		if label.Value == value {
			count++
		}
	}
	return count
}

func dragTestHasRect(driver *app.Driver, bounds gfx.Rect, color gfx.Color) bool {
	for _, primitive := range driver.Snapshot().Primitives {
		if primitive.Kind == app.RectanglePrimitive && primitive.Bounds == bounds && primitive.Color == color {
			return true
		}
	}
	return false
}

func dragTestHasPrimaryLine(driver *app.Driver, model *Model) bool {
	for _, primitive := range driver.Snapshot().Primitives {
		if primitive.Kind != app.RectanglePrimitive || primitive.Bounds.Height != 2 {
			continue
		}
		if primitive.Color == model.theme.Primary &&
			primitive.Bounds.X == model.bodyLayout.column &&
			primitive.Bounds.Width == model.bodyLayout.width {
			return true
		}
	}
	return false
}

// TestBlockDragShowsPreviewAndDropLine drags one block to a valid slot with a
// single pointer move: the source stays in place dimmed, a same-width excerpt
// follows the pointer, a primary line marks the insertion boundary and the
// pointer grabs. Release puts the block there and briefly washes its new row.
func TestBlockDragShowsPreviewAndDropLine(t *testing.T) {
	driver, model := dragTestNote(t, "甲", "乙", "丙")
	grip := dragTestGrip(t, driver, "甲")
	if grip.Width != gripSize+2*gripHitOutset || grip.Height != gripSize+2*gripHitOutset {
		t.Fatalf("grip hit target = %v, want %v around the painted handle", grip, gripSize+2*gripHitOutset)
	}
	dragTestPress(t, driver, grip)
	third := noteTextBounds(t, driver, "丙")
	x, y := third.X+40, third.Y+2
	if err := driver.Move(x, y); err != nil {
		t.Fatal(err)
	}
	if !model.blockDrag.Dragging() || model.dragBlock != 0 || model.dropSlot != 2 {
		t.Fatalf("after one move: dragging=%v source=%d slot=%d, want source 0 at slot 2", model.blockDrag.Dragging(), model.dragBlock, model.dropSlot)
	}
	if cursor := driver.Snapshot().Cursor; cursor != app.CursorGrabbing {
		t.Fatalf("cursor during a valid drag = %v, want grabbing", cursor)
	}
	preview, ok := model.blockDragPreviewRect(model.bodyPane, model.bodyLayout.column, model.bodyLayout.width)
	if !ok {
		t.Fatal("the drag has no preview rectangle")
	}
	if preview.Width != model.bodyLayout.width+2*dragPreviewPad {
		t.Fatalf("preview width = %.1f, want the text column plus the 8px surface: %.1f", preview.Width, model.bodyLayout.width+2*dragPreviewPad)
	}
	if preview.Height > dragPreviewMaxHeight {
		t.Fatalf("preview height = %.1f, above the %.0fpx cap", preview.Height, dragPreviewMaxHeight)
	}
	if !dragTestHasRect(driver, preview, model.theme.Popover) {
		t.Fatal("no preview surface was painted at the computed rectangle")
	}
	if count := dragTestLineCount(driver, "甲"); count < 2 {
		t.Fatalf("painted 甲 %d times, want the source and its preview", count)
	}
	band, ok := model.blockBand(0, model.bodyLayout.column, bodyOffset(model.bodyPane), model.bodyLayout.width)
	if !ok || !dragTestHasRect(driver, band, model.theme.Background.WithAlpha(0.64)) {
		t.Fatal("the source block was not dimmed in place")
	}
	if !dragTestHasPrimaryLine(driver, model) {
		t.Fatal("the valid drop slot has no 2px primary insertion line")
	}

	if err := driver.Release(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.dragBlock != -1 || model.dropSlot != -1 || model.blockDrag.Dragging() {
		t.Fatal("the drag did not clear after release")
	}
	if got := []string{model.draft.blocks()[0].Text, model.draft.blocks()[1].Text, model.draft.blocks()[2].Text}; got[0] != "乙" || got[1] != "甲" || got[2] != "丙" {
		t.Fatalf("blocks after one-move drop = %v, want [乙 甲 丙]", got)
	}
	if model.flashBlock != 1 {
		t.Fatalf("flash block = %d, want the moved block's new index 1", model.flashBlock)
	}
	if _, ok := blockBand(driver, noteTextBounds(t, driver, "甲")); !ok {
		t.Fatal("the moved block was not washed after landing")
	}
	pagetest.Advance(t, driver, blockFlashDuration+100*time.Millisecond)
	if model.flashBlock != -1 {
		t.Fatal("the landing wash did not expire")
	}
}

// TestBlockDragInvalidAndEscapeCancel covers the three ways a drag becomes a
// no-op: back at its own slot it shows a not-allowed cursor without a primary
// line, Escape removes the preview immediately, and leaving the body before
// release also cancels without moving anything.
func TestBlockDragInvalidAndEscapeCancel(t *testing.T) {
	driver, model := dragTestNote(t, "甲", "乙")
	grip := dragTestGrip(t, driver, "甲")
	dragTestPress(t, driver, grip)
	first := noteTextBounds(t, driver, "甲")
	x, y := first.X+first.Width/2, first.Y+first.Height/2
	if err := driver.Move(x, y); err != nil {
		t.Fatal(err)
	}
	if !model.blockDrag.Dragging() || model.dropSlot != -1 {
		t.Fatalf("dropping back on the source: dragging=%v slot=%d", model.blockDrag.Dragging(), model.dropSlot)
	}
	if cursor := driver.Snapshot().Cursor; cursor != app.CursorNotAllowed {
		t.Fatalf("cursor over the source slot = %v, want not-allowed", cursor)
	}
	if dragTestHasPrimaryLine(driver, model) {
		t.Fatal("an invalid drop still paints the primary insertion line")
	}
	if err := driver.Release(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if model.draft.blocks()[0].Text != "甲" || model.draft.blocks()[1].Text != "乙" {
		t.Fatal("dropping at the source slot changed the order")
	}

	// A valid move, then Escape: the draft must stay as it was.
	grip = dragTestGrip(t, driver, "甲")
	dragTestPress(t, driver, grip)
	second := noteTextBounds(t, driver, "乙")
	x, y = second.X+40, second.Y+second.Height-3
	if err := driver.Move(x, y); err != nil {
		t.Fatal(err)
	}
	if model.dropSlot != 2 {
		t.Fatalf("the drag above 乙 is at slot %d, want 2", model.dropSlot)
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.dragBlock != -1 || model.dropSlot != -1 || dragTestLineCount(driver, "甲") != 1 {
		t.Fatal("Escape left a drag preview or source fade behind")
	}
	if err := driver.Release(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if model.draft.blocks()[0].Text != "甲" || model.draft.blocks()[1].Text != "乙" {
		t.Fatal("Escape changed the order")
	}

	grip = dragTestGrip(t, driver, "甲")
	dragTestPress(t, driver, grip)
	viewport := model.blockDragViewportFor(model.bodyPane)
	x, y = viewport.X+viewport.Width+4, second.Y+second.Height/2
	if err := driver.Move(x, y); err != nil {
		t.Fatal(err)
	}
	if model.dropSlot != -1 || driver.Snapshot().Cursor != app.CursorNotAllowed {
		t.Fatalf("drag outside the body: slot=%d cursor=%v, want invalid and not-allowed", model.dropSlot, driver.Snapshot().Cursor)
	}
	if err := driver.Release(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if model.dragBlock != -1 || model.draft.blocks()[0].Text != "甲" || model.draft.blocks()[1].Text != "乙" {
		t.Fatal("releasing outside the body changed the order or kept drag state")
	}
}

// TestBlockDragDropsIntoEmptyBodySpace shows every point of the visible body
// is a target, not just the text column or a block's own rectangle.
func TestBlockDragDropsIntoEmptyBodySpace(t *testing.T) {
	driver, model := dragTestNote(t, "甲", "乙")
	grip := dragTestGrip(t, driver, "甲")
	dragTestPress(t, driver, grip)
	viewport := model.blockDragViewportFor(model.bodyPane)
	y := bodyOffset(model.bodyPane) + model.bodyLayout.height + 20
	if y >= viewport.Y+viewport.Height-dragScrollZone {
		t.Fatalf("test point y=%.1f falls in the autoscroll edge zone (bottom %.1f)", y, viewport.Y+viewport.Height-dragScrollZone)
	}
	x := viewport.X + 4
	if err := driver.Move(x, y); err != nil {
		t.Fatal(err)
	}
	if model.dropSlot != 2 {
		t.Fatalf("empty body space maps to slot %d, want 2 after the last block", model.dropSlot)
	}
	if err := driver.Release(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if model.draft.blocks()[0].Text != "乙" || model.draft.blocks()[1].Text != "甲" {
		t.Fatal("dropping into the empty body space did not move the block after the last one")
	}
}

// TestBlockDragAutoScrollsAtTheBodyEdge: holding a drag inside the bottom edge
// zone scrolls a long note while the gesture is still active.
func TestBlockDragAutoScrollsAtTheBodyEdge(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	writeLongNote(t, driver, "长笔记", 40)
	grip := dragTestGrip(t, driver, "第1行")
	dragTestPress(t, driver, grip)
	viewport := model.blockDragViewportFor(model.bodyPane)
	x, y := viewport.X+viewport.Width/2, viewport.Y+viewport.Height-12
	if err := driver.Move(x, y); err != nil {
		t.Fatal(err)
	}
	before := model.scroll
	if !model.blockDrag.Dragging() || before != 0 {
		t.Fatalf("drag before autoscroll: dragging=%v scroll=%.1f", model.blockDrag.Dragging(), before)
	}
	pagetest.Advance(t, driver, 220*time.Millisecond)
	if model.scroll <= before {
		t.Fatalf("holding the drag in the edge zone did not scroll: %.1f -> %.1f", before, model.scroll)
	}
	if !model.blockDrag.Dragging() {
		t.Fatal("autoscroll ended the drag")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
}

// TestBlockMenuMovesAndUndo adds the keyboard alternative to the grip menu.
// The first block cannot move up, the last cannot move down, and a move is one
// undo step.
func TestBlockMenuMovesAndUndo(t *testing.T) {
	driver, model := dragTestNote(t, "甲", "乙", "丙")
	hoverBlock(t, driver, "甲")
	click(t, driver, "块操作")
	if !hasControl(driver, "下移一块") || !hasControl(driver, "上移一块") {
		t.Fatal("the grip's menu has no move entries")
	}
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "上移一块" && !hit.Disabled {
			t.Fatal("the first block's 上移一块 should be disabled")
		}
	}
	click(t, driver, "下移一块")
	advance(t, driver)
	if model.draft.blocks()[0].Text != "乙" || model.draft.blocks()[1].Text != "甲" || model.draft.blocks()[2].Text != "丙" {
		t.Fatalf("after 下移一块 the blocks are %q %q %q", model.draft.blocks()[0].Text, model.draft.blocks()[1].Text, model.draft.blocks()[2].Text)
	}
	model.undo()
	if model.draft.blocks()[0].Text != "甲" || model.draft.blocks()[1].Text != "乙" {
		t.Fatal("one undo did not put the moved block back")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	hoverBlock(t, driver, "乙")
	click(t, driver, "块操作")
	click(t, driver, "上移一块")
	advance(t, driver)
	if model.draft.blocks()[0].Text != "乙" || model.draft.blocks()[1].Text != "甲" {
		t.Fatal("上移一块 did not put 乙 at the top")
	}
}

// TestBlockDragPreviewCoversEveryBlockKind drives the floating excerpt for
// text, headings, both lists, code, an image placeholder and a divider, so no
// kind falls through the preview painter.
func TestBlockDragPreviewCoversEveryBlockKind(t *testing.T) {
	cases := []struct {
		name  string
		block domain.NoteBlock
	}{
		{"text", domain.NoteBlock{Kind: domain.NoteBlockText, Text: "一段正文"}},
		{"heading", domain.NoteBlock{Kind: domain.NoteBlockHeading, Level: 2, Text: "标题"}},
		{"bullet", domain.NoteBlock{Kind: domain.NoteBlockBullet, Text: "无序项"}},
		{"ordered", domain.NoteBlock{Kind: domain.NoteBlockOrdered, Text: "有序项"}},
		{"code", domain.NoteBlock{Kind: domain.NoteBlockCode, Language: domain.NoteLanguageGo, Text: "package main\n\nfunc main() {\n\nprintln(1)\n}"}},
		{"image", domain.NoteBlock{Kind: domain.NoteBlockImage, ImagePath: "missing.png", ImageWidth: 200, ImageHeight: 100, ImageScale: 0.2}},
		{"divider", domain.NoteBlock{Kind: domain.NoteBlockDivider}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			driver, model := outlineTestPage(t, 1200, 800, []domain.NoteBlock{
				test.block,
				{Kind: domain.NoteBlockText, Text: "终点"},
			})
			model.hoverBlock = 0
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			grip := noteControlBounds(t, driver, "块操作")
			dragTestPress(t, driver, grip)
			end := noteTextBounds(t, driver, "终点")
			x, y := end.X+end.Width/2, end.Y+end.Height-2
			if err := driver.Move(x, y); err != nil {
				t.Fatal(err)
			}
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
			if model.dropSlot != 2 {
				t.Fatalf("drop slot = %d, want the slot after 终点", model.dropSlot)
			}
			preview, ok := model.blockDragPreviewRect(model.bodyPane, model.bodyLayout.column, model.bodyLayout.width)
			if !ok || preview.Height <= 2*dragPreviewPad || preview.Height > dragPreviewMaxHeight {
				t.Fatalf("preview = %v (ok %v), want a surface capped at %.0f px", preview, ok, dragPreviewMaxHeight)
			}
			if test.name == "code" && preview.Height != dragPreviewMaxHeight {
				t.Fatalf("a tall code block preview = %.1f high, want the %.0fpx cap", preview.Height, dragPreviewMaxHeight)
			}
			if !dragTestHasRect(driver, preview, model.theme.Popover) {
				t.Fatalf("%s preview has no painted surface", test.name)
			}
			if err := driver.Release(x, y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestCodeBlockMenuHasTheMoveRows keeps the keyboard alternative available on
// code blocks too, whose grip menu has its own language/format/copy entries.
func TestCodeBlockMenuHasTheMoveRows(t *testing.T) {
	driver, model := outlineTestPage(t, 1200, 800, []domain.NoteBlock{
		{Kind: domain.NoteBlockCode, Language: domain.NoteLanguageGo, Text: "package main"},
		{Kind: domain.NoteBlockText, Text: "终点"},
	})
	model.hoverBlock = 0
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "块操作")
	if !hasControl(driver, "下移一块") || !hasControl(driver, "上移一块") {
		t.Fatal("the code block's grip menu has no move rows")
	}
	click(t, driver, "下移一块")
	advance(t, driver)
	if model.draft.blocks()[0].Kind != domain.NoteBlockText || model.draft.blocks()[1].Kind != domain.NoteBlockCode {
		t.Fatal("下移一块 did not move the code block below 终点")
	}
}
