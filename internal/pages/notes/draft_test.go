package notes

import (
	"testing"
	"time"

	"transactions/internal/domain"
)

// TestDraftUndoMergesByEditTime: keystrokes inside the window share one snapshot
// even when they land in different paint frames; a later edit opens a new one,
// and a structural step always does.
func TestDraftUndoMergesByEditTime(t *testing.T) {
	d := newDraft()
	now := time.Unix(0, 0)
	d.clock = func() time.Time { return now }
	d.document.load([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: "a"}})

	d.edit()
	d.edit()
	if len(d.history) != 1 {
		t.Fatalf("two quick edits = %d snapshots, want 1", len(d.history))
	}

	now = now.Add(historyGroup / 2)
	d.edit()
	if len(d.history) != 1 {
		t.Fatalf("an edit inside the window = %d snapshots, want 1", len(d.history))
	}

	now = now.Add(2 * historyGroup)
	d.edit()
	if len(d.history) != 2 {
		t.Fatalf("an edit past the window = %d snapshots, want 2", len(d.history))
	}

	d.step()
	if len(d.history) != 3 || d.histOpen {
		t.Fatalf("step = %d snapshots, open %v", len(d.history), d.histOpen)
	}
	if !d.undo() || len(d.history) != 2 {
		t.Fatalf("undo left %d snapshots", len(d.history))
	}
}

func TestDraftSaveState(t *testing.T) {
	d := newDraft()
	d.document.load([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: "a"}})
	if d.phase != saveSaved || d.dirty {
		t.Fatalf("new draft = %v/%v", d.phase, d.dirty)
	}
	d.touch()
	if d.phase != savePending || !d.dirty {
		t.Fatalf("touch = %v/%v", d.phase, d.dirty)
	}
	d.failed()
	if d.phase != saveFailed || !d.dirty {
		t.Fatalf("failed = %v/%v", d.phase, d.dirty)
	}
	d.saved([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: "a"}})
	if d.phase != saveSaved || d.dirty {
		t.Fatalf("saved = %v/%v", d.phase, d.dirty)
	}
}
