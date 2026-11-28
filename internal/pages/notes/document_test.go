package notes

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/text"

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

	// Split: the text gains a line, then the page adds the block for it.
	d.editor.MoveTo(1, false)
	d.editor.Insert("\n")
	d.sync()
	d.insert(1, domain.NoteBlock{Kind: domain.NoteBlockText})
	d.commit()
	checkDocument(t, &d)
	if len(d.blocks) != 2 || d.editor.String() != "a\nb" {
		t.Fatalf("split = %d blocks / %q", len(d.blocks), d.editor.String())
	}

	// Merge: drop the second block and join its line back.
	d.remove(1)
	d.editor.ReplaceRange(text.Range{Start: 1, End: 2}, "")
	d.sync()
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
