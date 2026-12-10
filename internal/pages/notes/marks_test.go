package notes

import (
	"math"
	"testing"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/window"

	"transactions/internal/components/typography"
	"transactions/internal/domain"
)

// boldNote opens a note whose one prose block holds a paragraph to bold from.
func boldNote(t *testing.T) (*app.Driver, *Model, *fakeRepository) {
	t.Helper()
	driver, model, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("加粗"); err != nil {
		t.Fatal(err)
	}
	model.draft.document.load([]domain.NoteBlock{{
		Kind: domain.NoteBlockText, Text: "看这一段文字里的加粗",
	}})
	model.bodyLayout = bodyLayout{}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	return driver, model, fake
}

// selectAndPaint selects one block's bytes and paints the frame that shows the
// selection, so the bar over it is declared.
func selectAndPaint(t *testing.T, driver *app.Driver, model *Model, from, to int) {
	t.Helper()
	click(t, driver, "笔记正文")
	model.draft.document.selectRange(from, to)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
}

// paintedWeight is the weight the canvas paints a piece of text in.
func paintedWeight(driver *app.Driver, value string) (float32, bool) {
	for _, painted := range driver.Snapshot().Texts {
		if painted.Value == value {
			return painted.Style.Weight, true
		}
	}
	return 0, false
}

// TestNotesBoldsASelection: 加粗 turns the selected words bold, the run is saved on
// the block, and the row paints them as one fragment in the bold weight — the
// stretch, not the whole paragraph, is what changes.
func TestNotesBoldsASelection(t *testing.T) {
	driver, model, fake := boldNote(t)
	// "这一段" is bytes 3..12 of 看这一段文字里的加粗.
	selectAndPaint(t, driver, model, 3, 12)

	click(t, driver, "加粗")
	if got := boldMarks(model.draft.document.blocks[0]); len(got) != 1 || got[0] != boldMark(3, 12) {
		t.Fatalf("bold runs = %+v, want one run over the selection", got)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if weight, ok := paintedWeight(driver, "这一段"); !ok || weight != gfx.WeightBold {
		t.Fatalf("the selected words paint at weight %v (found %v), want bold", weight, ok)
	}
	if weight, _ := paintedWeight(driver, "看"); weight != gfx.WeightRegular {
		t.Fatalf("the words before the run paint at weight %v, want regular", weight)
	}

	// The note goes to the workspace with its run.
	advance(t, driver)
	note := noteByTitle(t, fake, "加粗")
	var run domain.NoteMark
	found := false
	for _, block := range note.Blocks {
		if len(boldMarks(block)) == 0 {
			continue
		}
		run, found = boldMarks(block)[0], true
	}
	if !found || run.Start != 3 || run.End != 12 {
		t.Fatalf("saved blocks carry %+v, want the run 3..12", note.Blocks)
	}
}

// TestNotesBoldKeyTogglesOff: a selection that is bold whole takes the same press
// again and loses it, which is the state the key wears while it is on.
func TestNotesBoldKeyTogglesOff(t *testing.T) {
	driver, model, _ := boldNote(t)
	selectAndPaint(t, driver, model, 3, 12)
	click(t, driver, "加粗")
	if !model.selectionMarked(domain.MarkBold) {
		t.Fatal("the key should wear its on state over a bold selection")
	}
	click(t, driver, "加粗")
	if got := boldMarks(model.draft.document.blocks[0]); len(got) != 0 {
		t.Fatalf("bold runs after the second press = %+v, want none", got)
	}
	// The paragraph is painted whole again: one fragment, in the regular weight.
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if _, ok := paintedWeight(driver, "这一段"); ok {
		t.Fatal("the run should not be a fragment of its own once it is plain")
	}
	if weight, ok := paintedWeight(driver, "看这一段文字里的加粗"); !ok || weight != gfx.WeightRegular {
		t.Fatalf("the paragraph paints at weight %v, want regular", weight)
	}
}

// TestNotesBoldKeyIsDisabledWithoutASelection: the band's 加粗 key is the one on
// screen with no selection, and it says so instead of doing nothing.
func TestNotesBoldKeyIsDisabledWithoutASelection(t *testing.T) {
	driver, model, _ := boldNote(t)
	click(t, driver, "笔记正文")
	model.draft.document.moveTo(0, false)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	seen := false
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label != "加粗" || hit.IsLabel {
			continue
		}
		seen = true
		if !hit.Disabled {
			t.Fatal("the 加粗 key should be disabled with a caret and no selection")
		}
	}
	if !seen {
		t.Fatal("the band should keep the 加粗 key on screen")
	}

	selectAndPaint(t, driver, model, 3, 12)
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "加粗" && !hit.IsLabel && hit.Disabled {
			t.Fatal("a selection should enable the 加粗 keys")
		}
	}
}

