package notedoc

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"transactions/internal/domain"
)

func testNote() (domain.Note, map[string][]byte) {
	var imageBuffer bytes.Buffer
	picture := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			picture.Set(x, y, color.RGBA{R: 190, G: 40, B: 40, A: 255})
		}
	}
	_ = png.Encode(&imageBuffer, picture)
	imageBytes := imageBuffer.Bytes()
	text := "hello bold and strike and link"
	node := domain.NoteNode{
		ID: "note-1", Kind: domain.NoteKindNote, Title: "示例 笔记",
		CreatedAt: 1700000000, UpdatedAt: 1700003600,
	}
	blocks := []domain.NoteBlock{
		{Kind: domain.NoteBlockHeading, Level: 2, Text: "小节"},
		{Kind: domain.NoteBlockText, Text: text, Marks: []domain.NoteMark{
			{Kind: domain.MarkBold, Start: strings.Index(text, "bold"), End: strings.Index(text, "bold") + len("bold")},
			{Kind: domain.MarkStrike, Start: strings.Index(text, "strike"), End: strings.Index(text, "strike") + len("strike")},
			{Kind: domain.MarkLink, Start: strings.Index(text, "link"), End: strings.Index(text, "link") + len("link"), Target: "https://example.com/a b"},
		}},
		{Kind: domain.NoteBlockBullet, Depth: 0, Text: "第一条"},
		{Kind: domain.NoteBlockOrdered, Depth: 0, Text: "一"},
		{Kind: domain.NoteBlockOrdered, Depth: 1, Text: "子项"},
		{Kind: domain.NoteBlockOrdered, Depth: 0, Text: "二"},
		{Kind: domain.NoteBlockCode, Language: domain.NoteLanguageGo, Text: "package main\n\nfunc main() {}\n"},
		{Kind: domain.NoteBlockImage, ImagePath: "notes/note-1/dot.png", ImageWidth: 40, ImageHeight: 30, ImageScale: 0.5},
		{Kind: domain.NoteBlockDivider},
		{Kind: domain.NoteBlockText, Text: "末段"},
	}
	return domain.Note{Node: node, Blocks: blocks}, map[string][]byte{"notes/note-1/dot.png": imageBytes}
}

func testLoader(images map[string][]byte) ImageLoader {
	return func(relative string) ([]byte, error) {
		data, ok := images[relative]
		if !ok {
			return nil, errors.New("不存在")
		}
		return data, nil
	}
}

func TestBuildUsesTheOneDocumentModel(t *testing.T) {
	note, _ := testNote()
	doc := Build(note)
	if doc.Title != "示例 笔记" {
		t.Fatalf("title = %q", doc.Title)
	}
	if len(doc.Blocks) != len(note.Blocks) {
		t.Fatalf("blocks = %d, want %d", len(doc.Blocks), len(note.Blocks))
	}
	ordered := []int{}
	for _, block := range doc.Blocks {
		if block.Kind == domain.NoteBlockOrdered {
			ordered = append(ordered, block.Number)
		}
	}
	if len(ordered) != 3 || ordered[0] != 1 || ordered[1] != 1 || ordered[2] != 2 {
		t.Fatalf("ordered numbers = %v, want [1 1 2]", ordered)
	}
	text := doc.Blocks[1]
	if len(text.Runs) != 6 {
		t.Fatalf("runs = %+v, want six styled stretches", text.Runs)
	}
	if !text.Runs[1].Bold || !text.Runs[3].Strike || !text.Runs[5].Link ||
		text.Runs[5].Target != "https://example.com/a b" {
		t.Fatalf("runs = %+v", text.Runs)
	}
}

func TestMarkdownRendersEveryBlockAndMark(t *testing.T) {
	note, images := testNote()
	doc := Build(note)
	content, err := Markdown(doc, map[string]string{"notes/note-1/dot.png": "示例_files/dot.png"})
	if err != nil {
		t.Fatal(err)
	}
	want := "# 示例 笔记\n\n" +
		"## 小节\n\n" +
		"hello **bold** and ~~strike~~ and [link](https://example.com/a%20b)\n\n" +
		"- 第一条\n" +
		"1. 一\n" +
		"    1. 子项\n" +
		"2. 二\n\n" +
		"```go\npackage main\n\nfunc main() {}\n```\n\n" +
		"![](示例_files/dot.png)\n\n" +
		"---\n\n" +
		"末段\n\n"
	if string(content) != want {
		t.Fatalf("Markdown:\n%s\nwant:\n%s", content, want)
	}
	if len(images) != 1 {
		t.Fatal("fixture images changed")
	}
}

