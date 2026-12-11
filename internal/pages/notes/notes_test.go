package notes

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"

	"transactions/internal/components/layout"
	"transactions/internal/domain"
	"transactions/internal/pages/pagetest"
)

// TestNotesFirstVisitCreatesTheFolder drives a new workspace's page: the first
// paint makes the default folder, then 新建笔记 creates and opens a note.
func TestNotesFirstVisitCreatesTheFolder(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	if !shows(driver, "我的笔记") {
		t.Fatal("the first visit should create the default folder")
	}
	createNote(t, driver)
	if !hasControl(driver, "笔记正文") {
		t.Fatal("a new note should open its body editor")
	}
}

// TestNotesInfoMenuShowsCreatedAndUpdated opens the band's note menu: it holds
// the two timestamps as labels and values, and Escape closes it again.
func TestNotesInfoMenuShowsCreatedAndUpdated(t *testing.T) {
	driver, model, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("复盘"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "复盘")
	node := model.nodes[note.Node.ID]
	node.CreatedAt, node.UpdatedAt = 1_700_000_000, 1_700_003_600
	model.nodes[note.Node.ID] = node

	trigger := gfx.ID{}
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "笔记信息" {
			trigger = hit.ID
			break
		}
	}
	if trigger.IsZero() {
		t.Fatal("the band should hold the note menu's trigger")
	}
	click(t, driver, "笔记信息")
	if !painted(driver, "创建于") || !painted(driver, "更新于") {
		t.Fatal("the note menu should label its two timestamps")
	}
	if !painted(driver, noteInfoTime(node.CreatedAt)) {
		t.Fatalf("the note menu should show 创建于 %s", noteInfoTime(node.CreatedAt))
	}
	if !painted(driver, noteInfoTime(node.UpdatedAt)) {
		t.Fatalf("the note menu should show 更新于 %s", noteInfoTime(node.UpdatedAt))
	}

	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if painted(driver, "创建于") {
		t.Fatal("Escape should close the note menu")
	}
	if focused := driver.Snapshot().Focused; focused != trigger {
		t.Fatalf("Escape should return the focus to the trigger, not %v", focused)
	}
}

// TestNotesFolderButtonMakesAFolder presses the band's bare folder command: it
// opens the 新建文件夹 dialog, and 确定 makes the folder in the open note's tree.
func TestNotesFolderButtonMakesAFolder(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	click(t, driver, "新建文件夹")
	if !shows(driver, "新建文件夹") || !hasControl(driver, "名称") {
		t.Fatal("the folder command should open the 新建文件夹 dialog")
	}
	if err := driver.Type("工作"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "确定")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !shows(driver, "工作") {
		t.Fatal("the new folder should appear in the tree")
	}
	nodes, err := fake.NoteTree(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range nodes {
		if node.Kind == domain.NoteKindFolder && node.Title == "工作" {
			return
		}
	}
	t.Fatalf("no 工作 folder in %+v", nodes)
}

// TestNotesRailToggleHidesTheTree hides the tree from the band's panel button
// and brings it back: the note keeps the window while the tree is away, and the
// window state remembers the choice.
func TestNotesRailToggleHidesTheTree(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("周报"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	narrow := noteControlBounds(t, driver, "笔记正文")

	click(t, driver, "隐藏目录")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if hasControl(driver, "笔记 周报") {
		t.Fatal("隐藏目录 should take the tree away")
	}
	if wide := noteControlBounds(t, driver, "笔记正文"); wide.Width <= narrow.Width {
		t.Fatalf("the note did not take the tree's room: %v then %v", narrow.Width, wide.Width)
	}
	hidden, err := windowState(t, model).NoteRailHidden(context.Background())
	if err != nil {
		t.Fatalf("NoteRailHidden: %v", err)
	}
	if !hidden {
		t.Fatal("the workspace should remember the hidden tree")
	}

	click(t, driver, "显示目录")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !hasControl(driver, "笔记 周报") {
		t.Fatal("显示目录 should bring the tree back")
	}
}

// TestNotesPictureIsDecodedBeforeItsSave: a picture inserted into the open note is
// decoded on the next paint, before its save has landed. The decode used to read the
// saved note, so a picture whose save had not landed yet stayed a grey placeholder
// until the page was left and entered again.
func TestNotesPictureIsDecodedBeforeItsSave(t *testing.T) {
	driver, model, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("配图"); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "dot.png")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			canvas.Set(x, y, color.RGBA{R: 200, G: 40, B: 40, A: 255})
		}
	}
	if err := png.Encode(file, canvas); err != nil {
		t.Fatal(err)
	}
	file.Close()
	fake.images.pick = source

	insertPicture(t, driver)
	path := ""
	for _, block := range model.draft.blocks() {
		if block.Kind == domain.NoteBlockImage {
			path = block.ImagePath
		}
	}
	if path == "" {
		t.Fatal("the picture block did not land in the note")
	}
	if bitmap, ok := model.noteImages[path]; !ok || bitmap.Width == 0 {
		t.Fatalf("the picture on screen is not decoded: it paints the grey placeholder until the page is re-entered (%+v)", bitmap)
	}
	// One paint later it is still there: the decode is not undone by a save.
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if bitmap, ok := model.noteImages[path]; !ok || bitmap.Width != 40 {
		t.Fatalf("the decoded picture left the frame: %+v", bitmap)
	}
}

