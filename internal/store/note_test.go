package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"transactions/internal/domain"
)

// testNoteFolder creates one folder under the root for the note tests.
func testNoteFolder(t *testing.T, workspace *Workspace, name string) domain.NoteNode {
	t.Helper()
	folder, err := workspace.CreateNoteNode(context.Background(), "", domain.NoteKindFolder, name)
	if err != nil {
		t.Fatalf("CreateNoteNode(folder): %v", err)
	}
	return folder
}

func TestNotesTreeCreateMoveAndOrder(t *testing.T) {
	ctx := context.Background()
	workspace := testWorkspace(t)
	folder := testNoteFolder(t, workspace, "工作")

	first, err := workspace.CreateNoteNode(ctx, folder.ID, domain.NoteKindNote, "周会")
	if err != nil {
		t.Fatalf("CreateNoteNode(note): %v", err)
	}
	second, err := workspace.CreateNoteNode(ctx, folder.ID, domain.NoteKindNote, "")
	if err != nil {
		t.Fatalf("CreateNoteNode(second note): %v", err)
	}
	child, err := workspace.CreateNoteNode(ctx, folder.ID, domain.NoteKindFolder, "归档")
	if err != nil {
		t.Fatalf("CreateNoteNode(child folder): %v", err)
	}

	tree, err := workspace.NoteTree(ctx)
	if err != nil {
		t.Fatalf("NoteTree: %v", err)
	}
	if len(tree) != 4 {
		t.Fatalf("tree has %d nodes, want 4: %+v", len(tree), tree)
	}
	children := map[string]domain.NoteNode{}
	for _, node := range tree {
		children[node.ID] = node
	}
	if children[first.ID].SortOrder != 0 || children[second.ID].SortOrder != 1 || children[child.ID].SortOrder != 2 {
		t.Fatalf("creation order is not 0,1,2: %+v", tree)
	}

	// A note starts with one empty text block, so the editor always has a place.
	note, err := workspace.Note(ctx, first.ID)
	if err != nil {
		t.Fatalf("Note: %v", err)
	}
	if len(note.Blocks) != 1 || note.Blocks[0].Kind != domain.NoteBlockText || note.Blocks[0].Text != "" {
		t.Fatalf("a new note should hold one empty text block: %+v", note.Blocks)
	}

	// Moving to position 0 puts the folder at the top of its siblings.
	if err := workspace.MoveNoteNode(ctx, child.ID, folder.ID, 0); err != nil {
		t.Fatalf("MoveNoteNode: %v", err)
	}
	tree, err = workspace.NoteTree(ctx)
	if err != nil {
		t.Fatalf("NoteTree after move: %v", err)
	}
	for _, node := range tree {
		if node.ID == child.ID && node.SortOrder != 0 {
			t.Fatalf("moved node sort order = %d, want 0", node.SortOrder)
		}
		if node.ID == first.ID && node.SortOrder != 1 {
			t.Fatalf("first note sort order = %d, want 1", node.SortOrder)
		}
	}

	// A note cannot live at the root; a folder cannot move into its own subtree.
	if _, err := workspace.CreateNoteNode(ctx, "", domain.NoteKindNote, "根级笔记"); err == nil {
		t.Fatal("root-level note was accepted")
	}
	if err := workspace.MoveNoteNode(ctx, folder.ID, child.ID, 0); err == nil {
		t.Fatal("a folder moved into its own subtree")
	}
	if err := workspace.MoveNoteNode(ctx, first.ID, second.ID, 0); err == nil {
		t.Fatal("a note was used as a parent")
	}
}