// TestNotesBoldFollowsTypingAndSplitting: text typed inside a run joins it, Enter
// splits the run with its block, and what lands after the split stays bold on the
// block it landed in.
func TestNotesBoldFollowsTypingAndSplitting(t *testing.T) {
	driver, model, _ := boldNote(t)
	selectAndPaint(t, driver, model, 3, 12)
	click(t, driver, "加粗")

	// Typing inside the run keeps the new character in it; the body takes the
	// keyboard back from the key that was just pressed.
	click(t, driver, "笔记正文")
	model.draft.document.moveTo(6, false)
	if err := driver.Type("真"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	block := model.draft.document.blocks[0]
	if block.Text != "看这真一段文字里的加粗" {
		t.Fatalf("text = %q", block.Text)
	}
	if bold := boldMarks(block); len(bold) != 1 || bold[0] != boldMark(3, 15) {
		t.Fatalf("the run did not take the typed character: %+v", boldMarks(block))
	}

	// Enter inside the run leaves 这一真段 bold in the block above and moves the
	// rest of the paragraph, bold tail included, into the block below.
	d := newDocument()
	d.load([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: "甲乙丙",
		Marks: []domain.NoteMark{boldMark(0, 3), boldMark(6, 9)}}})
	d.editor.SetSelection(text.Range{Start: 1, End: 1})
	d.applyText(window.TextEvent{
		Kind: window.TextCommandEvent, Command: window.TextInsertNewline,
		Selection: window.TextRange{Start: 1, End: 1},
	})
	d.commit()
	if len(d.blocks) != 2 || d.blocks[0].Text != "甲" || d.blocks[1].Text != "乙丙" {
		t.Fatalf("split = %+v", d.blocks)
	}
	if got := boldMarks(d.blocks[0]); len(got) != 1 || got[0] != boldMark(0, 3) {
		t.Fatalf("the block above the split = %+v", got)
	}
	if got := boldMarks(d.blocks[1]); len(got) != 1 || got[0] != boldMark(3, 6) {
		t.Fatalf("the block below the split = %+v", got)
	}
}

// TestNotesBoldWrapsAtItsOwnWeight: a line is measured stretch by stretch, so the
// same words take one row plain and two when they are bold, at a width that sits
// between the plain and the bold measure.
func TestNotesBoldWrapsAtItsOwnWeight(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	line := "The quick brown fox jumps over the lazy dog."
	model.draft.document.load([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: line}})
	model.bodyLayout = bodyLayout{}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	base := gfx.TextStyle{Size: typography.SizeBody, Weight: gfx.WeightRegular}
	bold := base
	bold.Weight = gfx.WeightBold
	plainWidth := model.canvas.TextWidthStyle(line, base)
	boldWidth := model.canvas.TextWidthStyle(line, bold)
	if boldWidth <= plainWidth {
		t.Fatalf("the bold face is not wider: %v vs %v", boldWidth, plainWidth)
	}
	width := boldWidth - 1
	plain := wrapRuns(model.canvas, line, domain.NoteBlock{Kind: domain.NoteBlockText, Text: line}, base, width)
	wrapped := wrapRuns(model.canvas, line, domain.NoteBlock{Kind: domain.NoteBlockText, Text: line,
		Marks: []domain.NoteMark{boldMark(0, len(line))}}, base, width)
	if len(plain) != 1 {
		t.Fatalf("the plain line takes %d rows at %v, want 1", len(plain), width)
	}
	if len(wrapped) < 2 {
		t.Fatalf("the bold line takes %d rows at a width under its own measure, want 2", len(wrapped))
	}
}

// TestNotesBoldOffsetsRoundTripThroughTheRow: a row measured stretch by stretch
// still maps a byte offset to a column and back to the same offset, in bold words,
// plain words and at their joins — which is what puts a press and a caret where the
// words paint.
func TestNotesBoldOffsetsRoundTripThroughTheRow(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	line := "量能是这周的关键 quick brown fox 再等一根阳线"
	bold := len("量能是这周的关键 quick brown fox")
	model.draft.document.load([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: line,
		Marks: []domain.NoteMark{boldMark(0, bold), boldMark(len(line)-6, len(line))}}})
	model.bodyLayout = bodyLayout{}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if len(model.bodyLayout.rows) == 0 {
		t.Fatal("the paragraph laid out no rows")
	}
	row := model.bodyLayout.rows[0]
	rowText := line[row.start:row.end]
	style := model.style(model.theme, model.draft.blocks()[row.block])
	runs := rowRuns(model.canvas, model.theme, model.draft.blocks()[row.block], row, rowText, style)
	if len(runs) < 3 {
		t.Fatalf("the row split into %d stretches, want bold / plain / bold", len(runs))
	}
	for offset := 0; offset <= len(rowText); {
		x := rowCaretX(model.canvas, rowText, runs, offset)
		if got := rowOffsetAt(model.canvas, rowText, runs, x); got != offset {
			t.Fatalf("offset %d painted at %v reads back as %d (row %q)", offset, x, got, rowText)
		}
		_, size := utf8.DecodeRuneInString(rowText[offset:])
		offset += max(size, 1)
	}
}