// TestNotesImageBlockIsStored inserts one picture through the page's picker and
// checks that the block keeps the stored path and the picture's size.
func TestNotesImageBlockIsStored(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("配图"); err != nil {
		t.Fatal(err)
	}

	source := filepath.Join(t.TempDir(), "dot.png")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			canvas.Set(x, y, color.RGBA{R: 200, G: 40, B: 40, A: 255})
		}
	}
	if err := png.Encode(file, canvas); err != nil {
		t.Fatal(err)
	}
	file.Close()
	fake.images.pick = source

	insertPicture(t, driver)
	if got := footerReading(t, driver, "图片数"); got != "1" {
		t.Fatalf("图片数 after a picture = %s, want 1", got)
	}
	note := noteByTitle(t, fake, "配图")
	found := false
	for _, block := range note.Blocks {
		if block.Kind != domain.NoteBlockImage {
			continue
		}
		found = true
		if block.ImageWidth != 40 || block.ImageHeight != 30 {
			t.Fatalf("image size = %dx%d", block.ImageWidth, block.ImageHeight)
		}
		if block.ImagePath == "" {
			t.Fatal("image block has no path")
		}
		stored := imageData(t, fake, block.ImagePath)
		picked, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(stored, picked) {
			t.Fatalf("stored image = %d bytes, want the picked file's %d", len(stored), len(picked))
		}
		if width, height := imageSize(t, fake, block.ImagePath); width != 40 || height != 30 {
			t.Fatalf("stored image = %dx%d, want 40x30", width, height)
		}
	}
	if !found {
		t.Fatalf("no image block in %+v", note.Blocks)
	}

	// The picture gets a text block after it, and typing goes there.
	if err := driver.Type("插图说明"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if got := footerReading(t, driver, "字符数"); got != "4" {
		t.Fatalf("字符数 after a caption = %s, want 4: the picture is not a character", got)
	}
	note = noteByTitle(t, fake, "配图")
	last := note.Blocks[len(note.Blocks)-1]
	if last.Kind != domain.NoteBlockText || last.Text != "插图说明" {
		t.Fatalf("the text after the picture = %+v", note.Blocks)
	}
}

