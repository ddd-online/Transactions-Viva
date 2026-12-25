package notes

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/window"

	"transactions/internal/domain"
)

// checkDocument keeps the three owned states in step: one line per block, each
// text block's line equal to its text, and images/rules on an empty line.
func checkDocument(t *testing.T, d *document) {
	t.Helper()
	if len(d.blocks) != len(d.lines) {
		t.Fatalf("blocks/lines = %d/%d", len(d.blocks), len(d.lines))
	}
	if got := d.editor.String(); got != strings.Join(d.lines, "\n") {
		t.Fatalf("text = %q, lines = %q", got, d.lines)
	}
	for index, block := range d.blocks {
		if block.Kind == domain.NoteBlockImage || block.Kind == domain.NoteBlockDivider {
			if d.lines[index] != "" {
				t.Fatalf("block %d (%s) line = %q, want empty", index, block.Kind, d.lines[index])
			}
			continue
		}
		if d.lines[index] != block.Text {
			t.Fatalf("block %d line = %q, text = %q", index, d.lines[index], block.Text)
		}
	}
}

func TestDocumentLoadIndexesBlocks(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{
		{Kind: domain.NoteBlockHeading, Level: 2, Text: "标题"},
		{Kind: domain.NoteBlockText, Text: "正文"},
		{Kind: domain.NoteBlockDivider},
		{Kind: domain.NoteBlockImage, ImagePath: "notes/a.png", Text: "stale"},
	})
	d.commit()
	checkDocument(t, &d)
	if got := d.editor.String(); got != "标题\n正文\n\n" {
		t.Fatalf("text = %q", got)
	}
	if d.blocks[3].Text != "" {
		t.Fatal("an image block kept text")
	}
	if block, _ := d.position(len("标题\n")); block != 1 {
		t.Fatalf("position after the first line = %d, want 1", block)
	}
}

func TestDocumentSplitAndMergeKeepTheIndex(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: "ab"}})

	// Split at the caret: the newline becomes the boundary and the block list
	// follows it.
	d.editor.MoveTo(1, false)
	d.applyText(window.TextEvent{
		Kind: window.TextInsert, Text: "\n",
		Selection: window.TextRange{Start: 1, End: 1},
	})
	d.commit()
	checkDocument(t, &d)
	if len(d.blocks) != 2 || d.editor.String() != "a\nb" {
		t.Fatalf("split = %d blocks / %q", len(d.blocks), d.editor.String())
	}

	// Merge: a backspace at the start of the second block removes the boundary.
	d.editor.MoveTo(2, false)
	d.applyText(window.TextEvent{
		Kind: window.TextCommandEvent, Command: window.TextDeleteBackward,
		Selection: window.TextRange{Start: 2, End: 2},
	})
	d.commit()
	checkDocument(t, &d)
	if len(d.blocks) != 1 || d.editor.String() != "ab" {
		t.Fatalf("merge = %d blocks / %q", len(d.blocks), d.editor.String())
	}
}

func TestDocumentInsertReplaceAndDelete(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{
		{Kind: domain.NoteBlockText, Text: "a"},
		{Kind: domain.NoteBlockText, Text: "b"},
	})

	// Insert a heading with its own line at the top.
	d.editor.MoveTo(0, false)
	d.editor.Insert("h\n")
	d.sync()
	d.insert(0, domain.NoteBlock{Kind: domain.NoteBlockHeading, Level: 1, Text: "h"})
	d.commit()
	checkDocument(t, &d)
	if len(d.blocks) != 3 || d.editor.String() != "h\na\nb" {
		t.Fatalf("insert = %d blocks / %q", len(d.blocks), d.editor.String())
	}

	// Replace the second block's text and its line together.
	start := d.blockStart(1)
	d.editor.ReplaceRange(text.Range{
		Start: d.bytesToRune(start),
		End:   d.bytesToRune(start + len(d.lines[1])),
	}, "A")
	d.replace(1, domain.NoteBlock{Kind: domain.NoteBlockText, Text: "A"})
	d.commit()
	checkDocument(t, &d)
	if d.blocks[1].Text != "A" || d.editor.String() != "h\nA\nb" {
		t.Fatalf("replace = %+v / %q", d.blocks, d.editor.String())
	}

	d.deleteBlock(0)
	d.commit()
	checkDocument(t, &d)
	if len(d.blocks) != 2 || d.editor.String() != "A\nb" {
		t.Fatalf("delete = %d blocks / %q", len(d.blocks), d.editor.String())
	}
}