// bandKey is the key named label that sits on the given row of the band: the title
// bar's copy is on another row and the floating bar's over the words.
func bandKey(driver *app.Driver, label string, row gfx.Rect) (gfx.Rect, bool) {
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label != label || hit.IsLabel {
			continue
		}
		if math.Abs(float64(hit.Bounds.Y-row.Y)) > 0.5 {
			continue
		}
		return hit.Bounds, true
	}
	return gfx.Rect{}, false
}

// TestNotesTextMarkKeysSitTogether: the band's type group ends with 加粗 then 删除线 —
// right of the heading dropdown and left of the hairline before the insert keys. A
// narrow band drops the kind keys and keeps both beside 链接, in the same order.
func TestNotesTextMarkKeysSitTogether(t *testing.T) {
	driver, _, _ := boldNote(t)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	heading := noteControlBounds(t, driver, "标题")
	code := noteControlBounds(t, driver, "插入代码块")
	bold, ok := bandKey(driver, "加粗", heading)
	if !ok {
		t.Fatal("the band's type group should carry 加粗")
	}
	strike, ok := bandKey(driver, "删除线", heading)
	if !ok {
		t.Fatal("the band's type group should carry 删除线")
	}
	if bold.X <= heading.X || strike.X <= bold.X || strike.X+strike.Width >= code.X {
		t.Fatalf("加粗 %v and 删除线 %v should sit between the heading key %v and the insert keys %v",
			bold, strike, heading, code)
	}

	// Narrow: the kind keys go, and the two text marks keep their order beside 链接.
	if err := driver.Resize(689, 720); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	link := noteControlBounds(t, driver, "链接")
	insert := noteControlBounds(t, driver, "插入代码块")
	narrowBold, ok := bandKey(driver, "加粗", link)
	if !ok {
		t.Fatal("the narrow band should keep 加粗 beside 链接")
	}
	narrowStrike, ok := bandKey(driver, "删除线", link)
	if !ok {
		t.Fatal("the narrow band should keep 删除线 beside 加粗")
	}
	if narrowBold.X <= link.X || narrowStrike.X <= narrowBold.X || narrowStrike.X+narrowStrike.Width >= insert.X {
		t.Fatalf("the narrow band's 加粗 %v and 删除线 %v should sit between 链接 %v and the insert keys %v",
			narrowBold, narrowStrike, link, insert)
	}
	if _, still := bandKey(driver, "正文", link); still {
		t.Fatal("the narrow band should have dropped the kind keys")
	}
}

// TestNotesTextMarkBarOrder: the bar over a selection lists 链接, 加粗 and 删除线 in
// that order — the order the band keeps them in.
func TestNotesTextMarkBarOrder(t *testing.T) {
	driver, model, _ := boldNote(t)
	selectAndPaint(t, driver, model, 3, 12)
	band := noteControlBounds(t, driver, "标题")
	keys := map[string]gfx.Rect{}
	for _, hit := range driver.Snapshot().Hits {
		if hit.IsLabel || math.Abs(float64(hit.Bounds.Y-band.Y)) < 0.5 {
			continue
		}
		switch hit.Label {
		case "链接", "加粗", "删除线":
			keys[hit.Label] = hit.Bounds
		}
	}
	if len(keys) != 3 {
		t.Fatalf("the bar's keys = %v, want 链接, 加粗 and 删除线", keys)
	}
	if keys["链接"].X >= keys["加粗"].X || keys["加粗"].X >= keys["删除线"].X {
		t.Fatalf("the bar's keys should read 链接, 加粗, 删除线: %v", keys)
	}
}