// TestNotesFooterCountsTheNote: the footer under the body reports the note's own
// size — characters, words and pictures — and follows what is written there.
func TestNotesFooterCountsTheNote(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("计数"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	advance(t, driver)
	if got := footerReading(t, driver, "字符数"); got != "0" {
		t.Fatalf("an empty body reports %s characters, want 0", got)
	}
	if err := driver.Type("你好 world"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if got := footerReading(t, driver, "字符数"); got != "8" {
		t.Fatalf("字符数 = %s, want 8", got)
	}
	if got := footerReading(t, driver, "字数"); got != "3" {
		t.Fatalf("字数 = %s, want 3", got)
	}
	if got := footerReading(t, driver, "图片数"); got != "0" {
		t.Fatalf("图片数 = %s, want 0", got)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Type("第二段"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if got := footerReading(t, driver, "字符数"); got != "11" {
		t.Fatalf("字符数 after a second block = %s, want 11", got)
	}
	if got := footerReading(t, driver, "字数"); got != "6" {
		t.Fatalf("字数 after a second block = %s, want 6", got)
	}
}

// TestNotesFooterShowsTheDraftState: the save state lives at the footer's left, on
// the same line as the note's size, and it follows the draft — 未保存 while the pause
// runs, 已保存 once it lands.
func TestNotesFooterShowsTheDraftState(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	click(t, driver, "笔记正文")
	if err := driver.Type("草稿"); err != nil {
		t.Fatal(err)
	}
	state := noteTextBounds(t, driver, "未保存")
	size := noteTextBounds(t, driver, "字符数")
	if state.Y != size.Y {
		t.Fatalf("the draft state %v is not on the footer's line %v", state, size)
	}
	if state.X >= size.X {
		t.Fatalf("the draft state %v should stand left of the note's size %v", state, size)
	}
	// The state starts where the note's own column does: the band's 16px inset,
	// the same edge the body stands on.
	bodyX := float32(0)
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "笔记正文" {
			bodyX = hit.Bounds.X
		}
	}
	if bodyX == 0 {
		t.Fatal("the note painted no body to compare the footer's edge with")
	}
	if state.X < bodyX-1 || state.X > bodyX+1 {
		t.Fatalf("the draft state starts at %.1f, want the note's own edge %.1f", state.X, bodyX)
	}
	advance(t, driver)
	if !painted(driver, "已保存") {
		t.Fatal("the saved draft should say 已保存 in the footer")
	}
}

// TestNotesSaveKeepsTheComposition: the autosave pause must not end an input
// method's composition. Saving while a preedit was open rebuilt the editor, and
// the pinyin the input method was still converting stayed in the note as
// letters.
func TestNotesSaveKeepsTheComposition(t *testing.T) {
	driver, model, fake := newNotesPage(t)
	createNote(t, driver)
	click(t, driver, "笔记正文")
	if err := driver.Type("首板未"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Compose("ashi"); err != nil {
		t.Fatal(err)
	}
	// The pause runs out with the preedit still open.
	advance(t, driver)
	if !model.draft.document.editor.CompositionActive() {
		t.Fatalf("the save ended the composition: %q", model.draft.document.editor.String())
	}
	if err := driver.Type("是"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	note, err := fake.Note(context.Background(), model.selected)
	if err != nil {
		t.Fatal(err)
	}
	if len(note.Blocks) == 0 || note.Blocks[0].Text != "首板未是" {
		t.Fatalf("committed blocks = %+v, want 首板未是", note.Blocks)
	}
}

// TestNotesRenameAndDeleteFromTheTree renames a note through its row's actions
// menu and deletes it with the confirmation.
func TestNotesRenameAndDeleteFromTheTree(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("旧名"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	openRowMenu(t, driver, "笔记 旧名")
	click(t, driver, "重命名")
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "名称" && hit.Role == gfx.RoleTextField {
			if err := driver.Click(hit.Bounds.X+hit.Bounds.Width-8, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := driver.Type("新名"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "确定")
	advance(t, driver)

	left, err := fake.NoteTree(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	renamed := ""
	for _, node := range left {
		if node.Kind == domain.NoteKindNote {
			renamed = node.Title
		}
	}
	if !strings.Contains(renamed, "新名") {
		t.Fatalf("the note kept the old title %q", renamed)
	}

	openRowMenu(t, driver, "笔记 "+renamed)
	click(t, driver, "删除")
	click(t, driver, "删除")
	advance(t, driver)
	left, err = fake.NoteTree(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range left {
		if node.Kind == domain.NoteKindNote {
			t.Fatalf("note survived deletion: %+v", node)
		}
	}
}

// TestNotesSplitterResizesTheRail drags the divider between the tree and the
// note: the column widens, the note moves over, and the window state remembers
// the width the user left it at.
func TestNotesSplitterResizesTheRail(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)
	before := noteControlBounds(t, driver, "笔记正文")
	split := noteControlBounds(t, driver, "调整笔记目录宽度")
	x, y := split.X+split.Width/2, split.Y+40
	const step = 60
	if err := driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := driver.Move(x+step, y); err != nil {
			t.Fatal(err)
		}
	}
	if err := driver.Release(x+step, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	after := noteControlBounds(t, driver, "笔记正文")
	if grown := after.X - before.X; grown < step-8 || grown > step+8 {
		t.Fatalf("the note moved %v px, want about %d", grown, step)
	}
	width, err := windowState(t, model).NoteRailWidth(context.Background())
	if err != nil {
		t.Fatalf("NoteRailWidth: %v", err)
	}
	if width < layout.RailWidth+step-8 || width > layout.RailWidth+step+8 {
		t.Fatalf("stored rail width = %v, want about %v", width, layout.RailWidth+step)
	}
}

// TestNotesToolbarSearchTogglesTheField presses 搜索笔记 instead of the field:
// the field appears under the toolbar with the keyboard in it, and a second
// press hides it and clears what it held.
func TestNotesToolbarSearchTogglesTheField(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("周报"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	createNote(t, driver)
	if err := driver.Type("月报"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "搜索笔记")
	if err := driver.Type("周"); err != nil {
		t.Fatalf("typing after 搜索笔记: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !hasControl(driver, "笔记 周报") || hasControl(driver, "笔记 月报") {
		t.Fatal("搜索笔记 should open the field with the keyboard in it")
	}
	click(t, driver, "搜索笔记")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if hasControl(driver, "过滤笔记") {
		t.Fatal("the second press should hide the field")
	}
	if !hasControl(driver, "笔记 周报") || !hasControl(driver, "笔记 月报") {
		t.Fatal("hiding the field should clear the query")
	}

	// Escape is the other way out, and it clears the query too.
	click(t, driver, "搜索笔记")
	if err := driver.Type("周"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if hasControl(driver, "过滤笔记") {
		t.Fatal("Escape should hide the field")
	}
	if !hasControl(driver, "笔记 月报") {
		t.Fatal("Escape should clear the query")
	}
}

// TestNotesToolbarMakesANote presses 新建笔记: the note is created in the
// selected folder and opens with its title ready to be typed.
func TestNotesToolbarMakesANote(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	click(t, driver, "新建笔记")
	if !hasControl(driver, "笔记正文") {
		t.Fatal("新建笔记 should open the new note's body")
	}
	if err := driver.Type("清单"); err != nil {
		t.Fatalf("typing the new note's title: %v", err)
	}
	advance(t, driver)
	if note := noteByTitle(t, fake, "清单"); note.Node.Title != "清单" {
		t.Fatalf("stored title = %q", note.Node.Title)
	}
}

// TestNotesToolbarCollapsesAndExpands presses 收起全部 and then 展开全部: the
// folder's notes leave the tree and come back, and the command renames itself.
func TestNotesToolbarCollapsesAndExpands(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("周报"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	if !hasControl(driver, "笔记 周报") {
		t.Fatal("the note should be in the tree")
	}
	click(t, driver, "收起全部")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if hasControl(driver, "笔记 周报") {
		t.Fatal("收起全部 should close the folder and hide its notes")
	}
	click(t, driver, "展开全部")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !hasControl(driver, "笔记 周报") {
		t.Fatal("展开全部 should open the folder again")
	}
}

// TestNotesFilterShowsTheMatchingNotes filters the tree by title: 搜索笔记 opens
// the field, and what is typed keeps only the matching notes.
func TestNotesFilterShowsTheMatchingNotes(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("周报"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	createNote(t, driver)
	if err := driver.Type("月报"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "搜索笔记")
	if err := driver.Type("周"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !hasControl(driver, "笔记 周报") || hasControl(driver, "笔记 月报") {
		t.Fatal("the filter should keep only 周报")
	}
}

// TestNotesFilterFindsFolders: the field searches folder names too. A folder that
// matches stays, opened, with the notes inside it; a note outside it goes.
func TestNotesFilterFindsFolders(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("周报"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	createNote(t, driver)
	if err := driver.Type("月报"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "新建文件夹")
	if err := driver.Type("工作"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "确定")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	dragRow(t, driver, "笔记 周报", "文件夹 工作", 0.5)
	advance(t, driver)
	// Fold the folder, so the search has to open the way to its notes itself.
	for hasControl(driver, "笔记 周报") {
		click(t, driver, "文件夹 工作")
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}

	click(t, driver, "搜索笔记")
	if err := driver.Type("工作"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !hasControl(driver, "文件夹 工作") {
		t.Fatal("the filter should keep the folder whose name matches")
	}
	if !hasControl(driver, "笔记 周报") {
		t.Fatal("a folder that matches should bring the notes inside it")
	}
	if hasControl(driver, "笔记 月报") {
		t.Fatal("the filter should hide the notes outside the matched folder")
	}
}

// TestNotesTreeDragIntoAFolder drops a note onto a folder: the tree reports the
// middle of a folder row as a drop into it, and the note moves there.
func TestNotesTreeDragIntoAFolder(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("甲"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	click(t, driver, "新建文件夹")
	if err := driver.Type("工作"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "确定")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}

	dragRow(t, driver, "笔记 甲", "文件夹 工作", 0.5)
	advance(t, driver)
	nodes, err := fake.NoteTree(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	folder := ""
	for _, node := range nodes {
		if node.Kind == domain.NoteKindFolder && node.Title == "工作" {
			folder = node.ID
		}
	}
	if folder == "" {
		t.Fatal("the 工作 folder is gone")
	}
	for _, node := range nodes {
		if node.Kind != domain.NoteKindNote {
			continue
		}
		if node.ParentID != folder {
			t.Fatalf("the note stayed under %q, want it inside 工作", node.ParentID)
		}
	}
}

// TestNotesTreeKeyboardOpensANote walks the tree with the keyboard: the rows
// take the arrows, and Enter opens the row the focus reached.
func TestNotesTreeKeyboardOpensANote(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("甲"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	createNote(t, driver)
	if err := driver.Type("乙"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	click(t, driver, "笔记 甲")
	for _, key := range []gfx.Key{gfx.KeyDown, gfx.KeyEnter} {
		if err := driver.Key(key, 0); err != nil {
			t.Fatal(err)
		}
	}
	click(t, driver, "笔记正文")
	if err := driver.Type("给乙"); err != nil {
		t.Fatalf("typing after the keyboard chose a row: %v", err)
	}
	advance(t, driver)
	note := noteByTitle(t, fake, "乙")
	if len(note.Blocks) == 0 || note.Blocks[0].Text != "给乙" {
		t.Fatalf("the keyboard opened %+v instead of 乙", note.Blocks)
	}
}

// TestNotesTreeDragReorders drags the note 甲 below 乙 in the same folder.
func TestNotesTreeDragReorders(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("甲"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	createNote(t, driver)
	if err := driver.Type("乙"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	from := noteControlBounds(t, driver, "笔记 甲")
	to := noteControlBounds(t, driver, "笔记 乙")
	if err := driver.Press(from.X+from.Width/2, from.Y+from.Height/2, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(to.X+to.Width/2, to.Y+to.Height-4); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(to.X+to.Width/2, to.Y+to.Height-4); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(to.X+to.Width/2, to.Y+to.Height-4, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	nodes, err := fake.NoteTree(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, node := range nodes {
		if node.Kind == domain.NoteKindNote {
			order = append(order, node.Title)
		}
	}
	if len(order) != 2 || order[0] != "乙" || order[1] != "甲" {
		t.Fatalf("order after drag = %v, want [乙 甲]", order)
	}

	// Dragging down past a neighbour lands right below it, not at the end:
	// 乙 goes between 甲 and the note made last.
	createNote(t, driver)
	if err := driver.Type("丙"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	dragRow(t, driver, "笔记 乙", "笔记 丙", 0.75)
	advance(t, driver)
	order = nil
	nodes, err = fake.NoteTree(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range nodes {
		if node.Kind == domain.NoteKindNote {
			order = append(order, node.Title)
		}
	}
	if len(order) != 3 || order[0] != "甲" || order[1] != "丙" || order[2] != "乙" {
		t.Fatalf("order after dragging down = %v, want [甲 丙 乙]", order)
	}
}

// TestNotesImageScaleMenu: the picture's menu sizes it to a fraction of the width it
// draws at by itself — the text column for a picture wider than the page — in one
// step, and one undo puts it back.
func TestNotesImageScaleMenu(t *testing.T) {
	driver, model, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("缩放"); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "wide.png")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, 1400, 700))
	for y := 0; y < 700; y++ {
		for x := 0; x < 1400; x++ {
			canvas.Set(x, y, color.RGBA{R: 30, G: 120, B: 200, A: 255})
		}
	}
	if err := png.Encode(file, canvas); err != nil {
		t.Fatal(err)
	}
	file.Close()
	fake.images.pick = source
	insertPicture(t, driver)
	advance(t, driver)

	body := noteControlBounds(t, driver, "笔记正文")
	if err := driver.ClickButton(body.X+body.Width/2, body.Y+60, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "缩放大小")
	if !shows(driver, "75%") || !shows(driver, "25%") {
		t.Fatalf("the size submenu is missing")
	}
	click(t, driver, "50%")

	column := float64(model.bodyLayout.width)
	block := model.draft.blocks()[0]
	if block.Kind != domain.NoteBlockImage {
		t.Fatalf("the first block is %q, want the picture", block.Kind)
	}
	if width, _ := domain.NoteImageSize(block.ImageWidth, block.ImageHeight, block.ImageScale, column); width > column/2+1 || width < column/2-1 {
		t.Fatalf("50%% of a full-width picture = %v, want %v", width, column/2)
	}
	if fraction := model.imageFraction(0); fraction < 0.4999 || fraction > 0.5001 {
		t.Fatalf("the chosen size reads %v, want 0.5", fraction)
	}

	// One undo puts the picture back at the size it was inserted at — its own pixels,
	// or the whole column for a picture wider than the page.
	natural := domain.NoteImageNaturalFraction(1400, float64(model.bodyLayout.width))
	model.undo()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if fraction := model.imageFraction(0); fraction != natural {
		t.Fatalf("after undo the picture reads %v, want %v", fraction, natural)
	}
}

// TestNotesImageFollowsTheWindow: a picture's width is a fraction of the text column, so
// a wider window draws it wider and the saved fraction does not move.
func TestNotesImageFollowsTheWindow(t *testing.T) {
	driver, model, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("窗口"); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "wide.png")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, 1400, 700))
	for y := 0; y < 700; y++ {
		for x := 0; x < 1400; x++ {
			canvas.Set(x, y, color.RGBA{R: 30, G: 120, B: 200, A: 255})
		}
	}
	if err := png.Encode(file, canvas); err != nil {
		t.Fatal(err)
	}
	file.Close()
	fake.images.pick = source
	insertPicture(t, driver)
	advance(t, driver)

	body := noteControlBounds(t, driver, "笔记正文")
	if err := driver.ClickButton(body.X+body.Width/2, body.Y+60, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "缩放大小")
	click(t, driver, "50%")

	// The column only follows the window while it is below the reading measure's
	// cap, so the test narrows the window first and then widens it inside the cap.
	if err := driver.Resize(900, 800); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	narrow := float64(model.bodyLayout.width)
	block := model.draft.blocks()[0]
	saved := block.ImageScale
	if width, _ := domain.NoteImageSize(block.ImageWidth, block.ImageHeight, saved, narrow); !nearPixel(width, narrow/2) {
		t.Fatalf("the picture is %v wide in a %v column, want half of it", width, narrow)
	}

	if err := driver.Resize(1080, 800); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	wide := float64(model.bodyLayout.width)
	if wide <= narrow {
		t.Fatalf("the column did not grow with the window: %v -> %v", narrow, wide)
	}
	block = model.draft.blocks()[0]
	if block.ImageScale != saved {
		t.Fatalf("the window changed the saved fraction: %v -> %v", saved, block.ImageScale)
	}
	if width, _ := domain.NoteImageSize(block.ImageWidth, block.ImageHeight, block.ImageScale, wide); !nearPixel(width, wide/2) {
		t.Fatalf("after the resize the picture is %v wide in a %v column, want half of it", width, wide)
	}
}

// TestNotesColumnFollowsThePageSize: 笔记设置 sizes the note's page. A4 keeps
// its 794 px sheet and a narrow window shrinks it to the pane instead of
// scrolling it; the scaled mode takes its share of the pane instead.
func TestNotesColumnFollowsThePageSize(t *testing.T) {
	driver, model, _ := newNotesPage(t)
	createNote(t, driver)

	if err := driver.Resize(2400, 900); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if wide := model.bodyLayout.width; wide != pageA4Width {
		t.Fatalf("the A4 page in a wide window is %v wide, want %v", wide, pageA4Width)
	}

	if err := driver.Resize(900, 800); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if narrow, pane := model.bodyLayout.width, model.bodyPane.Width; !nearPixel(float64(narrow), float64(pane-2*pageMargin)) {
		t.Fatalf("the A4 page in a narrow window is %v wide, want the %v pane less its two margins", narrow, pane)
	}

	model.SetPageSize(PageSize{Scale: 0.6})
	if err := driver.Resize(1600, 900); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	want := model.bodyPane.Width * 0.6
	if got := model.bodyLayout.width; !nearPixel(float64(got), float64(want)) {
		t.Fatalf("the 60%% page is %v wide, want %v", got, want)
	}
}

// nearPixel compares two layout measurements to within a pixel.
func nearPixel(got, want float64) bool {
	return got > want-1 && got < want+1
}

// TestNotesImageContextMenu: a secondary press on a picture opens its menu; 复制图片到
// 剪贴板 puts the picture itself (its PNG) on the clipboard, and 删除图片块 takes the
// block out with one undo behind it.
func TestNotesImageContextMenu(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("图片菜单"); err != nil {
		t.Fatal(err)
	}

	source := filepath.Join(t.TempDir(), "wide.png")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, 120, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 120; x++ {
			canvas.Set(x, y, color.RGBA{R: 30, G: 120, B: 200, A: 255})
		}
	}
	if err := png.Encode(file, canvas); err != nil {
		t.Fatal(err)
	}
	file.Close()
	fake.images.pick = source
	insertPicture(t, driver)
	advance(t, driver)

	blocks := noteByTitle(t, fake, "图片菜单").Blocks
	if len(blocks) == 0 || blocks[0].Kind != domain.NoteBlockImage {
		t.Fatalf("blocks = %+v, want the picture first", blocks)
	}
	stored := imageData(t, fake, blocks[0].ImagePath)

	body := noteControlBounds(t, driver, "笔记正文")
	x, y := body.X+body.Width/2, body.Y+60
	if err := driver.ClickButton(x, y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if !shows(driver, "复制图片到剪贴板") || !shows(driver, "删除图片块") {
		t.Fatal("a picture's secondary press should open its menu")
	}

	click(t, driver, "复制图片到剪贴板")
	if got := driver.ClipboardImage(); !bytes.Equal(got, stored) {
		t.Fatalf("clipboard image = %d bytes, want the stored PNG's %d", len(got), len(stored))
	}

	// The menu comes back for the same picture, and its delete takes the block out.
	if err := driver.ClickButton(x, y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "删除图片块")
	advance(t, driver)
	for _, block := range noteByTitle(t, fake, "图片菜单").Blocks {
		if block.Kind == domain.NoteBlockImage {
			t.Fatalf("the picture is still in the note: %+v", block)
		}
	}

	// One undo brings it back: the delete gave the note the keyboard back.
	if err := driver.Chord(gfx.ModifierControl, "z"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)
	blocks = noteByTitle(t, fake, "图片菜单").Blocks
	if len(blocks) == 0 || blocks[0].Kind != domain.NoteBlockImage {
		t.Fatalf("after the undo = %+v", blocks)
	}
}

// TestNotesImageSelectAndLightbox selects a picture and opens it on the second
// press; the lightbox is a modal titled 笔记图片.
func TestNotesImageSelectAndLightbox(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("看图"); err != nil {
		t.Fatal(err)
	}

	source := filepath.Join(t.TempDir(), "wide.png")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, 120, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 120; x++ {
			canvas.Set(x, y, color.RGBA{R: 30, G: 120, B: 200, A: 255})
		}
	}
	if err := png.Encode(file, canvas); err != nil {
		t.Fatal(err)
	}
	file.Close()
	fake.images.pick = source
	insertPicture(t, driver)

	body := noteControlBounds(t, driver, "笔记正文")
	centerX, centerY := body.X+body.Width/2, body.Y+60
	if err := driver.Click(centerX, centerY); err != nil {
		t.Fatal(err)
	}
	if !hasControl(driver, "调整图片高度") {
		t.Fatal("selecting the picture should show its resize handle")
	}
	if err := driver.Click(centerX, centerY); err != nil {
		t.Fatal(err)
	}
	if !shows(driver, "笔记图片") {
		t.Fatal("the second press should open the lightbox")
	}
	// The picture is laid out inside nine tenths of the window, its own aspect
	// kept: a wide picture opens wide instead of in a box of a fixed size.
	view := noteControlBounds(t, driver, "笔记图片预览")
	snapshot := driver.Snapshot()
	if view.Width > float32(snapshot.Width)*0.9+1 || view.Height > float32(snapshot.Height)*0.9+1 {
		t.Fatalf("the lightbox view is %vx%v in a %dx%d window", view.Width, view.Height, snapshot.Width, snapshot.Height)
	}
	if ratio := view.Width / view.Height; ratio < 1.9 || ratio > 2.1 {
		t.Fatalf("the lightbox view is %vx%v, want the picture's 2:1", view.Width, view.Height)
	}
}

// TestNotesImageCopyReEncodesAPicture: a stored JPEG has to be decoded and written
// once as PNG for the clipboard. The copy is still the same picture, not the file.
func TestNotesImageCopyReEncodesAPicture(t *testing.T) {
	driver, _, fake := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("JPEG 图片"); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "photo.jpg")
	picture := image.NewRGBA(image.Rect(0, 0, 90, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 90; x++ {
			picture.Set(x, y, color.RGBA{R: 200, G: 60, B: 20, A: 255})
		}
	}
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(file, picture, nil); err != nil {
		t.Fatal(err)
	}
	file.Close()
	fake.images.pick = source
	insertPicture(t, driver)
	advance(t, driver)

	blocks := noteByTitle(t, fake, "JPEG 图片").Blocks
	if len(blocks) == 0 || blocks[0].Kind != domain.NoteBlockImage {
		t.Fatalf("blocks = %+v, want the picture first", blocks)
	}
	if !strings.HasSuffix(blocks[0].ImagePath, ".jpg") {
		t.Fatalf("stored path = %q, want the JPEG the note keeps", blocks[0].ImagePath)
	}

	body := noteControlBounds(t, driver, "笔记正文")
	x, y := body.X+body.Width/2, body.Y+60
	if err := driver.ClickButton(x, y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "复制图片到剪贴板")
	data := driver.ClipboardImage()
	if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("the clipboard holds %d bytes that are not a PNG", len(data))
	}
	copied, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if bounds := copied.Bounds(); bounds.Dx() != 90 || bounds.Dy() != 40 {
		t.Fatalf("copied picture = %v, want the 90×40 stored JPEG", bounds)
	}
}

// TestNotesRowMenuOpensOnRightClick is the same command as the row's actions key:
// a secondary press anywhere on the row opens the menu for that row.
func TestNotesRowMenuOpensOnRightClick(t *testing.T) {
	driver, _, _ := newNotesPage(t)
	createNote(t, driver)
	if err := driver.Type("右键的笔记"); err != nil {
		t.Fatal(err)
	}
	advance(t, driver)

	pagetest.RightClickText(t, driver, "右键的笔记")
	if !shows(driver, "重命名") || !shows(driver, "删除") {
		t.Fatal("the row menu did not open on a right click")
	}
	// The menu belongs to the row that was pressed: its first command acts on it.
	click(t, driver, "重命名")
	if !hasControl(driver, "确定") {
		t.Fatal("the rename dialog did not open")
	}
}