func TestNotesSaveBlocksDiff(t *testing.T) {
	ctx := context.Background()
	workspace := testWorkspace(t)
	folder := testNoteFolder(t, workspace, "工作")
	node, err := workspace.CreateNoteNode(ctx, folder.ID, domain.NoteKindNote, "")
	if err != nil {
		t.Fatalf("CreateNoteNode: %v", err)
	}
	note, err := workspace.Note(ctx, node.ID)
	if err != nil {
		t.Fatalf("Note: %v", err)
	}
	first := note.Blocks[0]

	saved, err := workspace.SaveNote(ctx, domain.Note{
		Node: domain.NoteNode{ID: node.ID, Title: "第一篇"},
		Blocks: []domain.NoteBlock{
			{ID: first.ID, Kind: domain.NoteBlockHeading, Level: 9, Text: "标题"},
			{Kind: domain.NoteBlockText, Text: "正文"},
			{Kind: domain.NoteBlockImage, ImagePath: "notes/x/a.png", ImageWidth: 400, ImageHeight: 300, ImageScale: 0.5},
			{Kind: domain.NoteBlockCode, Language: "GO ", Text: "package main\n"},
		},
	})
	if err != nil {
		t.Fatalf("SaveNote: %v", err)
	}
	if saved.Node.Title != "第一篇" {
		t.Fatalf("title = %q", saved.Node.Title)
	}
	if len(saved.Blocks) != 4 {
		t.Fatalf("blocks = %d, want 4: %+v", len(saved.Blocks), saved.Blocks)
	}
	if saved.Blocks[0].Level != domain.NoteHeadingMaxLevel {
		t.Fatalf("heading level = %d, want it clamped to 5", saved.Blocks[0].Level)
	}
	if saved.Blocks[1].ID == "" || saved.Blocks[2].ID == "" {
		t.Fatalf("new blocks need ids: %+v", saved.Blocks)
	}
	if saved.Blocks[1].SortOrder != 1 || saved.Blocks[2].SortOrder != 2 || saved.Blocks[3].SortOrder != 3 {
		t.Fatalf("sort orders = %+v", saved.Blocks)
	}
	// The picture's share of the text column is a real column of its own: it comes back
	// from the database as it went in.
	if saved.Blocks[2].ImageScale != 0.5 {
		t.Fatalf("image scale = %v, want 0.5 back from the database", saved.Blocks[2].ImageScale)
	}
	if saved.Blocks[3].Language != domain.NoteLanguageGo || saved.Blocks[3].Text != "package main\n" {
		t.Fatalf("code block = %+v", saved.Blocks[3])
	}

	// Dropping the image block deletes its row; the rest is updated in place.
	again, err := workspace.SaveNote(ctx, domain.Note{
		Node: domain.NoteNode{ID: node.ID, Title: "第一篇"},
		Blocks: []domain.NoteBlock{
			{ID: saved.Blocks[0].ID, Kind: domain.NoteBlockHeading, Level: 2, Text: "标题"},
			{ID: saved.Blocks[1].ID, Kind: domain.NoteBlockText, Text: "正文改了"},
		},
	})
	if err != nil {
		t.Fatalf("SaveNote again: %v", err)
	}
	if len(again.Blocks) != 2 {
		t.Fatalf("blocks after delete = %d, want 2", len(again.Blocks))
	}
	if again.Blocks[0].ID != saved.Blocks[0].ID || again.Blocks[1].Text != "正文改了" {
		t.Fatalf("second save = %+v", again.Blocks)
	}
	if _, err := workspace.db.Exec("SELECT COUNT(*) FROM note_block WHERE note_id = ?", node.ID); err != nil {
		t.Fatalf("count blocks: %v", err)
	}
	var count int
	if err := workspace.db.QueryRow("SELECT COUNT(*) FROM note_block WHERE note_id = ?", node.ID).Scan(&count); err != nil {
		t.Fatalf("count blocks: %v", err)
	}
	if count != 2 {
		t.Fatalf("note_block rows = %d, want 2", count)
	}

	// An empty block list still leaves one text block.
	empty, err := workspace.SaveNote(ctx, domain.Note{Node: domain.NoteNode{ID: node.ID}})
	if err != nil {
		t.Fatalf("SaveNote empty: %v", err)
	}
	if len(empty.Blocks) != 1 || empty.Blocks[0].Kind != domain.NoteBlockText {
		t.Fatalf("empty save = %+v", empty.Blocks)
	}
}

// TestNotesSaveListDepth: a list block's indent is stored beside its kind, and an
// out-of-range depth is clamped the way a heading level is.
func TestNotesSaveListDepth(t *testing.T) {
	ctx := context.Background()
	workspace := testWorkspace(t)
	folder := testNoteFolder(t, workspace, "工作")
	node, err := workspace.CreateNoteNode(ctx, folder.ID, domain.NoteKindNote, "")
	if err != nil {
		t.Fatalf("CreateNoteNode: %v", err)
	}
	if _, err := workspace.SaveNote(ctx, domain.Note{
		Node: domain.NoteNode{ID: node.ID},
		Blocks: []domain.NoteBlock{
			{Kind: domain.NoteBlockOrdered, Depth: 0, Text: "第一项"},
			{Kind: domain.NoteBlockBullet, Depth: 9, Text: "子项"},
		},
	}); err != nil {
		t.Fatalf("SaveNote: %v", err)
	}
	note, err := workspace.Note(ctx, node.ID)
	if err != nil {
		t.Fatalf("Note: %v", err)
	}
	if len(note.Blocks) != 2 ||
		note.Blocks[0].Kind != domain.NoteBlockOrdered || note.Blocks[0].Depth != 0 ||
		note.Blocks[1].Kind != domain.NoteBlockBullet || note.Blocks[1].Depth != domain.NoteListMaxDepth {
		t.Fatalf("list blocks = %+v", note.Blocks)
	}
}