func TestDocumentReorderRewritesTheText(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{
		{Kind: domain.NoteBlockText, Text: "a"},
		{Kind: domain.NoteBlockText, Text: "b"},
	})
	d.reorder([]int{1, 0})
	d.commit()
	checkDocument(t, &d)
	if d.editor.String() != "b\na" || d.blocks[0].Text != "b" {
		t.Fatalf("reorder = %+v / %q", d.blocks, d.editor.String())
	}

	d.clear()
	if len(d.blocks) != 0 || len(d.lines) != 0 || d.editor.String() != "" {
		t.Fatalf("clear left %d/%d/%q", len(d.blocks), len(d.lines), d.editor.String())
	}
}

func TestDocumentReorderKeepsCaretInItsText(t *testing.T) {
	cases := []struct {
		name       string
		caretBlock int
		caretAt    int
		wantBlock  int
		wantAt     int
	}{
		{"a block moved past the caret's block", 0, 1, 1, 1},
		{"the caret's own block moved", 1, 2, 0, 2},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			d := newDocument()
			d.load([]domain.NoteBlock{
				{Kind: domain.NoteBlockText, Text: "a"},
				{Kind: domain.NoteBlockText, Text: "bbbb"},
				{Kind: domain.NoteBlockText, Text: "c"},
			})
			d.moveTo(d.starts[test.caretBlock]+test.caretAt, false)
			d.reorder([]int{1, 0, 2})
			d.commit()
			checkDocument(t, &d)
			block, inLine := d.position(d.editor.ByteOffset(d.editor.Caret()))
			if block != test.wantBlock || inLine != test.wantAt {
				t.Fatalf("caret is in block %d at %d, want block %d at %d", block, inLine, test.wantBlock, test.wantAt)
			}
		})
	}
}

func TestDocumentRestoreRelabelAndSaveShape(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: "old"}})
	d.restore("x\n", []domain.NoteBlock{
		{Kind: domain.NoteBlockText, Text: "x"},
		{Kind: domain.NoteBlockImage, ImagePath: "p.png"},
	}, text.Range{Start: 1, End: 1})
	d.commit()
	checkDocument(t, &d)
	if d.editor.Caret() != 1 {
		t.Fatalf("caret = %d, want the restored 1", d.editor.Caret())
	}

	// A save returns the blocks with IDs; the document labels them and keeps the
	// image line empty.
	d.relabel([]domain.NoteBlock{
		{ID: "a", Kind: domain.NoteBlockText, Text: "x"},
		{ID: "b", Kind: domain.NoteBlockImage, ImagePath: "p.png", Text: "stale"},
	})
	checkDocument(t, &d)
	blocks := d.noteBlocks("note-1")
	if blocks[0].NoteID != "note-1" || blocks[1].NoteID != "note-1" {
		t.Fatalf("note ids = %q/%q", blocks[0].NoteID, blocks[1].NoteID)
	}
	if blocks[1].Text != "" {
		t.Fatalf("image text = %q", blocks[1].Text)
	}
}

func TestDocumentEmptyAndBounds(t *testing.T) {
	d := newDocument()
	d.load(nil)
	checkDocument(t, &d)
	if len(d.blocks) != 1 || d.blocks[0].Kind != domain.NoteBlockText {
		t.Fatalf("empty load = %+v", d.blocks)
	}

	// An out-of-range reorder leaves the document alone.
	before := d.editor.String()
	d.reorder([]int{0, 9})
	if d.editor.String() != before {
		t.Fatalf("bad reorder changed the text to %q", d.editor.String())
	}

	// Deleting the only block leaves the one empty text block a note needs.
	d.deleteBlock(0)
	checkDocument(t, &d)
	if len(d.blocks) != 1 || d.blocks[0].Kind != domain.NoteBlockText || d.editor.String() != "" {
		t.Fatalf("empty delete = %+v / %q", d.blocks, d.editor.String())
	}
}

