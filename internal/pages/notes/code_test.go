package notes

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/window"

	"transactions/internal/domain"
)

// TestNotesCodeBlockInsertsAndKeepsItsLines drives the band's code command: the
// new block takes a multi-line body and saves as one code block.
func TestNotesCodeBlockInsertsAndKeepsItsLines(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("代码"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	click(t, driver, "插入代码块")
	if !hasControl(driver, "笔记正文") {
		t.Fatal("the code block should open the body editor")
	}
	if err := driver.Type("package main"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("func main() {}"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	note := noteByTitle(t, fake, "代码")
	if len(note.Blocks) != 2 || note.Blocks[0].Kind != domain.NoteBlockCode {
		t.Fatalf("blocks after the code command = %+v", note.Blocks)
	}
	if note.Blocks[1].Kind != domain.NoteBlockText || note.Blocks[1].Text != "" {
		t.Fatalf("the code block should leave a text line after it: %+v", note.Blocks)
	}
	if want := "package main\nfunc main() {}"; note.Blocks[0].Text != want {
		t.Fatalf("code text = %q, want %q (blocks %+v)", note.Blocks[0].Text, want, note.Blocks)
	}
}

func TestDocumentCodeKeepsNewline(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{{Kind: domain.NoteBlockCode, Text: "package main"}, {Kind: domain.NoteBlockText}})
	d.editor.MoveTo(12, false)
	d.applyText(window.TextEvent{Kind: window.TextInsert, Text: "\n", Selection: window.TextRange{Start: 12, End: 12}})
	t.Logf("value=%q blocks=%+v lines=%q starts=%v caret=%d", d.editor.String(), d.blocks, d.lines, d.starts, d.editor.Caret())
	if len(d.blocks) != 2 || d.blocks[0].Kind != domain.NoteBlockCode || d.blocks[0].Text != "package main\n" {
		t.Fatalf("code newline split: %+v", d.blocks)
	}
}

// TestNotesCodeLanguageMenu: clicking the head's language opens the five
// languages, and choosing Go changes the block without touching its text.
func TestNotesCodeLanguageMenu(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("语言"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "插入代码块")
	if err := driver.Type("package main"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	lang := noteTextBounds(t, driver, "纯文本")
	if err := driver.Click(lang.X+lang.Width/2, lang.Y+lang.Height/2); err != nil {
		t.Fatal(err)
	}
	if !painted(driver, "Go") || !painted(driver, "JSON") || !painted(driver, "YAML") || !painted(driver, "Shell") {
		t.Fatalf("the language menu should offer all five languages: %+v", driver.Snapshot().Labels)
	}
	click(t, driver, "Go")
	advance(t, driver)
	note := noteByTitle(t, fake, "语言")
	if note.Blocks[0].Language != domain.NoteLanguageGo || note.Blocks[0].Text != "package main" {
		t.Fatalf("language = %q text = %q", note.Blocks[0].Language, note.Blocks[0].Text)
	}
}

// TestNotesCodeFormatGo: Go is the language with a formatter; the button
// rewrites the block and the result is saved.
func TestNotesCodeFormatGo(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("格式笔记"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "插入代码块")
	if err := driver.Type("package main"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("func main(){}"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	lang := noteTextBounds(t, driver, "纯文本")
	if err := driver.Click(lang.X+lang.Width/2, lang.Y+lang.Height/2); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "Go")
	advance(t, driver)
	format := noteTextBounds(t, driver, "格式化")
	if err := driver.Click(format.X+format.Width/2, format.Y+format.Height/2); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "格式笔记")
	if want := "package main\n\nfunc main() {}"; note.Blocks[0].Text != want {
		t.Fatalf("formatted code = %q, want %q", note.Blocks[0].Text, want)
	}
}

// TestNotesCodeCopy: the head's copy action puts the block's source on the
// clipboard, without the head.
func TestNotesCodeCopy(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("复制笔记"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "插入代码块")
	if err := driver.Type("let x = 1"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	copyLabel := noteTextBounds(t, driver, "复制")
	if err := driver.Click(copyLabel.X+copyLabel.Width/2, copyLabel.Y+copyLabel.Height/2); err != nil {
		t.Fatal(err)
	}
	if fake.clipboard != "let x = 1" {
		t.Fatalf("clipboard = %q", fake.clipboard)
	}
}

// TestNotesCodeFence: a ``` fence on an empty text line becomes a code block,
// and the language after the fence is selected.
func TestNotesCodeFence(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("围栏"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "笔记正文")
	if err := driver.Type("```go"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "围栏")
	if len(note.Blocks) == 0 || note.Blocks[0].Kind != domain.NoteBlockCode ||
		note.Blocks[0].Language != domain.NoteLanguageGo || note.Blocks[0].Text != "" {
		t.Fatalf("fence blocks = %+v", note.Blocks)
	}
}

// TestNotesCodeFenceChineseEllipsis: the Chinese ··· is the same fence as ```,
// so a line of three dots and Enter enters a code block without leaving the
// input method's punctuation.
func TestNotesCodeFenceChineseEllipsis(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("省略号"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "笔记正文")
	if err := driver.Type("···"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "省略号")
	if len(note.Blocks) == 0 || note.Blocks[0].Kind != domain.NoteBlockCode ||
		note.Blocks[0].Language != domain.NoteLanguagePlain || note.Blocks[0].Text != "" {
		t.Fatalf("ellipsis fence blocks = %+v", note.Blocks)
	}
}

// TestCodeFenceMark: the fence table holds the ASCII fence and the Chinese
// ellipsis, and an ordinary line is not a fence.
func TestCodeFenceMark(t *testing.T) {
	for _, line := range []string{"```", "```go", "···", "···json"} {
		if _, ok := codeFenceMark(line); !ok {
			t.Fatalf("%q should be a fence", line)
		}
	}
	for _, line := range []string{"", "code", "``", "··"} {
		if _, ok := codeFenceMark(line); ok {
			t.Fatalf("%q should not be a fence", line)
		}
	}
}

// TestNotesCodeEmptyBackspaceDeletesTheBlock: an empty code block leaves on a
// backspace at its start, without converting to text.
func TestNotesCodeEmptyBackspaceDeletesTheBlock(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("退格"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "插入代码块")
	advance(t, driver)
	if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "退格")
	for _, block := range note.Blocks {
		if block.Kind == domain.NoteBlockCode {
			t.Fatalf("empty code block survived backspace: %+v", note.Blocks)
		}
	}
}

// TestHighlightCode covers the four first-release lexers at the level a note
// snippet needs: keywords, strings, numbers and comments.
func TestHighlightCode(t *testing.T) {
	goLine := `func main() { // hi`
	spans := highlightCode(domain.NoteLanguageGo, goLine)
	if !hasCodeSpan(spans, goLine, "func", codeKeyword) || !hasCodeSpan(spans, goLine, "// hi", codeComment) {
		t.Fatalf("go spans = %+v", spans)
	}
	jsonLine := `{"ok": true, "n": 42}`
	spans = highlightCode(domain.NoteLanguageJSON, jsonLine)
	if !hasCodeSpan(spans, jsonLine, `"ok"`, codeString) || !hasCodeSpan(spans, jsonLine, "true", codeKeyword) ||
		!hasCodeSpan(spans, jsonLine, "42", codeNumber) {
		t.Fatalf("json spans = %+v", spans)
	}
	yamlLine := `name: value # note`
	spans = highlightCode(domain.NoteLanguageYAML, yamlLine)
	if !hasCodeSpan(spans, yamlLine, "name", codeKeyword) || !hasCodeSpan(spans, yamlLine, "# note", codeComment) {
		t.Fatalf("yaml spans = %+v", spans)
	}
	shellLine := `if [ "$x" = 1 ]; then echo ok; fi`
	spans = highlightCode(domain.NoteLanguageShell, shellLine)
	if !hasCodeSpan(spans, shellLine, "if", codeKeyword) || !hasCodeSpan(spans, shellLine, `"$x"`, codeString) {
		t.Fatalf("shell spans = %+v", spans)
	}
}

func hasCodeSpan(spans []codeSpan, line, text string, kind codeKind) bool {
	for _, span := range spans {
		if kind == span.kind && span.start >= 0 && span.end <= len(line) && line[span.start:span.end] == text {
			return true
		}
	}
	return false
}

func TestFormatCodeJSON(t *testing.T) {
	got, err := formatCode(domain.NoteLanguageJSON, `{"b":1,"a":[true]}`)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"b\": 1,\n  \"a\": [\n    true\n  ]\n}"
	if got != want {
		t.Fatalf("json format = %q, want %q", got, want)
	}
}

// TestNotesCodeUnsupportedFormatIsHidden: Shell and YAML have no formatter, so
// their head keeps the language and copy but shows no format action.
func TestNotesCodeUnsupportedFormatIsHidden(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("脚本"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "插入代码块")
	if err := driver.Type("echo hi"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	lang := noteTextBounds(t, driver, "纯文本")
	if err := driver.Click(lang.X+lang.Width/2, lang.Y+lang.Height/2); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "Shell")
	advance(t, driver)
	if painted(driver, "格式化") {
		t.Fatal("Shell should not show a format action")
	}
	if !painted(driver, "复制") {
		t.Fatal("Shell should still offer copy")
	}
}

// TestNotesCodeLanguageRowCarriesItsIcon: the code block's menu names its language
// with the languages icon, so that row lines its label up with the action rows that
// carry icons of their own.
func TestNotesCodeLanguageRowCarriesItsIcon(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("代码菜单"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("package main"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	hoverBlock(t, driver, "package main")
	click(t, driver, "块操作")
	click(t, driver, "转为代码块")
	advance(t, driver)
	hoverBlock(t, driver, "package main")
	click(t, driver, "块操作")

	left := map[string]float32{}
	for _, label := range driver.Snapshot().Labels {
		switch label.Value {
		case "代码语言", "复制代码":
			left[label.Value] = label.Bounds.X
		}
	}
	if len(left) != 2 {
		t.Fatalf("the code menu's labels = %v, want the language row and the copy row", left)
	}
	if left["代码语言"] != left["复制代码"] {
		t.Fatalf("代码语言 starts at %v and 复制代码 at %v: the language row has no icon to indent it",
			left["代码语言"], left["复制代码"])
	}
}

// TestNotesCodeLanguageChipPadsItsLabel: the language chip is a button, so its
// label sits the same distance from either edge and the chevron takes the rest of
// the right side — a label flush against one edge reads as text, not as a control.
func TestNotesCodeLanguageChipPadsItsLabel(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	model.draft.document.load([]domain.NoteBlock{{Kind: domain.NoteBlockCode, Text: "x"}})
	model.bodyLayout = bodyLayout{}
	model.draft.document.moveTo(0, false)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	chip, text := gfx.Rect{}, gfx.Rect{}
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "代码语言 纯文本" {
			chip = hit.Bounds
		}
	}
	for _, label := range driver.Snapshot().Labels {
		if label.Value == "纯文本" {
			text = label.Bounds
		}
	}
	if chip.Width == 0 || text.Width == 0 {
		t.Fatalf("the language chip = %v, its label = %v", chip, text)
	}
	left := text.X - chip.X
	right := (chip.X + chip.Width) - (text.X + text.Width) - codeChevronGap - codeChevronSize
	if !nearPixel(float64(left), float64(codeChipPadX)) || !nearPixel(float64(right), float64(codeChipPadX)) {
		t.Fatalf("the chip %v around the label %v leaves %v on the left and %v on the right, want %v each",
			chip, text, left, right, codeChipPadX)
	}
}

// TestNotesCodeConvertsFromTextButNotBack: a text line can become a code block,
// while the code block's menu offers no way back to prose.
func TestNotesCodeConvertsFromTextButNotBack(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("转代码"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("keep me"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	hoverBlock(t, driver, "keep me")
	click(t, driver, "块操作")
	click(t, driver, "转为代码块")
	advance(t, driver)
	note := noteByTitle(t, fake, "转代码")
	if len(note.Blocks) != 2 || note.Blocks[0].Kind != domain.NoteBlockCode ||
		note.Blocks[0].Text != "keep me" || note.Blocks[1].Kind != domain.NoteBlockText {
		t.Fatalf("converted block = %+v", note.Blocks)
	}
	hoverBlock(t, driver, "keep me")
	click(t, driver, "块操作")
	if painted(driver, "转为正文") || painted(driver, "转为标题 1") {
		t.Fatal("a code block must not offer conversion back to prose")
	}
}

// TestNotesCodeBackspaceAtStartKeepsNonEmptyCode: a non-empty code block is not
// merged into the block above it; only the empty block leaves on backspace.
func TestNotesCodeBackspaceAtStartKeepsNonEmptyCode(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("保留"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "插入代码块")
	if err := driver.Type("keep"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if err := driver.Key(gfx.KeyHome, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "保留")
	if len(note.Blocks) == 0 || note.Blocks[0].Kind != domain.NoteBlockCode || note.Blocks[0].Text != "keep" {
		t.Fatalf("backspace at code start changed %+v", note.Blocks)
	}
}

// TestNotesCodeKeepsTrailingTextAtEnd: deleting the line under a code block
// immediately restores an empty text block, so the code is never the last block
// and Down always has somewhere to go.
func TestNotesCodeKeepsTrailingTextAtEnd(t *testing.T) {
	driver, model, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("末尾"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "插入代码块")
	if err := driver.Type("x"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	model.draft.step()
	model.draft.document.deleteBlock(1)
	if blocks := model.draft.document.blocks; len(blocks) != 2 || blocks[1].Kind != domain.NoteBlockText {
		t.Fatalf("deleting the trailing line left %+v", blocks)
	}
	model.bodyLayout = bodyLayout{}
	model.draft.document.moveTo(1, false)
	model.edited()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "末尾")
	if len(note.Blocks) != 2 || note.Blocks[0].Kind != domain.NoteBlockCode ||
		note.Blocks[1].Kind != domain.NoteBlockText {
		t.Fatalf("Down at the last code line = %+v", note.Blocks)
	}
}

// TestNotesCodeCountsCharactersNotWords: the footer's length includes code, but
// its word count stays a measure of prose.
func TestNotesCodeCountsCharactersNotWords(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("计数"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	wordsBefore := footerReading(t, driver, "字数")
	charsBefore := footerReading(t, driver, "字符数")
	click(t, driver, "插入代码块")
	if err := driver.Type("hello world"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if got := footerReading(t, driver, "字数"); got != wordsBefore {
		t.Fatalf("code changed 字数 from %s to %s", wordsBefore, got)
	}
	if got := footerReading(t, driver, "字符数"); got == charsBefore {
		t.Fatalf("code did not change 字符数 from %s", charsBefore)
	}
}

// TestNotesCodeFormatFailureLeavesText: a syntax error is reported without
// rewriting the block.
func TestNotesCodeFormatFailureLeavesText(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("错误"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "插入代码块")
	if err := driver.Type("func {"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	lang := noteTextBounds(t, driver, "纯文本")
	if err := driver.Click(lang.X+lang.Width/2, lang.Y+lang.Height/2); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "Go")
	advance(t, driver)
	format := noteTextBounds(t, driver, "格式化")
	if err := driver.Click(format.X+format.Width/2, format.Y+format.Height/2); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "错误")
	if note.Blocks[0].Text != "func {" {
		t.Fatalf("failed format rewrote the block: %+v", note.Blocks)
	}
}

// TestNotesCodeShortcut: Primary+Alt+C turns the caret's text block into code.
func TestNotesCodeShortcut(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("快捷键"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("x"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if err := driver.Chord(ui.Primary|ui.Alt, "c"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "快捷键")
	if len(note.Blocks) != 2 || note.Blocks[0].Kind != domain.NoteBlockCode ||
		note.Blocks[0].Text != "x" || note.Blocks[1].Kind != domain.NoteBlockText {
		t.Fatalf("shortcut converted to %+v", note.Blocks)
	}
}

// TestNotesCodeTabIndents: Tab inserts four spaces in code and Shift+Tab takes
// one level back.
func TestNotesCodeTabIndents(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("缩进"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "插入代码块")
	if err := driver.Type("x"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyHome, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "缩进")
	if note.Blocks[0].Text != "    x" {
		t.Fatalf("Tab produced %q", note.Blocks[0].Text)
	}
	if err := driver.Key(gfx.KeyTab, gfx.ModifierShift); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note = noteByTitle(t, fake, "缩进")
	if note.Blocks[0].Text != "x" {
		t.Fatalf("Shift+Tab produced %q", note.Blocks[0].Text)
	}
}

// TestNotesCodeFormatIsOneUndo: a format is one snapshot, so Ctrl+Z brings the
// original text back.
func TestNotesCodeFormatIsOneUndo(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("撤销"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "插入代码块")
	if err := driver.Type("package main"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("func main(){}"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	lang := noteTextBounds(t, driver, "纯文本")
	if err := driver.Click(lang.X+lang.Width/2, lang.Y+lang.Height/2); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "Go")
	advance(t, driver)
	format := noteTextBounds(t, driver, "格式化")
	if err := driver.Click(format.X+format.Width/2, format.Y+format.Height/2); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if err := driver.Chord(gfx.ModifierControl, "z"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "撤销")
	if note.Blocks[0].Text != "package main\nfunc main(){}" {
		t.Fatalf("after undo = %q", note.Blocks[0].Text)
	}
}

func TestFormatCodeGoUsesFourSpaces(t *testing.T) {
	got, err := formatCode(domain.NoteLanguageGo, "package main\nfunc main(){if true{}}")
	if err != nil {
		t.Fatal(err)
	}
	want := "package main\n\nfunc main() {\n    if true {\n    }\n}"
	if got != want {
		t.Fatalf("go format = %q, want %q", got, want)
	}
}

// TestNotesCodeEmptyPlaceholder: an empty code block says what it is waiting
// for instead of showing a blank card.
func TestNotesCodeEmptyPlaceholder(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("空态"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "插入代码块")
	if !painted(driver, "输入代码") {
		t.Fatal("an empty code block should show its placeholder")
	}
}

// TestNotesBandTypeKeysDisabledInCode: the wide band still shows the prose keys,
// but a code block cannot be turned back into prose through them.
func TestNotesBandTypeKeysDisabledInCode(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("锁定"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "插入代码块")
	if err := driver.Type("x"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	locked := map[string]bool{}
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "标题" || hit.Label == "正文" {
			locked[hit.Label] = hit.Disabled
		}
	}
	for _, label := range []string{"标题", "正文"} {
		set, found := locked[label]
		if !found {
			t.Fatalf("the wide band should still show %s", label)
		}
		if !set {
			t.Fatalf("%s should be disabled while the caret is in code", label)
		}
	}
	note := noteByTitle(t, fake, "锁定")
	if note.Blocks[0].Kind != domain.NoteBlockCode {
		t.Fatalf("code block changed to %+v", note.Blocks)
	}
}

// TestNotesCompositionChangingLength: an input method can shrink a preedit after
// a longer one. The old body layout must be dropped before the next paint, or a
// row offset from the longer text slices past the shorter line.
func TestNotesCompositionChangingLength(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("中文输入"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("prefix "); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if err := driver.Compose("这是一段很长的中文预编辑内容"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Compose("中"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Compose(""); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
}

func TestDocumentLoadAddsTrailingTextAfterCode(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{{Kind: domain.NoteBlockCode, Language: domain.NoteLanguageGo, Text: "package main"}})
	if len(d.blocks) != 2 || d.blocks[0].Kind != domain.NoteBlockCode ||
		d.blocks[1].Kind != domain.NoteBlockText || d.editor.String() != "package main\n" {
		t.Fatalf("loaded code-only note = %+v / %q", d.blocks, d.editor.String())
	}
}

// TestDocumentReplacementAwayFromCaret: a native replacement can select a range
// away from the caret. The edit span must use that range, not the stale caret.
func TestDocumentReplacementAwayFromCaret(t *testing.T) {
	d := newDocument()
	d.load([]domain.NoteBlock{{Kind: domain.NoteBlockText, Text: "中文末尾"}})
	end := len([]rune("中文末尾"))
	d.editor.SetSelection(text.Range{Start: end, End: end})
	d.applyText(window.TextEvent{
		Kind: window.TextInsert, Text: "x",
		HasReplacement: true,
		Replacement:    window.TextRange{Start: 0, End: 1},
	})
	if len(d.blocks) != 1 || d.blocks[0].Text != "x文末尾" {
		t.Fatalf("replacement = %+v", d.blocks)
	}
}

// TestNotesCodeSelectAllStaysInsideTheBlock: Ctrl+A in a code block selects the
// snippet, not the whole note.
func TestNotesCodeSelectAllStaysInsideTheBlock(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("全选"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("prose"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "插入代码块")
	if err := driver.Type("package main"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	block := model.caretBlock()
	if block < 0 || model.draft.document.blocks[block].Kind != domain.NoteBlockCode {
		t.Fatalf("caret block = %d, blocks %+v", block, model.draft.document.blocks)
	}
	if handled, err := driver.ShortcutChord(gfx.ModifierControl, 'a'); err != nil || !handled {
		t.Fatalf("Ctrl+A: handled=%v err=%v", handled, err)
	}
	selection := model.draft.document.editor.Selection()
	start := model.draft.document.editor.ByteOffset(selection.Start)
	end := model.draft.document.editor.ByteOffset(selection.End)
	wantStart := model.draft.document.blockStart(block)
	wantEnd := wantStart + len(model.draft.document.blockText(block))
	if start != wantStart || end != wantEnd {
		t.Fatalf("Ctrl+A selected %d..%d, want code %d..%d", start, end, wantStart, wantEnd)
	}
}