func TestNotesDeleteSubtreeAndExpanded(t *testing.T) {
	ctx := context.Background()
	workspace := testWorkspace(t)
	folder := testNoteFolder(t, workspace, "工作")
	child, err := workspace.CreateNoteNode(ctx, folder.ID, domain.NoteKindFolder, "归档")
	if err != nil {
		t.Fatalf("CreateNoteNode(child): %v", err)
	}
	note, err := workspace.CreateNoteNode(ctx, child.ID, domain.NoteKindNote, "记录")
	if err != nil {
		t.Fatalf("CreateNoteNode(note): %v", err)
	}
	if _, err := workspace.SaveNote(ctx, domain.Note{
		Node: domain.NoteNode{ID: note.ID},
		Blocks: []domain.NoteBlock{
			{Kind: domain.NoteBlockImage, ImagePath: "notes/a/a.png", ImageWidth: 1, ImageHeight: 1},
			{Kind: domain.NoteBlockText, Text: "正文"},
		},
	}); err != nil {
		t.Fatalf("SaveNote: %v", err)
	}

	if err := workspace.SetNoteNodeExpanded(ctx, folder.ID, true); err != nil {
		t.Fatalf("SetNoteNodeExpanded: %v", err)
	}
	tree, _ := workspace.NoteTree(ctx)
	found := false
	for _, node := range tree {
		if node.ID == folder.ID && node.Expanded {
			found = true
		}
	}
	if !found {
		t.Fatal("folder did not keep its expanded state")
	}

	deleted, err := workspace.DeleteNoteNode(ctx, folder.ID)
	if err != nil {
		t.Fatalf("DeleteNoteNode: %v", err)
	}
	if len(deleted.NoteIDs) != 1 || deleted.NoteIDs[0] != note.ID {
		t.Fatalf("deleted notes = %+v", deleted.NoteIDs)
	}
	if len(deleted.ImagePaths) != 1 || deleted.ImagePaths[0] != "notes/a/a.png" {
		t.Fatalf("deleted image paths = %+v", deleted.ImagePaths)
	}
	tree, _ = workspace.NoteTree(ctx)
	if len(tree) != 0 {
		t.Fatalf("tree after delete = %+v", tree)
	}
	var blocks int
	if err := workspace.db.QueryRow("SELECT COUNT(*) FROM note_block").Scan(&blocks); err != nil {
		t.Fatalf("count blocks: %v", err)
	}
	if blocks != 0 {
		t.Fatalf("note_block rows after delete = %d, want 0", blocks)
	}

	if _, err := workspace.DeleteNoteNode(ctx, folder.ID); err == nil {
		t.Fatal("deleting a missing node was accepted")
	}
	if _, err := workspace.Note(ctx, note.ID); err == nil {
		t.Fatal("a deleted note was readable")
	}
}

// TestNotesFoldersExpandAtOnce drives the tree's 展开全部 / 收起全部 command: one
// statement opens or closes every folder, and a note's stored state is left as
// it was.
func TestNotesFoldersExpandAtOnce(t *testing.T) {
	ctx := context.Background()
	workspace := testWorkspace(t)
	outer := testNoteFolder(t, workspace, "工作")
	inner, err := workspace.CreateNoteNode(ctx, outer.ID, domain.NoteKindFolder, "归档")
	if err != nil {
		t.Fatalf("CreateNoteNode: %v", err)
	}
	if err := workspace.SetNoteFoldersExpanded(ctx, true); err != nil {
		t.Fatalf("SetNoteFoldersExpanded(true): %v", err)
	}
	states := func() map[string]bool {
		tree, err := workspace.NoteTree(ctx)
		if err != nil {
			t.Fatalf("NoteTree: %v", err)
		}
		expanded := map[string]bool{}
		for _, node := range tree {
			if node.Kind == domain.NoteKindFolder {
				expanded[node.ID] = node.Expanded
			}
		}
		return expanded
	}
	if got := states(); !got[outer.ID] || !got[inner.ID] {
		t.Fatalf("after 展开全部 = %+v, want both folders open", got)
	}
	if err := workspace.SetNoteFoldersExpanded(ctx, false); err != nil {
		t.Fatalf("SetNoteFoldersExpanded(false): %v", err)
	}
	if got := states(); got[outer.ID] || got[inner.ID] {
		t.Fatalf("after 收起全部 = %+v, want both folders closed", got)
	}
}