// TestDocumentMultiLinePasteAtABlockBoundary: a two-line paste inside the first
// block adds exactly one block for its second line; the block under it stays.
func TestDocumentMultiLinePasteAtABlockBoundary(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{
		{Kind: domain.NoteBlockText, Text: "a"},
		{Kind: domain.NoteBlockText, Text: "b"},
	})
	d.editor.SetSelection(text.Range{Start: 1, End: 1})
	d.applyText(window.TextEvent{
		Kind: window.TextInsert, Text: "x\ny",
		Selection: window.TextRange{Start: 1, End: 1},
	})
	d.commit()
	checkDocument(t, &d)
	if len(d.blocks) != 3 || d.editor.String() != "ax\ny\nb" {
		t.Fatalf("paste = %+v / %q", d.blocks, d.editor.String())
	}
	if d.blocks[0].Text != "ax" || d.blocks[1].Text != "y" || d.blocks[2].Text != "b" {
		t.Fatalf("blocks = %+v", d.blocks)
	}
}

// TestDocumentCrossBlockPaste: a multi-line paste over a selection that spans
// blocks removes exactly the covered blocks, not a count guessed from lines.
func TestDocumentCrossBlockPaste(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{
		{Kind: domain.NoteBlockText, Text: "a"},
		{Kind: domain.NoteBlockText, Text: "b"},
		{Kind: domain.NoteBlockText, Text: "c"},
	})
	d.editor.SetSelection(text.Range{Start: 1, End: 4})
	d.applyText(window.TextEvent{
		Kind: window.TextPaste, Text: "X\nY",
		Selection: window.TextRange{Start: 1, End: 4},
	})
	d.commit()
	checkDocument(t, &d)
	if len(d.blocks) != 2 || d.editor.String() != "aX\nYc" {
		t.Fatalf("paste = %+v / %q", d.blocks, d.editor.String())
	}
	if d.blocks[0].Text != "aX" || d.blocks[1].Text != "Yc" {
		t.Fatalf("blocks = %+v", d.blocks)
	}
}

// TestDocumentPasteOverAColdBlock: a selection that spans an image and a
// multi-line replacement must rebuild the covered blocks from the replacement,
// not from the line-count difference (which is zero here).
func TestDocumentPasteOverAColdBlock(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{
		{Kind: domain.NoteBlockText, Text: "a"},
		{Kind: domain.NoteBlockImage, ImagePath: "p.png"},
		{Kind: domain.NoteBlockText, Text: "c"},
	})
	d.editor.SetSelection(text.Range{Start: 1, End: 3})
	d.applyText(window.TextEvent{
		Kind: window.TextPaste, Text: "X\nY\nZ",
		Selection: window.TextRange{Start: 1, End: 3},
	})
	d.commit()
	checkDocument(t, &d)
	if len(d.blocks) != 3 || d.editor.String() != "aX\nY\nZc" {
		t.Fatalf("paste = %+v / %q", d.blocks, d.editor.String())
	}
	for index, want := range []string{"aX", "Y", "Zc"} {
		if d.blocks[index].Text != want {
			t.Fatalf("block %d = %q, want %q", index, d.blocks[index].Text, want)
		}
	}
}

