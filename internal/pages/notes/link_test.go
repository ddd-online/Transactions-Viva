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

// TestNotesLinkCreateAndOpen: the band's 链接 key marks the selection as a link
// at once, without a dialog, with its own words as the address; the selection
// stays on it, so the key becomes 编辑链接 and a press there opens the editor. A
// click on the link hands its address to the browser.
func TestNotesLinkCreateAndOpen(t *testing.T) {
	driver, model, fake := linkNote(t)
	// "这一段" is bytes 3..12 of 看这一段文字里的链接.
	model.draft.document.selectRange(3, 12)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "链接")
	links := model.draft.document.blocks[0].Links
	if len(links) != 1 || links[0].Start != 3 || links[0].End != 12 || links[0].Target != "这一段" {
		t.Fatalf("links = %+v, want one link over the selection, its words as the address", links)
	}
	if model.linkEditor.open {
		t.Fatal("marking a link should not open the editor")
	}
	selection := model.draft.document.editor.Selection()
	if got := model.draft.document.editor.ByteOffset(selection.Start); got != 3 {
		t.Fatalf("the selection starts at byte %d, want the link at 3", got)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !hasControl(driver, "编辑链接") {
		t.Fatal("the selection stays on the link, so the key becomes 编辑链接")
	}
	click(t, driver, "编辑链接")
	advance(t, driver)
	if !model.linkEditor.open {
		t.Fatal("编辑链接 should open the editor")
	}
	if got := model.linkEditor.anchor.Text(); got != "这一段" {
		t.Fatalf("anchor = %q, want the link's words", got)
	}
	if got := model.linkEditor.target.Text(); got != "这一段" {
		t.Fatalf("address = %q, want the default the link was made with", got)
	}
	model.linkEditor.target.SetText("https://example.com")
	clickLast(t, driver, "确定")
	advance(t, driver)
	if links := model.draft.document.blocks[0].Links; len(links) != 1 || links[0].Target != "https://example.com" {
		t.Fatalf("links after the edit = %+v", links)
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

// TestNotesLinkEditsAndConvert: the popup edits the link's words and address,
// 转换为文本 keeps the words, and 删除 takes them.
func TestNotesLinkEditsAndConvert(t *testing.T) {
	driver, model, _ := linkNote(t)
	model.draft.document.setLink(0, 3, 12, "https://example.com")
	model.draft.document.selectRange(3, 12)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	// A selection inside the link turns the bar's key into 编辑链接.
	if !hasControl(driver, "编辑链接") {
		t.Fatal("the floating bar should offer 编辑链接 over a link")
	}
	click(t, driver, "编辑链接")
	advance(t, driver)
	if model.linkEditor.link != 0 {
		t.Fatalf("the popup edits link %d, want 0", model.linkEditor.link)
	}
	model.linkEditor.anchor.SetText("那一段")
	clickLast(t, driver, "确定")
	advance(t, driver)
	block := model.draft.document.blocks[0]
	if block.Text != "看那一段文字里的链接" {
		t.Fatalf("text = %q", block.Text)
	}
	if len(block.Links) != 1 || block.Links[0].Start != 3 || block.Links[0].End != 12 ||
		block.Links[0].Target != "https://example.com" {
		t.Fatalf("links after the anchor edit = %+v", block.Links)
	}
	// 转换为文本 keeps the words and drops the link.
	click(t, driver, "编辑链接")
	advance(t, driver)
	clickLast(t, driver, "转换为文本")
	advance(t, driver)
	block = model.draft.document.blocks[0]
	if len(block.Links) != 0 || block.Text != "看那一段文字里的链接" {
		t.Fatalf("转换为文本 left text %q and links %+v", block.Text, block.Links)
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
	if links := model.draft.document.blocks[0].Links; len(links) != 1 {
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
	model.draft.document.setLink(0, 3, 12, "https://example.com")
	model.afterLinkChange()
	advance(t, driver)
	note := noteByTitle(t, fake, "链接")
	if len(note.Blocks) != 1 || len(note.Blocks[0].Links) != 1 {
		t.Fatalf("saved blocks = %+v", note.Blocks)
	}
	link := note.Blocks[0].Links[0]
	if link.Start != 3 || link.End != 12 || link.Target != "https://example.com" {
		t.Fatalf("saved link = %+v", link)
	}
}

// TestNotesLinkPopupDismisses: Escape and a press outside close the popup without
// touching the link.
func TestNotesLinkPopupDismisses(t *testing.T) {
	driver, model, _ := linkNote(t)
	model.draft.document.setLink(0, 3, 12, "https://example.com")
	model.draft.document.selectRange(3, 12)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "编辑链接")
	advance(t, driver)
	if !model.linkEditor.open {
		t.Fatal("the bar's 编辑链接 key should open the popup")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if model.linkEditor.open {
		t.Fatal("Escape should close the popup")
	}
	if links := model.draft.document.blocks[0].Links; len(links) != 1 {
		t.Fatalf("Escape changed the links: %+v", links)
	}
	click(t, driver, "编辑链接")
	advance(t, driver)
	if !model.linkEditor.open {
		t.Fatal("the popup should reopen")
	}
	// A press on the note's own body, away from the panel, dismisses it.
	if err := driver.Click(600, 500); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if model.linkEditor.open {
		t.Fatal("a press outside should close the popup")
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
