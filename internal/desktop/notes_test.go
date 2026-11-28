package desktop

import (
	"context"
	"testing"

	"transactions/internal/domain"
	storepkg "transactions/internal/store"
)

// TestNotesFeatureSwitchHidesTheSection turns 笔记 off in settings and checks the
// navigation loses the section.
func TestNotesFeatureSwitchHidesTheSection(t *testing.T) {
	driver, _ := open(t)
	click(t, driver, "设置")
	click(t, driver, "笔记功能开关")
	if hasControl(driver, "笔记") {
		t.Fatal("笔记 is still in the navigation after being switched off")
	}
}

// noteDraftByTitle reads one note out of a workspace by its title.
func noteDraftByTitle(t *testing.T, workspace *storepkg.Workspace, title string) domain.Note {
	t.Helper()
	ctx := context.Background()
	nodes, err := workspace.NoteTree(ctx)
	if err != nil {
		t.Fatalf("NoteTree: %v", err)
	}
	for _, node := range nodes {
		if node.Kind != domain.NoteKindNote || node.Title != title {
			continue
		}
		note, err := workspace.Note(ctx, node.ID)
		if err != nil {
			t.Fatalf("Note: %v", err)
		}
		return note
	}
	t.Fatalf("no note titled %q", title)
	return domain.Note{}
}

// TestNotesLeavingTheSectionSavesTheDraft leaves 笔记 for 记账 without waiting
// for the autosave: the section's Leave capability writes the draft.
func TestNotesLeavingTheSectionSavesTheDraft(t *testing.T) {
	driver, model := open(t)
	click(t, driver, "笔记")
	click(t, driver, "新建笔记")
	if err := driver.Type("离开保存"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("还没存"); err != nil {
		t.Fatal(err)
	}

	click(t, driver, "记账")
	note := noteDraftByTitle(t, model.workspace, "离开保存")
	if len(note.Blocks) != 1 || note.Blocks[0].Text != "还没存" {
		t.Fatalf("saved blocks = %+v", note.Blocks)
	}
}

// TestNotesSwitchingWorkspaceSavesTheDraft opens another workspace before the
// autosave: the note is written to the workspace that is still bound.
func TestNotesSwitchingWorkspaceSavesTheDraft(t *testing.T) {
	driver, model := open(t)
	old := model.workspace.Directory()
	click(t, driver, "笔记")
	click(t, driver, "新建笔记")
	if err := driver.Type("换工作空间"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("也要保存"); err != nil {
		t.Fatal(err)
	}

	if err := model.openWorkspace(t.TempDir()); err != nil {
		t.Fatalf("openWorkspace: %v", err)
	}
	workspace, err := storepkg.Open(old)
	if err != nil {
		t.Fatalf("reopen old workspace: %v", err)
	}
	defer workspace.Close()
	note := noteDraftByTitle(t, workspace, "换工作空间")
	if len(note.Blocks) != 1 || note.Blocks[0].Text != "也要保存" {
		t.Fatalf("saved blocks = %+v", note.Blocks)
	}
}