// TestDocumentListNewlineSplitsAtTheSameLevel: a newline inside a list item is
// the next item at the same indent, not a paragraph. Enter and a multi-line
// paste both reach this rule.
func TestDocumentListNewlineSplitsAtTheSameLevel(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{{Kind: domain.NoteBlockBullet, Depth: 1, Text: "ab"}})
	d.editor.MoveTo(1, false)
	d.applyText(window.TextEvent{
		Kind: window.TextCommandEvent, Command: window.TextInsertNewline,
		Selection: window.TextRange{Start: 1, End: 1},
	})
	d.commit()
	checkDocument(t, &d)
	if len(d.blocks) != 2 ||
		d.blocks[0].Kind != domain.NoteBlockBullet || d.blocks[0].Depth != 1 || d.blocks[0].Text != "a" ||
		d.blocks[1].Kind != domain.NoteBlockBullet || d.blocks[1].Depth != 1 || d.blocks[1].Text != "b" {
		t.Fatalf("split = %+v", d.blocks)
	}
}

// TestDocumentListDepthClamps: a loaded list item keeps its indent within 0–2.
func TestDocumentListDepthClamps(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{{Kind: domain.NoteBlockOrdered, Depth: 9, Text: "项"}})
	if d.blocks[0].Depth != domain.NoteListMaxDepth {
		t.Fatalf("depth = %d, want %d", d.blocks[0].Depth, domain.NoteListMaxDepth)
	}
}

// TestDocumentSetKindKeepsDepthOnlyBetweenLists: turning one list kind into the
// other keeps the indent; every conversion to or from prose and headings starts
// at the top level.
func TestDocumentSetKindKeepsDepthOnlyBetweenLists(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{{Kind: domain.NoteBlockBullet, Depth: 2, Text: "项"}})
	d.setKind(0, domain.NoteBlockOrdered, 0)
	if d.blocks[0].Kind != domain.NoteBlockOrdered || d.blocks[0].Depth != 2 {
		t.Fatalf("list to list = %+v", d.blocks[0])
	}
	d.setKind(0, domain.NoteBlockHeading, 3)
	if d.blocks[0].Depth != 0 || d.blocks[0].Level != 3 {
		t.Fatalf("list to heading = %+v", d.blocks[0])
	}
	d.setKind(0, domain.NoteBlockBullet, 0)
	if d.blocks[0].Depth != 0 {
		t.Fatalf("heading to list should start at the top: %+v", d.blocks[0])
	}
}

// TestDocumentRelabelKeepsTheComposition: a save returns the blocks the editor
// already holds, so relabelling them must not end an input method's preedit.
func TestDocumentRelabelKeepsTheComposition(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: "首板未"}})
	d.editor.MoveTo(3, false)
	d.applyText(window.TextEvent{
		Kind: window.TextSetMarked, Text: "ashi",
		MarkedSelection: window.TextRange{Start: 4, End: 4},
	})
	if !d.editor.CompositionActive() {
		t.Fatal("the preedit should be a composition")
	}
	d.relabel(d.noteBlocks("note"))
	if !d.editor.CompositionActive() {
		t.Fatalf("the save ended the composition: %q", d.editor.String())
	}
	checkDocument(t, &d)
}

// TestDocumentRelabelKeepsTheSelection: an autosave landing while the user has a
// selection must leave that selection where it is.
func TestDocumentRelabelKeepsTheSelection(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: "中文正文"}})
	d.editor.SetSelection(text.Range{Start: 1, End: 3})
	d.relabel(d.noteBlocks("note"))
	if got := d.editor.Selection(); got != (text.Range{Start: 1, End: 3}) {
		t.Fatalf("the save moved the selection to %+v", got)
	}
}

// newLinkedDocument loads one prose block with two links on it.
func newLinkedDocument(t *testing.T) *document {
	t.Helper()
	d := &document{}
	d.load([]domain.NoteBlock{{
		Kind: domain.NoteBlockText,
		Text: "看这一段文字",
		Marks: []domain.NoteMark{
			linkMark(3, 6, "https://a"),
			linkMark(6, 9, "https://b"),
		},
	}})
	return d
}