func TestExportWritesMarkdownWithRelativeImages(t *testing.T) {
	note, images := testNote()
	directory := t.TempDir()
	destination := filepath.Join(directory, "示例 笔记.md")
	if err := Export(destination, domain.NoteExportMarkdown, note, testLoader(images)); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(content, []byte("![](示例%20笔记_files/dot.png)")) {
		t.Fatalf("Markdown did not link the sidecar image:\n%s", content)
	}
	copied, err := os.ReadFile(filepath.Join(directory, "示例 笔记_files", "dot.png"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(copied, images["notes/note-1/dot.png"]) {
		t.Fatal("the Markdown image bytes changed")
	}
}

// TestMarkdownEscapesLiteralHTML keeps note text literal when it looks like
// HTML or an entity: the export must show those characters, not let the
// Markdown renderer consume them.
func TestMarkdownEscapesLiteralHTML(t *testing.T) {
	text := "<b>literal</b> &copy; 1 < 2"
	note := domain.Note{
		Node: domain.NoteNode{Title: "字面字符"},
		Blocks: []domain.NoteBlock{
			{Kind: domain.NoteBlockText, Text: text},
		},
	}
	content, err := Markdown(Build(note), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "# 字面字符\n\n\\<b>literal\\</b> \\&copy; 1 \\< 2\n\n"
	if string(content) != want {
		t.Fatalf("Markdown:\n%s\nwant:\n%s", content, want)
	}
}

// TestExportMarkdownReusesIdenticalImages exports the same note twice: the
// second pass reuses the image that is already beside the file, so a repeated
// save does not grow the sidecar folder.
func TestExportMarkdownReusesIdenticalImages(t *testing.T) {
	note, images := testNote()
	directory := t.TempDir()
	destination := filepath.Join(directory, "note.md")
	for range 2 {
		if err := Export(destination, domain.NoteExportMarkdown, note, testLoader(images)); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(directory, "note_files"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "dot.png" {
		t.Fatalf("sidecar entries = %v, want just dot.png", entries)
	}
}

// TestExportMarkdownLeavesExistingImagesAlone writes into a folder that
// already has a different dot.png. The old file stays as it was; the new
// image gets a free name and the Markdown points at that one.
func TestExportMarkdownLeavesExistingImagesAlone(t *testing.T) {
	note, images := testNote()
	directory := t.TempDir()
	destination := filepath.Join(directory, "note.md")
	sidecar := filepath.Join(directory, "note_files")
	if err := os.MkdirAll(sidecar, 0o755); err != nil {
		t.Fatal(err)
	}
	old := []byte("an earlier image")
	if err := os.WriteFile(filepath.Join(sidecar, "dot.png"), old, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Export(destination, domain.NoteExportMarkdown, note, testLoader(images)); err != nil {
		t.Fatal(err)
	}
	gotOld, err := os.ReadFile(filepath.Join(sidecar, "dot.png"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotOld, old) {
		t.Fatal("the export overwrote an existing image")
	}
	gotNew, err := os.ReadFile(filepath.Join(sidecar, "dot-2.png"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotNew, images["notes/note-1/dot.png"]) {
		t.Fatal("the suffixed image does not hold the note's image")
	}
	content, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(content, []byte("note_files/dot-2.png")) {
		t.Fatalf("Markdown does not point at the new image:\n%s", content)
	}
}

// TestExportMarkdownCleansUpNewFilesWhenTheMainWriteFails makes the Markdown
// destination a directory, so the final move must fail after the image was
// written. Nothing the export created is left behind.
func TestExportMarkdownCleansUpNewFilesWhenTheMainWriteFails(t *testing.T) {
	note, images := testNote()
	directory := t.TempDir()
	destination := filepath.Join(directory, "note.md")
	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	err := Export(destination, domain.NoteExportMarkdown, note, testLoader(images))
	if err == nil || !strings.Contains(err.Error(), "写入 Markdown 失败") {
		t.Fatalf("Export error = %v", err)
	}
	entries, readErr := os.ReadDir(directory)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 1 || entries[0].Name() != "note.md" {
		t.Fatalf("a failed export left files behind: %v", entries)
	}
}

func TestExportWritesAReadablePDF(t *testing.T) {
	if _, err := findPDFFonts(); err != nil {
		t.Skipf("PDF fonts are not available on this machine: %v", err)
	}
	note, images := testNote()
	destination := filepath.Join(t.TempDir(), "note.pdf")
	if err := Export(destination, domain.NoteExportPDF, note, testLoader(images)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("PDF does not start with its signature: %q", data[:min(len(data), 16)])
	}
	if !bytes.Contains(data, []byte("/Subtype /Image")) {
		t.Fatal("the PDF did not embed the note image")
	}
	if !bytes.Contains(data, []byte("/URI (https://example.com/a b)")) {
		t.Fatal("the PDF did not create the link annotation")
	}
}

func TestExportWritesAWellFormedDOCX(t *testing.T) {
	note, images := testNote()
	destination := filepath.Join(t.TempDir(), "note.docx")
	if err := Export(destination, domain.NoteExportDOCX, note, testLoader(images)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	files, err := unzipDOCX(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"[Content_Types].xml", "_rels/.rels", "word/document.xml",
		"word/_rels/document.xml.rels", "word/styles.xml", "word/numbering.xml",
		"word/settings.xml", "docProps/core.xml", "docProps/app.xml", "word/media/image1.png",
	} {
		if len(files[name]) == 0 {
			t.Fatalf("DOCX is missing %s", name)
		}
	}
	for name, content := range files {
		if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
			if err := parseXML(content); err != nil {
				t.Fatalf("%s is not well-formed XML: %v", name, err)
			}
		}
	}
	document := string(files["word/document.xml"])
	for _, want := range []string{
		`w:val="Title"`, `w:val="Heading2"`, `hello `, `<w:b/>`, `<w:strike/>`,
		`<w:hyperlink r:id="rId5"`, `w:numPr`, `w:val="CodeBlock"`, `r:embed="rId4"`,
	} {
		if !strings.Contains(document, want) {
			t.Fatalf("DOCX document is missing %q\n%s", want, document)
		}
	}
	styles := string(files["word/styles.xml"])
	if !strings.Contains(styles, `w:styleId="Heading1"`) || !strings.Contains(styles, `w:styleId="Title"`) {
		t.Fatal("DOCX styles are missing Title/Heading1")
	}
	numbering := string(files["word/numbering.xml"])
	if !strings.Contains(numbering, `w:numFmt w:val="bullet"`) ||
		!strings.Contains(numbering, `w:numFmt w:val="decimal"`) ||
		!strings.Contains(numbering, `w:startOverride w:val="2"`) {
		t.Fatalf("DOCX numbering is missing its definitions:\n%s", numbering)
	}
}

func TestSuggestedNameSanitizesTitles(t *testing.T) {
	cases := []struct {
		title  string
		format domain.NoteExportFormat
		want   string
	}{
		{"季度/总结: 2026?", domain.NoteExportMarkdown, "季度_总结_ 2026_.md"},
		{"", domain.NoteExportPDF, "未命名笔记.pdf"},
		{"CON", domain.NoteExportDOCX, "_CON.docx"},
		{"  a.  ", domain.NoteExportMarkdown, "a.md"},
	}
	for _, test := range cases {
		if got := SuggestedName(test.title, test.format); got != test.want {
			t.Errorf("SuggestedName(%q, %s) = %q, want %q", test.title, test.format, got, test.want)
		}
	}
}

func TestExportFailsWhenAnImageCannotBeRead(t *testing.T) {
	note, _ := testNote()
	destination := filepath.Join(t.TempDir(), "note.md")
	err := Export(destination, domain.NoteExportMarkdown, note, func(string) ([]byte, error) {
		return nil, errors.New("读不到")
	})
	if err == nil || !strings.Contains(err.Error(), "读取笔记图片失败") {
		t.Fatalf("Export error = %v", err)
	}
	if _, statErr := os.Stat(destination); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal("a failed export still wrote the Markdown file")
	}
}

func unzipDOCX(data []byte) (map[string][]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	files := make(map[string][]byte, len(reader.File))
	for _, file := range reader.File {
		entry, err := file.Open()
		if err != nil {
			return nil, err
		}
		content, err := io.ReadAll(entry)
		_ = entry.Close()
		if err != nil {
			return nil, err
		}
		files[file.Name] = content
	}
	return files, nil
}

func parseXML(content []byte) error {
	decoder := xml.NewDecoder(bytes.NewReader(content))
	for {
		if _, err := decoder.Token(); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}
