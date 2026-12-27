package notes

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"transactions/internal/domain"
)

// linkNote opens a note whose one prose block holds a paragraph to link from.
func linkNote(t *testing.T) (*app.Driver, *Model, *fakeRepository) {
	t.Helper()
	driver, model, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("链接"); err != nil {
		t.Fatal(err)
	}
	model.draft.document.load([]domain.NoteBlock{{
		Kind: domain.NoteBlockText, Text: "看这一段文字里的链接",
	}})
	model.bodyLayout = bodyLayout{}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	return driver, model, fake
}

// rightClickLink opens a link's menu the way a person does: a secondary press on
// its words.
func rightClickLink(t *testing.T, driver *app.Driver, model *Model) {
	t.Helper()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if len(model.linkHits) == 0 {
		t.Fatal("no link painted to right-click")
	}
	hit := model.linkHits[0]
	if err := driver.ClickButton(hit.rect.X+2, hit.rect.Y+hit.rect.Height/2, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
}

// TestNotesLinkCreateAndOpen: the band's 链接 key marks the selection as a link
// at once, without a dialog, with its own words as the address. Over a link
// there is nothing to make, so the key is disabled; a right-click on the words
// opens the menu, whose fields take effect as it goes away, and a click on the
// link hands its address to the browser.
func TestNotesLinkCreateAndOpen(t *testing.T) {
	driver, model, fake := linkNote(t)
	// "这一段" is bytes 3..12 of 看这一段文字里的链接.
	model.draft.document.selectRange(3, 12)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "链接")
	links := linkMarks(model.draft.document.blocks[0])
	if len(links) != 1 || links[0].Start != 3 || links[0].End != 12 || links[0].Target != "这一段" {
		t.Fatalf("links = %+v, want one link over the selection, its words as the address", links)
	}
	if model.linkEditor.open {
		t.Fatal("marking a link should not open the menu")
	}
	selection := model.draft.document.editor.Selection()
	if got := model.draft.document.editor.ByteOffset(selection.Start); got != 3 {
		t.Fatalf("the selection starts at byte %d, want the link at 3", got)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.canMakeLink() {
		t.Fatal("a selection that is a link has nothing to make")
	}
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "链接" && !hit.IsLabel && !hit.Disabled {
			t.Fatal("the 链接 key should be disabled over a link")
		}
	}
	rightClickLink(t, driver, model)
	if !model.linkEditor.open {
		t.Fatal("a right-click on a link should open its menu")
	}
	if got := model.linkEditor.anchor.Text(); got != "这一段" {
		t.Fatalf("anchor = %q, want the link's words", got)
	}
	if got := model.linkEditor.target.Text(); got != "这一段" {
		t.Fatalf("address = %q, want the default the link was made with", got)
	}
	model.linkEditor.target.SetText("https://example.com")
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if model.linkEditor.open {
		t.Fatal("Escape should close the menu")
	}
	if links := linkMarks(model.draft.document.blocks[0]); len(links) != 1 || links[0].Target != "https://example.com" {
		t.Fatalf("the menu did not apply as it closed: %+v", links)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if len(model.linkHits) != 1 {
		t.Fatalf("painted %d link fragments, want 1", len(model.linkHits))
	}
	hit := model.linkHits[0]
	if err := driver.Click(hit.rect.X+2, hit.rect.Y+hit.rect.Height/2); err != nil {
		t.Fatal(err)
	}
	if fake.openedURL != "https://example.com" {
		t.Fatalf("a click opened %q, want the link's address", fake.openedURL)
	}
}

// TestNotesLinkEditsAndConvert: the right-click menu edits the link's words and
// address, 转换为文本 keeps the words, and 删除 takes them.
func TestNotesLinkEditsAndConvert(t *testing.T) {
	driver, model, _ := linkNote(t)
	model.draft.document.setLink(0, 3, 12, "https://example.com")
	rightClickLink(t, driver, model)
	if model.linkEditor.link != 0 {
		t.Fatalf("the menu edits link %d, want 0", model.linkEditor.link)
	}
	model.linkEditor.anchor.SetText("那一段")
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	block := model.draft.document.blocks[0]
	if block.Text != "看那一段文字里的链接" {
		t.Fatalf("text = %q", block.Text)
	}
	if links := linkMarks(block); len(links) != 1 || links[0].Start != 3 || links[0].End != 12 ||
		links[0].Target != "https://example.com" {
		t.Fatalf("links after the anchor edit = %+v", linkMarks(block))
	}
	rightClickLink(t, driver, model)
	clickLast(t, driver, "转换为文本")
	advance(t, driver)
	block = model.draft.document.blocks[0]
	if len(linkMarks(block)) != 0 || block.Text != "看那一段文字里的链接" {
		t.Fatalf("转换为文本 left text %q and links %+v", block.Text, linkMarks(block))
	}
}

// TestNotesLinkCaretStepsOver: Left and Right treat a link as one character, so
// the caret never rests inside one.
func TestNotesLinkCaretStepsOver(t *testing.T) {
	driver, model, _ := linkNote(t)
	model.draft.document.setLink(0, 3, 12, "https://example.com")
	click(t, driver, "笔记正文")
	model.draft.document.moveTo(0, false)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	caret := func() int {
		return model.draft.document.editor.ByteOffset(model.draft.document.editor.Caret())
	}
	step := func(key gfx.Key) int {
		t.Helper()
		if err := driver.Key(key, 0); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		return caret()
	}
	// One character is one CJK rune: three bytes in this text.
	if got := step(gfx.KeyRight); got != 3 {
		t.Fatalf("caret = %d after one step, want the link's start 3", got)
	}
	if got := step(gfx.KeyRight); got != 12 {
		t.Fatalf("caret = %d after stepping over the link, want 12", got)
	}
	if got := step(gfx.KeyRight); got != 15 {
		t.Fatalf("caret = %d after the link, want 15", got)
	}
	if got := step(gfx.KeyLeft); got != 12 {
		t.Fatalf("caret = %d at the link's end, want 12", got)
	}
	if got := step(gfx.KeyLeft); got != 3 {
		t.Fatalf("caret = %d stepping back over the link, want 3", got)
	}
}

// TestNotesLinkOpensOnlyURLs: a link still holding the words it was marked from
// does nothing when clicked, and the note keeps it.
func TestNotesLinkOpensOnlyURLs(t *testing.T) {
	driver, model, fake := linkNote(t)
	model.draft.document.setLink(0, 3, 12, "不明确的地方")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	hit := model.linkHits[0]
	if err := driver.Click(hit.rect.X+2, hit.rect.Y+hit.rect.Height/2); err != nil {
		t.Fatal(err)
	}
	if fake.openedURL != "" {
		t.Fatalf("a click on a link without an address opened %q", fake.openedURL)
	}
	if links := linkMarks(model.draft.document.blocks[0]); len(links) != 1 {
		t.Fatalf("the link should stay: %+v", links)
	}
}

// TestNotesLinkDragSelects: dragging from a link's words selects text and opens
// nothing.
func TestNotesLinkDragSelects(t *testing.T) {
	driver, model, fake := linkNote(t)
	model.draft.document.setLink(0, 3, 12, "https://example.com")
	click(t, driver, "笔记正文")
	model.draft.document.moveTo(0, false)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	hit := model.linkHits[0]
	start := hit.rect.X + 2
	mid := hit.rect.Y + hit.rect.Height/2
	if err := driver.Press(start, mid, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(start+160, mid); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(start+160, mid, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if fake.openedURL != "" {
		t.Fatalf("a drag opened %q", fake.openedURL)
	}
	selection := model.draft.document.editor.Selection()
	from := model.draft.document.editor.ByteOffset(selection.Start)
	to := model.draft.document.editor.ByteOffset(selection.End)
	if from != 3 || to <= 12 {
		t.Fatalf("selection = %d..%d, want the link and the words after it", from, to)
	}
}

// TestNotesLinkKeyNeedsASelection: the band's 链接 key is disabled until one
// block's text is selected.
func TestNotesLinkKeyNeedsASelection(t *testing.T) {
	driver, model, _ := linkNote(t)
	click(t, driver, "笔记正文")
	model.draft.document.moveTo(0, false)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	enabled, disabled := false, false
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label != "链接" || hit.IsLabel {
			continue
		}
		if hit.Disabled {
			disabled = true
		} else {
			enabled = true
		}
	}
	if !disabled || enabled {
		t.Fatalf("with a caret and no selection: enabled=%v disabled=%v, want disabled", enabled, disabled)
	}
	model.draft.document.selectRange(3, 12)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	enabled = false
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "链接" && !hit.IsLabel && !hit.Disabled {
			enabled = true
		}
	}
	if !enabled {
		t.Fatal("a selection should enable the 链接 key")
	}
}

// TestNotesLinkSavesWithTheBlock: the link reaches the workspace with its block.
func TestNotesLinkSavesWithTheBlock(t *testing.T) {
	driver, model, fake := linkNote(t)
	model.metaEdit(func() {
		model.draft.document.setLink(0, 3, 12, "https://example.com")
	})
	advance(t, driver)
	note := noteByTitle(t, fake, "链接")
	if len(note.Blocks) != 1 || len(linkMarks(note.Blocks[0])) != 1 {
		t.Fatalf("saved blocks = %+v", note.Blocks)
	}
	link := linkMarks(note.Blocks[0])[0]
	if link.Start != 3 || link.End != 12 || link.Target != "https://example.com" {
		t.Fatalf("saved link = %+v", link)
	}
}

// TestNotesLinkPopupDismisses: Escape and a press outside close the menu, and
// both take the fields with them.
func TestNotesLinkPopupDismisses(t *testing.T) {
	driver, model, _ := linkNote(t)
	model.draft.document.setLink(0, 3, 12, "https://example.com")
	rightClickLink(t, driver, model)
	if !model.linkEditor.open {
		t.Fatal("a right-click should open the menu")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if model.linkEditor.open {
		t.Fatal("Escape should close the menu")
	}
	if links := linkMarks(model.draft.document.blocks[0]); len(links) != 1 || links[0].Target != "https://example.com" {
		t.Fatalf("Escape changed the link: %+v", links)
	}
	rightClickLink(t, driver, model)
	if !model.linkEditor.open {
		t.Fatal("the menu should reopen")
	}
	model.linkEditor.target.SetText("https://second.example")
	// A press on the note, away from the panel, closes it.
	if err := driver.Click(model.bodyPane.X+model.bodyPane.Width-40, model.bodyPane.Y+60); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if model.linkEditor.open {
		t.Fatal("a press outside should close the menu")
	}
	if links := linkMarks(model.draft.document.blocks[0]); len(links) != 1 || links[0].Target != "https://second.example" {
		t.Fatalf("a press outside should apply the fields: %+v", links)
	}
}

// TestNotesLinkShowsItsAddressOnHover: resting on a link paints its address, and
// leaving it hides the address again.
func TestNotesLinkShowsItsAddressOnHover(t *testing.T) {
	driver, model, _ := linkNote(t)
	model.draft.document.setLink(0, 3, 12, "https://example.com")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	hit := model.linkHits[0]
	if err := driver.Move(hit.rect.X+4, hit.rect.Y+hit.rect.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.linkTip.Showing().IsZero() {
		t.Fatal("hovering a link should show its address")
	}
	if err := driver.Move(900, 700); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !model.linkTip.Showing().IsZero() {
		t.Fatal("the address should hide when the pointer leaves the link")
	}
}

// TestLinkTipPaintsForLinksOnly: the page owns the address tooltip because a link
// is a canvas hit, not a control. It must not paint for a control that already
// gets the frame's own tooltip — a band key — or the pointer shows two tips at
// once, one of them stale.
func TestLinkTipPaintsForLinksOnly(t *testing.T) {
	driver, model, _ := linkNote(t)
	model.draft.document.setLink(0, 3, 12, "https://example.com/a")
	model.draft.document.selectRange(0, 0)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	var toggle struct{ x, y, w, h float32 }
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "隐藏目录" {
			toggle.x, toggle.y, toggle.w, toggle.h = hit.Bounds.X, hit.Bounds.Y, hit.Bounds.Width, hit.Bounds.Height
		}
	}
	if toggle.w == 0 {
		t.Fatal("no 隐藏目录 key on screen")
	}
	if err := driver.Move(toggle.x+toggle.w/2, toggle.y+toggle.h/2); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !model.linkTip.Showing().IsZero() {
		t.Fatal("the address tooltip painted for a band key")
	}
	if len(model.linkHits) == 0 {
		t.Fatal("no link painted to hover")
	}
	hit := model.linkHits[0]
	if err := driver.Move(hit.rect.X+4, hit.rect.Y+hit.rect.Height/2); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if model.linkTip.Showing().IsZero() {
		t.Fatal("the address tooltip should paint over a link")
	}
}

// TestNotesLinkRetargetKeepsTheAnchorEdit: the menu's two fields are one write. A new
// address that joins the link to its neighbour merges the two runs, and the words the
// menu was given still have to land — a second write would have addressed the mark
// index the merge already moved and lost them.
func TestNotesLinkRetargetKeepsTheAnchorEdit(t *testing.T) {
	driver, model, _ := linkNote(t)
	model.draft.document.load([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: "看这一段文字",
		Marks: []domain.NoteMark{linkMark(3, 6, "https://a"), linkMark(6, 9, "https://b")}}})
	model.bodyLayout = bodyLayout{}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	model.openLinkEditor(0, 1, gfx.Point{X: 10, Y: 10})
	if got := model.linkEditor.anchor.Text(); got != "一" {
		t.Fatalf("the menu opened on anchor %q, want the second link's 一", got)
	}
	model.linkEditor.anchor.SetText("别的")
	model.linkEditor.target.SetText("https://a")
	model.applyLinkEditor()

	block := model.draft.document.blocks[0]
	if block.Text != "看这别的段文字" {
		t.Fatalf("the anchor edit did not land: text = %q", block.Text)
	}
	links := linkMarks(block)
	if len(links) != 1 || links[0].Start != 3 || links[0].End != 12 || links[0].Target != "https://a" {
		t.Fatalf("the two runs with one address should be one link over the new words: %+v", links)
	}
	// The selection covers the whole merged link, so the menu could reopen on it.
	selection := model.draft.document.editor.Selection()
	from := model.draft.document.editor.ByteOffset(selection.Start)
	to := model.draft.document.editor.ByteOffset(selection.End)
	if from != 3 || to != 12 {
		t.Fatalf("selection = %d..%d, want the whole link 3..12", from, to)
	}
}
