package notes

import (
	"context"
	"testing"

	"transactions/internal/domain"
)

// TestNoteEditSettlesEveryPartOfTheNote pins the one rule the edit module
// exists for: an edit records its undo step, keeps the block offsets and the
// caret in step, drops the cached layout, and marks the note dirty.
func TestNoteEditSettlesEveryPartOfTheNote(t *testing.T) {
	_, model, repo := newNotesPage(t)
	node, err := repo.CreateNoteNode(context.Background(), "", domain.NoteKindNote, "测试笔记")
	if err != nil {
		t.Fatal(err)
	}
	model.Reload()
	model.selectNode(node.ID)
	if model.selected == "" {
		t.Fatal("the harness opened no note")
	}
	model.draft.open()
	model.bodyLayout = bodyLayout{width: 640, value: "stale"}

	before := len(model.draft.history)
	model.edit(func() {
		model.draft.document.setBlockText(0, "改过的第一行")
	})

	if got := len(model.draft.history); got != before+1 {
		t.Fatalf("undo steps = %d, want %d", got, before+1)
	}
	if !model.draft.dirty {
		t.Fatal("an edit left the note clean")
	}
	if model.bodyLayout.width != 0 {
		t.Fatalf("the cached layout survived the edit: %+v", model.bodyLayout)
	}
	if model.draft.document.blocks[0].Text != "改过的第一行" {
		t.Fatalf("block text = %q", model.draft.document.blocks[0].Text)
	}
	if len(model.draft.document.starts) != len(model.draft.document.blocks) {
		t.Fatalf("block offsets = %v, blocks = %d", model.draft.document.starts, len(model.draft.document.blocks))
	}
}

// TestNoteTypeEditFoldsIntoTheOpenStep: typing edits share the open undo step
// instead of pushing one per keystroke.
func TestNoteTypeEditFoldsIntoTheOpenStep(t *testing.T) {
	_, model, repo := newNotesPage(t)
	node, err := repo.CreateNoteNode(context.Background(), "", domain.NoteKindNote, "测试笔记")
	if err != nil {
		t.Fatal(err)
	}
	model.Reload()
	model.selectNode(node.ID)
	model.draft.open()

	before := len(model.draft.history)
	model.typeEdit(func() {
		model.draft.document.setBlockText(0, "一")
	})
	first := len(model.draft.history)
	model.typeEdit(func() {
		model.draft.document.setBlockText(0, "一和二")
	})
	if first != before+1 {
		t.Fatalf("first typing edit pushed %d steps", first-before)
	}
	if got := len(model.draft.history); got != first {
		t.Fatalf("a second typing edit pushed another step: %d -> %d", first, got)
	}
	if model.draft.document.blocks[0].Text != "一和二" || !model.draft.dirty {
		t.Fatalf("typing edit did not settle: %+v", model.draft)
	}
	if model.draft.document.blocks[0].Kind != domain.NoteBlockText {
		t.Fatalf("typing edit changed the block kind: %+v", model.draft.document.blocks[0])
	}
}