// TestNotesStrikesASelection: 删除线 draws a line through the selected words — the run
// is saved on the block, the words keep their weight, and the same press takes the
// line away again.
func TestNotesStrikesASelection(t *testing.T) {
	driver, model, fake := boldNote(t)
	// "这一段" is bytes 3..12 of 看这一段文字里的加粗.
	selectAndPaint(t, driver, model, 3, 12)

	click(t, driver, "删除线")
	block := model.draft.document.blocks[0]
	if got := strikeMarks(block); !sameMarks(got, []domain.NoteMark{strikeMark(3, 12)}) {
		t.Fatalf("strike runs = %+v, want one run over the selection", got)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	run := noteTextBounds(t, driver, "这一段")
	if _, ok := strikeLine(driver, run); !ok {
		t.Fatal("the struck words should paint a line through them")
	}
	if weight, _ := paintedWeight(driver, "这一段"); weight != gfx.WeightRegular {
		t.Fatalf("a strike should not change the weight: %v", weight)
	}

	// The same press again: the line goes, and the paragraph paints whole again.
	click(t, driver, "删除线")
	if got := strikeMarks(model.draft.document.blocks[0]); len(got) != 0 {
		t.Fatalf("strike runs after the second press = %+v, want none", got)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if _, ok := strikeLine(driver, noteTextBounds(t, driver, "看这一段文字里的加粗")); ok {
		t.Fatal("the line should be gone once the run is plain")
	}

	// The run goes to the workspace with the note.
	click(t, driver, "删除线")
	advance(t, driver)
	note := noteByTitle(t, fake, "加粗")
	found := false
	var saved domain.NoteMark
	for _, one := range note.Blocks {
		if marks := strikeMarks(one); len(marks) > 0 {
			saved, found = marks[0], true
		}
	}
	if !found || saved != strikeMark(3, 12) {
		t.Fatalf("saved blocks carry %+v, want the strike 3..12", note.Blocks)
	}
}

// TestNotesStrikeStacksWithBold: the two text marks are independent switch kinds — the
// same words carry both, each keeping its own look.
func TestNotesStrikeStacksWithBold(t *testing.T) {
	driver, model, _ := boldNote(t)
	selectAndPaint(t, driver, model, 3, 12)
	click(t, driver, "加粗")
	click(t, driver, "删除线")
	block := model.draft.document.blocks[0]
	if got := boldMarks(block); !sameMarks(got, []domain.NoteMark{boldMark(3, 12)}) {
		t.Fatalf("bold runs = %+v", got)
	}
	if got := strikeMarks(block); !sameMarks(got, []domain.NoteMark{strikeMark(3, 12)}) {
		t.Fatalf("strike runs = %+v", got)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	run := noteTextBounds(t, driver, "这一段")
	if weight, _ := paintedWeight(driver, "这一段"); weight != gfx.WeightBold {
		t.Fatalf("the struck run should still be bold: %v", weight)
	}
	if _, ok := strikeLine(driver, run); !ok {
		t.Fatal("the bold run should still paint its line")
	}
}

// strikeLine finds the hairline a struck run paints: one logical pixel tall, inside the
// run's own box and above its lower edge — a line through the letters, not under them.
func strikeLine(driver *app.Driver, run gfx.Rect) (gfx.Rect, bool) {
	for _, primitive := range driver.Snapshot().Primitives {
		bounds := primitive.Bounds
		if primitive.Kind != app.RectanglePrimitive || bounds.Height > 1.5 {
			continue
		}
		if bounds.X > run.X+1 || bounds.X+bounds.Width < run.X+run.Width-1 {
			continue
		}
		if bounds.Y < run.Y || bounds.Y > run.Y+run.Height*0.75 {
			continue
		}
		return bounds, true
	}
	return gfx.Rect{}, false
}

// TestNotesMarksLeaveABlockThatCannotHoldThem: a block turned into code, a picture
// or a rule holds no words, so the bold runs and the links go with the text; and a
// block whose text is rewritten fits its runs back to the new words instead of
// keeping a range past their end.
func TestNotesMarksLeaveABlockThatCannotHoldThem(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: "甲这一段乙",
		Marks: []domain.NoteMark{boldMark(0, 12), linkMark(0, 3, "https://a")}}})
	d.setKind(0, domain.NoteBlockCode, 0)
	if d.blocks[0].Marks != nil {
		t.Fatalf("a code block kept its marks: %+v", d.blocks[0].Marks)
	}

	d.load([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: "甲这一段乙",
		Marks: []domain.NoteMark{boldMark(0, 12)}}})
	d.setBlockText(0, "甲")
	if got := boldMarks(d.blocks[0]); len(got) != 1 || got[0] != boldMark(0, 3) {
		t.Fatalf("the runs after a shorter text = %+v, want one run fitted to 甲", got)
	}
}
