package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"

	"transactions/internal/domain"
)

func TestExportNoteAsksForAPathAndWritesTheFormat(t *testing.T) {
	_, model := open(t)
	destination := filepath.Join(t.TempDir(), "导出测试.md")
	var options app.SaveFileOptions
	model.pickSaveFile = func(got app.SaveFileOptions) (string, error) {
		options = got
		return destination, nil
	}
	note := domain.Note{
		Node: domain.NoteNode{ID: "note", Kind: domain.NoteKindNote, Title: "导出测试"},
		Blocks: []domain.NoteBlock{
			{Kind: domain.NoteBlockText, Text: "正文"},
		},
	}
	path, err := model.exportNote(note, domain.NoteExportMarkdown)
	if err != nil {
		t.Fatal(err)
	}
	if path != destination {
		t.Fatalf("export path = %q, want %q", path, destination)
	}
	if options.Title != "导出笔记" || options.SuggestedName != "导出测试.md" ||
		options.DefaultExtension != "md" || len(options.Filters) != 1 ||
		options.Filters[0].Pattern != "*.md" {
		t.Fatalf("save dialog options = %+v", options)
	}
	data, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "# 导出测试\n\n正文\n\n" {
		t.Fatalf("exported Markdown = %q", data)
	}
}

func TestExportNoteCancelWritesNothing(t *testing.T) {
	_, model := open(t)
	model.pickSaveFile = func(app.SaveFileOptions) (string, error) {
		return "", app.ErrCanceled
	}
	note := domain.Note{
		Node: domain.NoteNode{ID: "note", Kind: domain.NoteKindNote, Title: "导出测试"},
	}
	path, err := model.exportNote(note, domain.NoteExportPDF)
	if err != nil || path != "" {
		t.Fatalf("canceled export = %q, %v", path, err)
	}
}

func TestExportNoteReportsAWriteFailure(t *testing.T) {
	_, model := open(t)
	destination := filepath.Join(t.TempDir(), "does-not-exist", "note.md")
	model.pickSaveFile = func(app.SaveFileOptions) (string, error) {
		return destination, nil
	}
	note := domain.Note{
		Node: domain.NoteNode{ID: "note", Kind: domain.NoteKindNote, Title: "导出测试"},
	}
	_, err := model.exportNote(note, domain.NoteExportMarkdown)
	if err == nil || !strings.Contains(err.Error(), "导出笔记失败") {
		t.Fatalf("export error = %v", err)
	}
}