// TestDocumentSetLinkReplacesOverlap: a new link over part of an old one takes
// the old link's whole text, and two neighbours with one address become one link.
func TestDocumentSetLinkReplacesOverlap(t *testing.T) {
	d := newLinkedDocument(t)
	if !d.setLink(0, 3, 9, "https://c") {
		t.Fatal("setLink refused a real range")
	}
	want := []domain.NoteMark{linkMark(3, 9, "https://c")}
	if links := linkMarks(d.blocks[0]); len(links) != 1 || links[0] != want[0] {
		t.Fatalf("links = %+v, want %+v", links, want)
	}
	if !d.setLink(0, 9, 12, "https://c") {
		t.Fatal("setLink refused the second range")
	}
	links := linkMarks(d.blocks[0])
	if len(links) != 1 || links[0].Start != 3 || links[0].End != 12 {
		t.Fatalf("touching links with one address did not join: %+v", links)
	}
}

// TestDocumentSetLinkRefuses: empty, blank and code ranges are not links.
func TestDocumentSetLinkRefuses(t *testing.T) {
	d := newLinkedDocument(t)
	if d.setLink(0, 3, 3, "https://a") {
		t.Fatal("an empty range became a link")
	}
	spaced := &document{}
	spaced.load([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: "ab cd"}})
	if spaced.setLink(0, 2, 3, "https://a") {
		t.Fatal("a range of blanks became a link")
	}
	d.setKind(0, domain.NoteBlockCode, 0)
	if d.setLink(0, 0, 3, "https://a") {
		t.Fatal("a code block took a link")
	}
}

// TestDocumentSetLinkAnchor: a new anchor rewrites the text, keeps the address,
// shifts the links after it, and leaves the selection on the new anchor.
func TestDocumentSetLinkAnchor(t *testing.T) {
	d := newLinkedDocument(t)
	if !d.rewriteLink(0, 0, "东西", "https://a") {
		t.Fatal("rewriteLink refused a real link")
	}
	if got := d.blocks[0].Text; got != "看东西一段文字" {
		t.Fatalf("text = %q", got)
	}
	links := linkMarks(d.blocks[0])
	if len(links) != 2 || links[0] != linkMark(3, 9, "https://a") || links[1] != linkMark(9, 12, "https://b") {
		t.Fatalf("links = %+v", links)
	}
	selection := d.editor.Selection()
	if selection.Start != 1 || selection.End != 3 {
		t.Fatalf("selection = %+v, want the new anchor selected", selection)
	}
}

// TestDocumentRemoveAndDeleteLink: 转换为文本 keeps the words, 删除 takes them.
func TestDocumentRemoveAndDeleteLink(t *testing.T) {
	d := newLinkedDocument(t)
	if !d.removeLink(0, 0) {
		t.Fatal("removeLink refused a real link")
	}
	if got := d.blocks[0].Text; got != "看这一段文字" {
		t.Fatalf("removeLink changed the text: %q", got)
	}
	if links := linkMarks(d.blocks[0]); len(links) != 1 || links[0].Start != 6 {
		t.Fatalf("links after removeLink = %+v", links)
	}
	if !d.deleteLink(0, 0) {
		t.Fatal("deleteLink refused a real link")
	}
	// The remaining link is the one at 6..9, now deleted together with 一.
	if got, want := d.blocks[0].Text, "看这段文字"; got != want {
		t.Fatalf("text after deleteLink = %q, want %q", got, want)
	}
	if links := linkMarks(d.blocks[0]); len(links) != 0 {
		t.Fatalf("links after deleteLink = %+v", links)
	}
}

// TestDocumentSnapOutOfLinks: a caret inside a link goes to the nearer end.
func TestDocumentSnapOutOfLinks(t *testing.T) {
	d := newLinkedDocument(t)
	// The link covers bytes 3..6; offsets 4 and 5 are inside it.
	if got := d.snapOutOfLinks(4); got != 3 {
		t.Fatalf("offset 4 snapped to %d, want 3", got)
	}
	if got := d.snapOutOfLinks(5); got != 6 {
		t.Fatalf("offset 5 snapped to %d, want 6", got)
	}
	if got := d.snapOutOfLinks(3); got != 3 {
		t.Fatalf("offset 3 sits at the link's start and must stay: %d", got)
	}
	if got := d.snapOutOfLinks(6); got != 6 {
		t.Fatalf("offset 6 sits at the link's end and must stay: %d", got)
	}
}
