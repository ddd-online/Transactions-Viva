package notes

import (
	"math"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/typography"
	"transactions/internal/domain"
)

// typeMark types a list's opening mark one key at a time, the way a person
// types it: the space is its own event, which is what turns the mark into a
// list.
func typeMark(t *testing.T, driver *app.Driver, mark string) {
	t.Helper()
	for _, r := range mark {
		if err := driver.Type(string(r)); err != nil {
			t.Fatal(err)
		}
	}
}

// listDots finds the bullet discs the body painted: filled rounded rectangles
// exactly one dot wide, which no other part of the page draws.
func listDots(driver *app.Driver) []gfx.Rect {
	var dots []gfx.Rect
	for _, primitive := range driver.Snapshot().Primitives {
		if primitive.Kind != app.RectanglePrimitive || primitive.Radius != listDotSize/2 ||
			primitive.Bounds.Width != listDotSize || primitive.Bounds.Height != listDotSize {
			continue
		}
		dots = append(dots, primitive.Bounds)
	}
	return dots
}

// TestNotesListTypingAndEnter: "- " on an empty prose line becomes an unordered
// item without keeping the mark, and Enter continues the list at the same level.
func TestNotesListTypingAndEnter(t *testing.T) {
	driver, model, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("列表"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "笔记正文")
	typeMark(t, driver, "- ")
	block := model.caretBlock()
	if block != 0 || model.draft.document.blocks[0].Kind != domain.NoteBlockBullet ||
		model.draft.document.blocks[0].Text != "" {
		t.Fatalf("after - space = %+v", model.draft.document.blocks)
	}
	if err := driver.Type("第一项"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("第二项"); err != nil {
		t.Fatal(err)
	}
	// The painted item is also where a press lands: clicking its text puts the
	// caret there, not a marker's width to the left.
	bounds := noteTextBounds(t, driver, "第二项")
	if err := driver.Click(bounds.X+bounds.Width-1, bounds.Y+bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("补"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "列表")
	if len(note.Blocks) != 2 ||
		note.Blocks[0].Kind != domain.NoteBlockBullet || note.Blocks[0].Text != "第一项" ||
		note.Blocks[1].Kind != domain.NoteBlockBullet || note.Blocks[1].Text != "第二项补" {
		t.Fatalf("blocks = %+v", note.Blocks)
	}
	if got := footerReading(t, driver, "字符数"); got != "7" {
		t.Fatalf("字符数 = %s, want 7 (the markers do not count)", got)
	}
	bullets := listDots(driver)
	if len(bullets) != 2 {
		t.Fatalf("painted %d bullets, want 2", len(bullets))
	}
}

// TestNotesOrderedNumbers: ordered items count from 1, and code or a picture
// between two items does not restart the count.
func TestNotesOrderedNumbers(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	model.draft.document.load([]domain.NoteBlock{
		{Kind: domain.NoteBlockOrdered, Text: "甲"},
		{Kind: domain.NoteBlockCode, Text: "x = 1"},
		{Kind: domain.NoteBlockImage, ImagePath: "notes/x/a.png", ImageWidth: 40, ImageHeight: 40,
			ImageScale: domain.NoteImageMinScale},
		{Kind: domain.NoteBlockOrdered, Text: "乙"},
	})
	model.bodyLayout = bodyLayout{}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	numbers := map[string]int{}
	for _, label := range driver.Snapshot().Labels {
		numbers[label.Value]++
	}
	if numbers["1."] != 1 || numbers["2."] != 1 {
		t.Fatalf("painted numbers = %v, want one 1. and one 2.", numbers)
	}
}

// TestNotesNestedNumbersRestart: each parent item starts its children again at 1.
func TestNotesNestedNumbersRestart(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	model.draft.document.load([]domain.NoteBlock{
		{Kind: domain.NoteBlockOrdered, Text: "父一"},
		{Kind: domain.NoteBlockOrdered, Depth: 1, Text: "子一"},
		{Kind: domain.NoteBlockOrdered, Depth: 1, Text: "子二"},
		{Kind: domain.NoteBlockOrdered, Text: "父二"},
		{Kind: domain.NoteBlockOrdered, Depth: 1, Text: "子三"},
	})
	model.bodyLayout = bodyLayout{}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	numbers := map[string]int{}
	for _, label := range driver.Snapshot().Labels {
		numbers[label.Value]++
	}
	if numbers["1."] != 3 || numbers["2."] != 2 {
		t.Fatalf("painted numbers = %v, want three 1. and two 2.", numbers)
	}
}

// TestNotesListEmptyEnterLeavesTheList: an empty item steps out one level, and a
// top-level empty item turns back into prose.
func TestNotesListEmptyEnterLeavesTheList(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	click(t, driver, "笔记正文")
	typeMark(t, driver, "- 父")
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	// The caret is in the new, empty item at the top level.
	if block := model.draft.document.blocks[1]; block.Kind != domain.NoteBlockBullet || block.Depth != 0 {
		t.Fatalf("second item = %+v", block)
	}
	if err := driver.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if block := model.draft.document.blocks[1]; block.Depth != 1 {
		t.Fatalf("Tab did not indent the item: %+v", block)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if block := model.draft.document.blocks[1]; block.Kind != domain.NoteBlockBullet || block.Depth != 0 {
		t.Fatalf("empty nested item should step out to the top level: %+v", block)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if blocks := model.draft.document.blocks; len(blocks) != 2 || blocks[1].Kind != domain.NoteBlockText {
		t.Fatalf("empty top-level item should become prose: %+v", blocks)
	}
}

// TestNotesListBackspace: at the start of an item, Backspace steps out one level,
// then turns a top-level item into prose, and only then merges as prose does.
func TestNotesListBackspace(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	click(t, driver, "笔记正文")
	typeMark(t, driver, "- 甲")
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("乙"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if block := model.draft.document.blocks[1]; block.Depth != 1 {
		t.Fatalf("item did not indent: %+v", block)
	}
	if err := driver.Key(gfx.KeyHome, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	if block := model.draft.document.blocks[1]; block.Kind != domain.NoteBlockBullet || block.Depth != 0 {
		t.Fatalf("first backspace should step out: %+v", block)
	}
	if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	if block := model.draft.document.blocks[1]; block.Kind != domain.NoteBlockText || block.Text != "乙" {
		t.Fatalf("second backspace should turn the item into prose: %+v", block)
	}
	if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	blocks := model.draft.document.blocks
	if len(blocks) != 1 || blocks[0].Kind != domain.NoteBlockBullet || blocks[0].Text != "甲乙" {
		t.Fatalf("third backspace should merge into the item above: %+v", blocks)
	}
}

// TestNotesListTabIndents: Tab and Shift+Tab move an item through the three
// levels and stop at the ends, and the marker moves right with the text.
func TestNotesListTabIndents(t *testing.T) {
	driver, model, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("缩进"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "笔记正文")
	typeMark(t, driver, "- 项")
	depth := func() int { return model.draft.document.blocks[0].Depth }
	markerX := func() float32 {
		if dots := listDots(driver); len(dots) == 1 {
			return dots[0].X
		}
		t.Fatal("no bullet painted")
		return 0
	}
	topX := markerX()
	textX := func() float32 { return noteTextBounds(t, driver, "项").X }
	topTextX := textX()
	if err := driver.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if depth() != 1 {
		t.Fatalf("depth after Tab = %d, want 1", depth())
	}
	if got := textX() - topTextX; got != listIndentStep {
		t.Fatalf("one level moved the text %.1f, want %.1f", got, listIndentStep)
	}
	if err := driver.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if depth() != 2 {
		t.Fatalf("depth after second Tab = %d, want 2", depth())
	}
	if got := textX() - topTextX; got != 2*listIndentStep {
		t.Fatalf("two levels moved the text %.1f, want %.1f", got, 2*listIndentStep)
	}
	if markerX() <= topX {
		t.Fatalf("the marker did not move right with the level: %.1f -> %.1f", topX, markerX())
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "缩进")
	if len(note.Blocks) != 1 || note.Blocks[0].Depth != 2 {
		t.Fatalf("saved indent = %+v", note.Blocks)
	}
	if err := driver.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if depth() != 2 {
		t.Fatalf("depth should stop at %d: %d", domain.NoteListMaxDepth, depth())
	}
	for want := 1; want >= 0; want-- {
		if err := driver.Key(gfx.KeyTab, gfx.ModifierShift); err != nil {
			t.Fatal(err)
		}
		if depth() != want {
			t.Fatalf("depth after Shift+Tab = %d, want %d", depth(), want)
		}
	}
	if err := driver.Key(gfx.KeyTab, gfx.ModifierShift); err != nil {
		t.Fatal(err)
	}
	if depth() != 0 {
		t.Fatalf("depth should stop at 0: %d", depth())
	}
}

// TestNotesListMenusAndChords: both menus offer the two kinds, and the page's
// chords convert the caret's block.
func TestNotesListMenusAndChords(t *testing.T) {
	driver, model, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("菜单"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("/"); err != nil {
		t.Fatal(err)
	}
	if !painted(driver, "无序列表") || !painted(driver, "有序列表") {
		t.Fatal("the / menu should offer both list kinds")
	}
	clickLast(t, driver, "无序列表")
	if blocks := model.draft.document.blocks; blocks[0].Kind != domain.NoteBlockBullet {
		t.Fatalf("slash 无序列表 = %+v", blocks)
	}
	if err := driver.Type("项"); err != nil {
		t.Fatal(err)
	}
	hoverBlock(t, driver, "项")
	click(t, driver, "块操作")
	clickLast(t, driver, "转为有序列表")
	if blocks := model.draft.document.blocks; blocks[0].Kind != domain.NoteBlockOrdered {
		t.Fatalf("grip 转为有序列表 = %+v", blocks)
	}
	if handled, err := driver.ShortcutChord(ui.Primary|gfx.ModifierAlt, 'l'); err != nil || !handled {
		t.Fatalf("Ctrl+Alt+L: handled=%v err=%v", handled, err)
	}
	if blocks := model.draft.document.blocks; blocks[0].Kind != domain.NoteBlockBullet {
		t.Fatalf("chord 无序列表 = %+v", blocks)
	}
	if handled, err := driver.ShortcutChord(ui.Primary|gfx.ModifierAlt, 'o'); err != nil || !handled {
		t.Fatalf("Ctrl+Alt+O: handled=%v err=%v", handled, err)
	}
	if blocks := model.draft.document.blocks; blocks[0].Kind != domain.NoteBlockOrdered {
		t.Fatalf("chord 有序列表 = %+v", blocks)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "菜单")
	if len(note.Blocks) != 1 || note.Blocks[0].Kind != domain.NoteBlockOrdered || note.Blocks[0].Text != "项" {
		t.Fatalf("saved blocks = %+v", note.Blocks)
	}
}

// TestNotesOrderedListTyping: "1. " on an empty prose line starts an ordered
// list, and Enter numbers the next item.
func TestNotesOrderedListTyping(t *testing.T) {
	driver, model, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("编号"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "笔记正文")
	typeMark(t, driver, "1. 一")
	if blocks := model.draft.document.blocks; blocks[0].Kind != domain.NoteBlockOrdered || blocks[0].Text != "一" {
		t.Fatalf("after 1. space = %+v", blocks)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("二"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "编号")
	if len(note.Blocks) != 2 ||
		note.Blocks[0].Text != "一" || note.Blocks[0].Kind != domain.NoteBlockOrdered ||
		note.Blocks[1].Text != "二" || note.Blocks[1].Kind != domain.NoteBlockOrdered {
		t.Fatalf("blocks = %+v", note.Blocks)
	}
	numbers := map[string]int{}
	for _, label := range driver.Snapshot().Labels {
		numbers[label.Value]++
	}
	if numbers["1."] != 1 || numbers["2."] != 1 {
		t.Fatalf("painted numbers = %v, want one 1. and one 2.", numbers)
	}
}

// TestNotesOrderedListBreaksOnProse: a prose line between two ordered items ends
// the run, so the item after it starts again at 1.
func TestNotesOrderedListBreaksOnProse(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	model.draft.document.load([]domain.NoteBlock{
		{Kind: domain.NoteBlockOrdered, Text: "甲"},
		{Kind: domain.NoteBlockText, Text: "断"},
		{Kind: domain.NoteBlockOrdered, Text: "乙"},
	})
	model.bodyLayout = bodyLayout{}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	numbers := map[string]int{}
	for _, label := range driver.Snapshot().Labels {
		numbers[label.Value]++
	}
	if numbers["1."] != 2 || numbers["2."] != 0 {
		t.Fatalf("painted numbers = %v, want two 1. and no 2.", numbers)
	}
}

// TestNotesListMarkUndoes: the typed mark is one undo step, and undo brings the
// mark back as prose.
func TestNotesListMarkUndoes(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	click(t, driver, "笔记正文")
	typeMark(t, driver, "- ")
	if blocks := model.draft.document.blocks; blocks[0].Kind != domain.NoteBlockBullet {
		t.Fatalf("mark did not convert: %+v", blocks)
	}
	if handled, err := driver.ShortcutChord(ui.Primary, 'z'); err != nil || !handled {
		t.Fatalf("undo: handled=%v err=%v", handled, err)
	}
	if blocks := model.draft.document.blocks; blocks[0].Kind != domain.NoteBlockText || blocks[0].Text != "-" {
		t.Fatalf("undo did not restore the mark: %+v", blocks)
	}
}

// TestNotesListPasteKeepsTheList: newlines in a paste become items at the same
// level, and the marks in the pasted text stay text.
func TestNotesListPasteKeepsTheList(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	click(t, driver, "笔记正文")
	typeMark(t, driver, "- 甲")
	driver.SetClipboard("乙\n丙")
	if handled, err := driver.ShortcutChord(ui.Primary, 'v'); err != nil || !handled {
		t.Fatalf("paste: handled=%v err=%v", handled, err)
	}
	blocks := model.draft.document.blocks
	if len(blocks) != 2 ||
		blocks[0].Kind != domain.NoteBlockBullet || blocks[0].Text != "甲乙" ||
		blocks[1].Kind != domain.NoteBlockBullet || blocks[1].Text != "丙" {
		t.Fatalf("pasted blocks = %+v", blocks)
	}
}

// TestNotesBandListKeys: the two list keys sit beside the insert commands and
// turn the caret's block into an item, a change of kind keeps the item's level,
// and a code block cannot become a list, so the keys are disabled in one.
func TestNotesBandListKeys(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	click(t, driver, "笔记正文")
	if err := driver.Type("项"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "无序列表")
	if blocks := model.draft.document.blocks; blocks[0].Kind != domain.NoteBlockBullet {
		t.Fatalf("the band's 无序列表 = %+v", blocks)
	}
	model.draft.document.setBlockDepth(0, 2)
	model.bodyLayout = bodyLayout{}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "有序列表")
	blocks := model.draft.document.blocks
	if blocks[0].Kind != domain.NoteBlockOrdered || blocks[0].Depth != 2 {
		t.Fatalf("list → list should keep the level: %+v", blocks)
	}
	model.draft.document.setKind(0, domain.NoteBlockCode, 0)
	model.bodyLayout = bodyLayout{}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"无序列表", "有序列表"} {
		found, disabled := false, false
		for _, hit := range driver.Snapshot().Hits {
			if hit.Label == label && !hit.IsLabel {
				found, disabled = true, hit.Disabled
			}
		}
		if !found || !disabled {
			t.Fatalf("%s in a code block: found=%v disabled=%v, want a disabled key", label, found, disabled)
		}
	}
}

// TestNotesListRunSpacing: the items of one list stand one block gap apart while
// a paragraph keeps two, and the list parts from prose or from another list by
// the paragraph's gap.
func TestNotesListRunSpacing(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	model.draft.document.load([]domain.NoteBlock{
		{Kind: domain.NoteBlockText, Text: "段一"},
		{Kind: domain.NoteBlockText, Text: "段二"},
		{Kind: domain.NoteBlockBullet, Text: "甲"},
		{Kind: domain.NoteBlockBullet, Depth: 1, Text: "甲一"},
		{Kind: domain.NoteBlockOrdered, Text: "乙"},
		{Kind: domain.NoteBlockOrdered, Text: "丙"},
	})
	model.bodyLayout = bodyLayout{}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	top := func(text string) float32 { return noteTextBounds(t, driver, text).Y }
	line := lineHeight(typography.SizeBody)
	paragraph := 2*blockGap + line
	item := blockGap + line
	cases := []struct {
		from, to string
		want     float32
		reason   string
	}{
		{"段一", "段二", paragraph, "two paragraphs keep the paragraph gap"},
		{"段二", "甲", paragraph, "a list parts from the prose above it"},
		{"甲", "甲一", item, "a child item stays close to its parent"},
		{"甲一", "乙", paragraph, "a different list parts from the one above it"},
		{"乙", "丙", item, "two items of one list stand one block gap apart"},
	}
	for _, test := range cases {
		if got := top(test.to) - top(test.from); got != test.want {
			t.Errorf("%s: %s → %s = %.1f, want %.1f", test.reason, test.from, test.to, got, test.want)
		}
	}
}

// TestNotesListMarkersEndOnOneEdge: a bullet and a number at the same level end
// on one right edge, and the disc sits on its line's optical centre rather than
// on the baseline.
func TestNotesListMarkersEndOnOneEdge(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	model.draft.document.load([]domain.NoteBlock{
		{Kind: domain.NoteBlockBullet, Text: "点"},
		{Kind: domain.NoteBlockOrdered, Text: "数"},
	})
	model.bodyLayout = bodyLayout{}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	dots := listDots(driver)
	if len(dots) != 1 {
		t.Fatalf("painted %d bullets, want 1", len(dots))
	}
	dot := dots[0]
	number := noteTextBounds(t, driver, "1.")
	// Both marks land on the same column; each is snapped to the device pixel
	// grid on its own, so a sub-pixel difference is the renderer's, not a drift.
	if got, want := dot.X+dot.Width, number.X+number.Width; math.Abs(float64(got-want)) > 1 {
		t.Fatalf("the bullet ends at %.1f, the number at %.1f: they must share one right edge", got, want)
	}
	row := noteTextBounds(t, driver, "点")
	if got, want := dot.Y+dot.Height/2, row.Y+row.Height/2; got != want {
		t.Fatalf("the bullet centres on %.1f, its line on %.1f", got, want)
	}
}