func TestNotesRenameAndLastNote(t *testing.T) {
	ctx := context.Background()
	workspace := testWorkspace(t)
	folder := testNoteFolder(t, workspace, "工作")
	note, err := workspace.CreateNoteNode(ctx, folder.ID, domain.NoteKindNote, "")
	if err != nil {
		t.Fatalf("CreateNoteNode: %v", err)
	}

	if err := workspace.RenameNoteNode(ctx, note.ID, "  改名  "); err != nil {
		t.Fatalf("RenameNoteNode: %v", err)
	}
	read, err := workspace.Note(ctx, note.ID)
	if err != nil {
		t.Fatalf("Note: %v", err)
	}
	if read.Node.Title != "改名" {
		t.Fatalf("title = %q, want trimmed", read.Node.Title)
	}
	if err := workspace.RenameNoteNode(ctx, "missing", "x"); err == nil {
		t.Fatal("renaming a missing node was accepted")
	}

	if got, err := workspace.LastNoteID(ctx); err != nil || got != "" {
		t.Fatalf("LastNoteID before any save = %q, %v", got, err)
	}
	if err := workspace.SetLastNoteID(ctx, note.ID); err != nil {
		t.Fatalf("SetLastNoteID: %v", err)
	}
	if got, err := workspace.LastNoteID(ctx); err != nil || got != note.ID {
		t.Fatalf("LastNoteID = %q, %v", got, err)
	}
	// A deleted note is not reported as the last one.
	if _, err := workspace.DeleteNoteNode(ctx, note.ID); err != nil {
		t.Fatalf("DeleteNoteNode: %v", err)
	}
	if got, err := workspace.LastNoteID(ctx); err != nil || got != "" {
		t.Fatalf("LastNoteID after delete = %q, %v", got, err)
	}
}

// TestNotesRailWidthIsRemembered stores the width the user dragged the divider
// to: unset reads as zero, a stored width comes back, and a value that is not a
// width reads as unset rather than as a pane of no width. The tree's visibility
// rides the same app_meta mechanism, as does the outline's open state.
func TestNotesRailWidthIsRemembered(t *testing.T) {
	ctx := context.Background()
	workspace := testWorkspace(t)
	if got, err := workspace.NoteRailWidth(ctx); err != nil || got != 0 {
		t.Fatalf("NoteRailWidth before any drag = %v, %v", got, err)
	}
	if err := workspace.SetNoteRailWidth(ctx, 342.5); err != nil {
		t.Fatalf("SetNoteRailWidth: %v", err)
	}
	if got, err := workspace.NoteRailWidth(ctx); err != nil || got != 342.5 {
		t.Fatalf("NoteRailWidth = %v, %v", got, err)
	}
	if err := workspace.SetNoteRailWidth(ctx, 0); err == nil {
		t.Fatal("a zero width was stored")
	}
	if _, err := workspace.db.ExecContext(ctx,
		"UPDATE app_meta SET value = 'wide' WHERE key = 'note_rail_width'"); err != nil {
		t.Fatalf("corrupt the width: %v", err)
	}
	if got, err := workspace.NoteRailWidth(ctx); err != nil || got != 0 {
		t.Fatalf("NoteRailWidth of a corrupt value = %v, %v", got, err)
	}

	if hidden, err := workspace.NoteRailHidden(ctx); err != nil || hidden {
		t.Fatalf("NoteRailHidden before any hide = %v, %v", hidden, err)
	}
	if err := workspace.SetNoteRailHidden(ctx, true); err != nil {
		t.Fatalf("SetNoteRailHidden(true): %v", err)
	}
	if hidden, err := workspace.NoteRailHidden(ctx); err != nil || !hidden {
		t.Fatalf("NoteRailHidden = %v, %v", hidden, err)
	}
	if err := workspace.SetNoteRailHidden(ctx, false); err != nil {
		t.Fatalf("SetNoteRailHidden(false): %v", err)
	}
	if hidden, err := workspace.NoteRailHidden(ctx); err != nil || hidden {
		t.Fatalf("NoteRailHidden after showing again = %v, %v", hidden, err)
	}

	// The outline rail is closed until a workspace stores that it was opened.
	if open, err := workspace.NoteOutlineOpen(ctx); err != nil || open {
		t.Fatalf("NoteOutlineOpen before it was opened = %v, %v", open, err)
	}
	if err := workspace.SetNoteOutlineOpen(ctx, true); err != nil {
		t.Fatalf("SetNoteOutlineOpen(true): %v", err)
	}
	if open, err := workspace.NoteOutlineOpen(ctx); err != nil || !open {
		t.Fatalf("NoteOutlineOpen = %v, %v", open, err)
	}
	if err := workspace.SetNoteOutlineOpen(ctx, false); err != nil {
		t.Fatalf("SetNoteOutlineOpen(false): %v", err)
	}
	if open, err := workspace.NoteOutlineOpen(ctx); err != nil || open {
		t.Fatalf("NoteOutlineOpen after closing = %v, %v", open, err)
	}
}

// TestNotesSaveMarks: a block's inline formats are saved with it and read back in
// order — links and bold runs are one list now — the offsets are fitted to the text
// on the way in, and a block that cannot hold words drops them.
func TestNotesSaveMarks(t *testing.T) {
	ctx := context.Background()
	workspace := testWorkspace(t)
	folder := testNoteFolder(t, workspace, "工作")
	node, err := workspace.CreateNoteNode(ctx, folder.ID, domain.NoteKindNote, "")
	if err != nil {
		t.Fatalf("CreateNoteNode: %v", err)
	}
	if _, err := workspace.SaveNote(ctx, domain.Note{
		Node: domain.NoteNode{ID: node.ID},
		Blocks: []domain.NoteBlock{
			{Kind: domain.NoteBlockText, Text: "看这一段文字", Marks: []domain.NoteMark{
				{Kind: domain.MarkBold, Start: 0, End: 6},
				{Kind: domain.MarkLink, Start: 3, End: 9, Target: "https://example.com/a"},
				{Kind: domain.MarkLink, Start: 9, End: 99, Target: "https://example.com/b"},
				{Kind: "underline", Start: 0, End: 3},
			}},
			{Kind: domain.NoteBlockHeading, Level: 2, Text: "标题", Marks: []domain.NoteMark{
				{Kind: domain.MarkLink, Start: 3, End: 6},
			}},
			{Kind: domain.NoteBlockCode, Text: "x := 1", Marks: []domain.NoteMark{
				{Kind: domain.MarkBold, Start: 0, End: 1},
			}},
		},
	}); err != nil {
		t.Fatalf("SaveNote: %v", err)
	}
	note, err := workspace.Note(ctx, node.ID)
	if err != nil {
		t.Fatalf("Note: %v", err)
	}
	if len(note.Blocks) != 3 {
		t.Fatalf("blocks = %+v", note.Blocks)
	}
	wantProse := []domain.NoteMark{
		{Kind: domain.MarkBold, Start: 0, End: 6},
		{Kind: domain.MarkLink, Start: 3, End: 9, Target: "https://example.com/a"},
		{Kind: domain.MarkLink, Start: 9, End: 18, Target: "https://example.com/b"},
	}
	if !sameNoteMarks(note.Blocks[0].Marks, wantProse) {
		t.Fatalf("prose marks = %+v, want %+v", note.Blocks[0].Marks, wantProse)
	}
	if !sameNoteMarks(note.Blocks[1].Marks, []domain.NoteMark{{Kind: domain.MarkLink, Start: 3, End: 6}}) {
		t.Fatalf("heading marks = %+v, want the link with no address yet", note.Blocks[1].Marks)
	}
	if len(note.Blocks[2].Marks) != 0 {
		t.Fatalf("a code block kept marks: %+v", note.Blocks[2].Marks)
	}
	// Editing the marks rewrites them; removing a block takes its column with it.
	blocks := note.Blocks
	blocks[0].Marks = []domain.NoteMark{{Kind: domain.MarkLink, Start: 0, End: 3, Target: "https://example.com/d"}}
	blocks = blocks[:2]
	if _, err := workspace.SaveNote(ctx, domain.Note{Node: domain.NoteNode{ID: node.ID}, Blocks: blocks}); err != nil {
		t.Fatalf("SaveNote(rewrite): %v", err)
	}
	note, err = workspace.Note(ctx, node.ID)
	if err != nil {
		t.Fatalf("Note(rewrite): %v", err)
	}
	if len(note.Blocks) != 2 || !sameNoteMarks(note.Blocks[0].Marks,
		[]domain.NoteMark{{Kind: domain.MarkLink, Start: 0, End: 3, Target: "https://example.com/d"}}) {
		t.Fatalf("rewritten marks = %+v", note.Blocks[0].Marks)
	}
	// A mark lives in its block's own column now: rewriting one block rewrites its
	// list and leaving another alone leaves its list alone.
	if marks := noteMarksOf(t, workspace, note.Blocks[0].ID); !strings.Contains(marks, "https://example.com/d") {
		t.Fatalf("the rewritten block's marks = %q", marks)
	}
	if marks := noteMarksOf(t, workspace, note.Blocks[1].ID); !strings.Contains(marks, `"kind":"link"`) {
		t.Fatalf("the untouched block kept no link: %q", marks)
	}
	db, err := workspace.dbHandle()
	if err != nil {
		t.Fatalf("dbHandle: %v", err)
	}
	for _, table := range []string{"note_block_link", "note_block_strong"} {
		if gone, err := tableExists(db, table); err != nil || gone {
			t.Fatalf("%s should be gone: gone=%v err=%v", table, gone, err)
		}
	}
}

// noteMarksOf reads one block's marks column: the one place a mark lives.
func noteMarksOf(t *testing.T, workspace *Workspace, blockID string) string {
	t.Helper()
	db, err := workspace.dbHandle()
	if err != nil {
		t.Fatalf("dbHandle: %v", err)
	}
	var marks string
	if err := db.QueryRow("SELECT marks FROM note_block WHERE id = ?", blockID).Scan(&marks); err != nil {
		t.Fatalf("read marks: %v", err)
	}
	return marks
}

// TestNotesMarksMigrateTheTwoTables: a workspace still holding the link and bold
// rows gains one marks column and loses both tables, without losing a range or an
// address.
func TestNotesMarksMigrateTheTwoTables(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "transactions.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := applyPragmas(db); err != nil {
		t.Fatal(err)
	}
	// Everything up to the two old format tables; version 11 adds the column.
	if err := applyMigrations(db, path, migrations[:10], 0); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		"INSERT INTO note_node (id, parent_id, kind, title, sort_order, expanded, created_at, updated_at) " +
			"VALUES ('n1', '', 'note', '旧笔记', 0, 0, 1, 1)",
		"INSERT INTO note_block (id, note_id, kind, level, depth, text, image_path, image_width, image_height, " +
			"image_scale, language, sort_order, created_at, updated_at) " +
			"VALUES ('b1', 'n1', 'text', 0, 0, '看这一段文字里的链接', '', 0, 0, 1, '', 0, 1, 1)",
		"INSERT INTO note_block_link (block_id, start_offset, end_offset, target, sort_order) " +
			"VALUES ('b1', 3, 12, 'https://example.com/a', 0)",
		"INSERT INTO note_block_strong (block_id, start_offset, end_offset, sort_order) VALUES ('b1', 0, 6, 0)",
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed v10: %v", err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	workspace, err := Open(directory)
	if err != nil {
		t.Fatalf("Open after v10: %v", err)
	}
	defer workspace.Close()
	note, err := workspace.Note(context.Background(), "n1")
	if err != nil {
		t.Fatalf("Note: %v", err)
	}
	if len(note.Blocks) != 1 {
		t.Fatalf("blocks = %+v", note.Blocks)
	}
	block := note.Blocks[0]
	want := []domain.NoteMark{
		{Kind: domain.MarkBold, Start: 0, End: 6},
		{Kind: domain.MarkLink, Start: 3, End: 12, Target: "https://example.com/a"},
	}
	if !sameNoteMarks(block.Marks, want) {
		t.Fatalf("marks after the migration = %+v, want %+v", block.Marks, want)
	}
	if marks := noteMarksOf(t, workspace, "b1"); !strings.Contains(marks, `"kind":"bold"`) ||
		!strings.Contains(marks, `"kind":"link"`) {
		t.Fatalf("the column holds one kind only: %q", marks)
	}
	handle, err := workspace.dbHandle()
	if err != nil {
		t.Fatalf("dbHandle: %v", err)
	}
	for _, table := range []string{"note_block_link", "note_block_strong"} {
		if gone, err := tableExists(handle, table); err != nil || gone {
			t.Fatalf("%s should be gone: gone=%v err=%v", table, gone, err)
		}
	}
}
