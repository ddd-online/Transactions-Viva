package notes

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"transactions/internal/domain"
	"transactions/internal/pages/pagetest"
)

// fakeRepository is one notes workspace in memory: a tree of folders and notes,
// the blocks of every note, and the pictures their blocks name. It stands in for
// the store so the page tests need neither a database nor a shell; the page's
// first Reload creates 我的笔记 through CreateNoteNode, as it does in a new
// workspace.
type fakeRepository struct {
	nodes     map[string]domain.NoteNode
	children  map[string][]string
	notes     map[string]domain.Note
	images    *fakeImages
	clipboard string
	openedURL string
	next      int
}

// fakeImages is the picture side of the fake workspace: the bytes of every
// imported picture, the file the picker answers with, and the file a paste
// would read.
type fakeImages struct {
	files map[string][]byte
	pick  string
	next  int
}

// newFakeRepository returns an empty notes tree and picture store.
func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		nodes:    map[string]domain.NoteNode{},
		children: map[string][]string{},
		notes:    map[string]domain.Note{},
		images:   &fakeImages{files: map[string][]byte{}},
	}
}

func (r *fakeRepository) NoteTree(context.Context) ([]domain.NoteNode, error) {
	var nodes []domain.NoteNode
	var walk func(parent string)
	walk = func(parent string) {
		for _, id := range r.children[parent] {
			nodes = append(nodes, r.nodes[id])
			walk(id)
		}
	}
	walk("")
	return nodes, nil
}

func (r *fakeRepository) Note(_ context.Context, id string) (domain.Note, error) {
	note, ok := r.notes[id]
	if !ok {
		return domain.Note{}, fmt.Errorf("note %q not found", id)
	}
	return note, nil
}

func (r *fakeRepository) CreateNoteNode(_ context.Context, parentID, kind, title string) (domain.NoteNode, error) {
	r.next++
	id := fmt.Sprintf("node-%d", r.next)
	order := 0
	if kids := r.children[parentID]; len(kids) > 0 {
		order = r.nodes[kids[len(kids)-1]].SortOrder + 1
	}
	node := domain.NoteNode{
		ID:        id,
		ParentID:  parentID,
		Kind:      kind,
		Title:     domain.NoteTitle(title),
		SortOrder: order,
		CreatedAt: int64(r.next),
		UpdatedAt: int64(r.next),
	}
	r.nodes[id] = node
	r.children[parentID] = append(r.children[parentID], id)
	if kind == domain.NoteKindNote {
		r.notes[id] = domain.Note{Node: node, Blocks: []domain.NoteBlock{{Kind: domain.NoteBlockText, NoteID: id}}}
	}
	return node, nil
}

func (r *fakeRepository) RenameNoteNode(_ context.Context, id, title string) error {
	node, ok := r.nodes[id]
	if !ok {
		return fmt.Errorf("note node %q not found", id)
	}
	node.Title = domain.NoteTitle(title)
	node.UpdatedAt++
	r.nodes[id] = node
	if note, ok := r.notes[id]; ok {
		note.Node = node
		r.notes[id] = note
	}
	return nil
}

func (r *fakeRepository) DeleteNoteNode(_ context.Context, id string) (domain.NoteDeleted, error) {
	node, ok := r.nodes[id]
	if !ok {
		return domain.NoteDeleted{}, fmt.Errorf("note node %q not found", id)
	}
	deleted := domain.NoteDeleted{}
	var walk func(string)
	walk = func(current string) {
		if current != id && r.nodes[current].Kind == domain.NoteKindNote {
			deleted.NoteIDs = append(deleted.NoteIDs, current)
		}
		if note, ok := r.notes[current]; ok {
			for _, block := range note.Blocks {
				if block.ImagePath != "" {
					deleted.ImagePaths = append(deleted.ImagePaths, block.ImagePath)
				}
			}
			delete(r.notes, current)
		}
		for _, child := range append([]string(nil), r.children[current]...) {
			walk(child)
		}
		delete(r.nodes, current)
		delete(r.children, current)
	}
	if node.Kind == domain.NoteKindNote {
		deleted.NoteIDs = append(deleted.NoteIDs, id)
	}
	walk(id)
	parentID := node.ParentID
	for index, child := range r.children[parentID] {
		if child == id {
			r.children[parentID] = append(r.children[parentID][:index], r.children[parentID][index+1:]...)
			break
		}
	}
	r.renumber(parentID)
	return deleted, nil
}

func (r *fakeRepository) MoveNoteNode(_ context.Context, id, parentID string, position int) error {
	node, ok := r.nodes[id]
	if !ok {
		return fmt.Errorf("note node %q not found", id)
	}
	if _, ok := r.nodes[parentID]; !ok && parentID != "" {
		return fmt.Errorf("parent %q not found", parentID)
	}
	oldParent := node.ParentID
	for index, child := range r.children[oldParent] {
		if child == id {
			r.children[oldParent] = append(r.children[oldParent][:index], r.children[oldParent][index+1:]...)
			break
		}
	}
	kids := r.children[parentID]
	if position < 0 || position > len(kids) {
		position = len(kids)
	}
	kids = append(kids, "")
	copy(kids[position+1:], kids[position:])
	kids[position] = id
	r.children[parentID] = kids
	node.ParentID = parentID
	r.nodes[id] = node
	r.renumber(parentID)
	r.renumber(oldParent)
	return nil
}

// renumber gives one folder's children their positions as sort orders.
func (r *fakeRepository) renumber(parentID string) {
	for index, child := range r.children[parentID] {
		node := r.nodes[child]
		node.SortOrder = index
		r.nodes[child] = node
	}
}

func (r *fakeRepository) SetNoteNodeExpanded(_ context.Context, id string, expanded bool) error {
	node, ok := r.nodes[id]
	if !ok {
		return fmt.Errorf("note node %q not found", id)
	}
	node.Expanded = expanded
	r.nodes[id] = node
	return nil
}

func (r *fakeRepository) SetNoteFoldersExpanded(_ context.Context, expanded bool) error {
	for id, node := range r.nodes {
		if node.Kind != domain.NoteKindFolder {
			continue
		}
		node.Expanded = expanded
		r.nodes[id] = node
	}
	return nil
}

func (r *fakeRepository) SaveNote(_ context.Context, note domain.Note) (domain.Note, error) {
	if _, ok := r.nodes[note.Node.ID]; !ok {
		return domain.Note{}, fmt.Errorf("note %q not found", note.Node.ID)
	}
	note.Node.Title = domain.NoteTitle(note.Node.Title)
	note.Node.UpdatedAt++
	blocks := make([]domain.NoteBlock, len(note.Blocks))
	copy(blocks, note.Blocks)
	if len(blocks) == 0 {
		blocks = []domain.NoteBlock{{Kind: domain.NoteBlockText, NoteID: note.Node.ID}}
	}
	for index := range blocks {
		blocks[index].NoteID = note.Node.ID
		blocks[index].SortOrder = index
		if blocks[index].ID == "" {
			r.next++
			blocks[index].ID = fmt.Sprintf("block-%d", r.next)
		}
	}
	note.Blocks = blocks
	r.nodes[note.Node.ID] = note.Node
	r.notes[note.Node.ID] = note
	return note, nil
}

// fakeWindow is the per-workspace view state in memory: the note opened last,
// the tree column's width and whether it is hidden, and whether the outline is
// open.
type fakeWindow struct {
	lastNote    string
	railWidth   float32
	railHidden  bool
	outlineOpen bool
}

func (w *fakeWindow) LastNoteID(context.Context) (string, error) { return w.lastNote, nil }

func (w *fakeWindow) SetLastNoteID(_ context.Context, id string) error {
	w.lastNote = id
	return nil
}

func (w *fakeWindow) NoteRailWidth(context.Context) (float32, error) { return w.railWidth, nil }

func (w *fakeWindow) SetNoteRailWidth(_ context.Context, width float32) error {
	w.railWidth = width
	return nil
}

func (w *fakeWindow) NoteRailHidden(context.Context) (bool, error) { return w.railHidden, nil }

func (w *fakeWindow) SetNoteRailHidden(_ context.Context, hidden bool) error {
	w.railHidden = hidden
	return nil
}

func (w *fakeWindow) NoteOutlineOpen(context.Context) (bool, error) { return w.outlineOpen, nil }

func (w *fakeWindow) SetNoteOutlineOpen(_ context.Context, open bool) error {
	w.outlineOpen = open
	return nil
}

// commands are the shell's picture capabilities over the fake store: the picker
// answers with images.pick, an imported picture is kept as the bytes of the
// source file under notes/<noteID>/, and the clipboard is the driver's.
func (r *fakeRepository) commands() Commands {
	return Commands{
		PickImage:   r.PickImage,
		ImportImage: r.ImportImage,
		CopyImage:   r.CopyImage,
		LoadImage:   r.LoadImage,
		LoadView:    r.LoadView,
		CopyText:    r.CopyText,
		OpenURL:     r.OpenURL,
	}
}

func (r *fakeRepository) CopyText(value string) error {
	r.clipboard = value
	return nil
}

// OpenURL records the address a click on a link handed to the browser.
func (r *fakeRepository) OpenURL(target string) error {
	r.openedURL = target
	return nil
}

func (r *fakeRepository) PickImage() (string, error) { return r.images.pick, nil }

func (r *fakeRepository) ImportImage(noteID, source string) (string, int, int, error) {
	data, err := os.ReadFile(source)
	if err != nil {
		return "", 0, 0, err
	}
	return r.storeImage(noteID, data, filepath.Ext(source))
}

// storeImage keeps one picture's bytes under notes/<noteID>/ and reports its
// size, as the shell's import does.
func (r *fakeRepository) storeImage(noteID string, data []byte, extension string) (string, int, int, error) {
	picture, err := decodeImage(data)
	if err != nil {
		return "", 0, 0, err
	}
	if extension == "" {
		extension = ".png"
	}
	r.images.next++
	relative := path.Join("notes", noteID, fmt.Sprintf("picture-%d%s", r.images.next, extension))
	r.images.files[relative] = data
	bounds := picture.Bounds()
	return relative, bounds.Dx(), bounds.Dy(), nil
}

func (r *fakeRepository) LoadImage(relative string, _ int) (gfx.Bitmap, error) {
	return r.loadImage(relative)
}

func (r *fakeRepository) LoadView(relative string, _ int) (gfx.Bitmap, error) {
	return r.loadImage(relative)
}

func (r *fakeRepository) loadImage(relative string) (gfx.Bitmap, error) {
	data, ok := r.images.files[relative]
	if !ok {
		return gfx.Bitmap{}, fmt.Errorf("image %q not found", relative)
	}
	picture, err := decodeImage(data)
	if err != nil {
		return gfx.Bitmap{}, err
	}
	return bitmapOf(picture), nil
}

// CopyImage puts the stored picture on the driver's clipboard the way the
// shell's copy does: a PNG goes as its stored bytes, anything else is decoded
// and written once as PNG.
func (r *fakeRepository) CopyImage(relative string) error {
	data, ok := r.images.files[relative]
	if !ok {
		return fmt.Errorf("image %q not found", relative)
	}
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return app.SetClipboardImage(data)
	}
	picture, err := decodeImage(data)
	if err != nil {
		return err
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, picture); err != nil {
		return err
	}
	return app.SetClipboardImage(buffer.Bytes())
}

// decodeImage reads a stored PNG or JPEG, the two formats the fake keeps.
func decodeImage(data []byte) (image.Image, error) {
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return png.Decode(bytes.NewReader(data))
	}
	return jpeg.Decode(bytes.NewReader(data))
}

// bitmapOf converts a decoded picture into the canvas's premultiplied BGRA
// pixels, the shape the page paints.
func bitmapOf(picture image.Image) gfx.Bitmap {
	rgba := image.NewRGBA(image.Rect(0, 0, picture.Bounds().Dx(), picture.Bounds().Dy()))
	draw.Draw(rgba, rgba.Bounds(), picture, picture.Bounds().Min, draw.Src)
	width, height := rgba.Rect.Dx(), rgba.Rect.Dy()
	pixels := make([]byte, width*height*4)
	for y := range height {
		source := rgba.Pix[y*rgba.Stride:]
		target := pixels[y*width*4:]
		for x := range width {
			s := source[x*4 : x*4+4]
			d := target[x*4 : x*4+4]
			d[0], d[1], d[2], d[3] = s[2], s[1], s[0], s[3]
		}
	}
	return gfx.Bitmap{Pix: pixels, Width: width, Height: height, Stride: width * 4}
}

// newNotesPage drives the 笔记 page over an empty in-memory workspace. The page's
// first Reload makes the default folder, so the fixture starts as a new
// workspace does and the tests have no shell to navigate.
//
// It uses pagetest.RunWith's driver — the light theme at the page-test viewport —
// with the page's wheel capability wired the way the shell wires it: the note's
// body keeps its own scroll offset, so the wheel reaches the page through Scroll
// rather than through the framework's default area stepping.
func newNotesPage(t *testing.T) (*app.Driver, *Model, *fakeRepository) {
	t.Helper()
	repo := newFakeRepository()
	model := New()
	model.SetDataSource(Sources{Tree: repo, Window: &fakeWindow{}})
	model.SetCommands(repo.commands())
	driver := pagetest.RunWith(t, model.View, pagetest.Options{OnScroll: model.Scroll})
	return driver, model, repo
}

// noteByTitle finds the only note whose title is title and reads it back from
// the fake workspace.
func noteByTitle(t *testing.T, repo *fakeRepository, title string) domain.Note {
	t.Helper()
	ctx := context.Background()
	nodes, err := repo.NoteTree(ctx)
	if err != nil {
		t.Fatalf("NoteTree: %v", err)
	}
	for _, node := range nodes {
		if node.Kind != domain.NoteKindNote || node.Title != title {
			continue
		}
		note, err := repo.Note(ctx, node.ID)
		if err != nil {
			t.Fatalf("Note: %v", err)
		}
		return note
	}
	t.Fatalf("no note titled %q in the workspace", title)
	return domain.Note{}
}

// click presses the middle of the control with the given name, as a user would.
func click(t *testing.T, driver *app.Driver, name string) {
	t.Helper()
	pagetest.Click(t, driver, name)
}

// shows reports whether the page paints text containing want.
func shows(driver *app.Driver, want string) bool {
	return pagetest.Shows(driver, want)
}

// painted reports whether a line of text is painted exactly as want. It is shows
// for a menu row: the band carries controls whose names contain the menu's words —
// 插入分隔线 beside 分隔线 — so a menu's offer has to read as that exact row.
func painted(driver *app.Driver, want string) bool {
	for _, label := range driver.Snapshot().Labels {
		if label.Value == want {
			return true
		}
	}
	return false
}

// advance waits out the editor's save pause and pumps the frame the page asked
// for.
func advance(t *testing.T, driver *app.Driver) {
	t.Helper()
	pagetest.Advance(t, driver, 700*time.Millisecond)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
}

// noteTextBounds finds the painted text equal to value, which locates a block or
// a picture on the body.
func noteTextBounds(t *testing.T, driver *app.Driver, value string) gfx.Rect {
	t.Helper()
	for _, label := range driver.Snapshot().Labels {
		if label.Value == value {
			return label.Bounds
		}
	}
	t.Fatalf("no painted text %q on screen", value)
	return gfx.Rect{}
}

// noteControlBounds finds one control by its name.
func noteControlBounds(t *testing.T, driver *app.Driver, name string) gfx.Rect {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == name && !hit.IsLabel {
			return hit.Bounds
		}
	}
	t.Fatalf("no control named %q on screen", name)
	return gfx.Rect{}
}

// hoverBlock moves the pointer onto a block so its grip is painted.
func hoverBlock(t *testing.T, driver *app.Driver, text string) {
	t.Helper()
	bounds := noteTextBounds(t, driver, text)
	if err := driver.Move(bounds.X-16, bounds.Y+bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
}

// blockBand finds the wash the body paints behind a block: a rounded rectangle
// that starts left of the block's painted row and reaches past it, one line tall.
// The grip's own box is square and narrow, so it cannot pass for one.
func blockBand(driver *app.Driver, row gfx.Rect) (gfx.Rect, bool) {
	for _, primitive := range driver.Snapshot().Primitives {
		if primitive.Kind != app.RectanglePrimitive || primitive.Radius <= 0 {
			continue
		}
		bounds := primitive.Bounds
		if bounds.X >= row.X || bounds.Width <= row.Width || bounds.Height != row.Height {
			continue
		}
		if bounds.Y > row.Y || bounds.Y+bounds.Height < row.Y+row.Height {
			continue
		}
		return bounds, true
	}
	return gfx.Rect{}, false
}

// typeDivider types the three marks that turn an empty block into a rule.
func typeDivider(t *testing.T, driver *app.Driver) {
	t.Helper()
	for range 3 {
		if err := driver.Type("-"); err != nil {
			t.Fatal(err)
		}
	}
}

// dividerRule finds the hairline the body paints for a divider: one logical pixel
// tall and as wide as the text column.
func dividerRule(driver *app.Driver, column float32) (gfx.Rect, bool) {
	for _, primitive := range driver.Snapshot().Primitives {
		bounds := primitive.Bounds
		if primitive.Kind != app.RectanglePrimitive || bounds.Height > 1.5 {
			continue
		}
		if bounds.Width < column*0.9 || bounds.Width > column*1.1 {
			continue
		}
		return bounds, true
	}
	return gfx.Rect{}, false
}

// buttonFill finds the wash a band button paints when it is the block's own kind: the
// rounded fill lands exactly on the button's rect, and a button that is not the kind
// paints none.
func buttonFill(t *testing.T, driver *app.Driver, label string) (gfx.Rect, bool) {
	t.Helper()
	var button gfx.Rect
	found := false
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == label {
			button, found = hit.Bounds, true
		}
	}
	if !found {
		t.Fatalf("no control named %q", label)
	}
	for _, primitive := range driver.Snapshot().Primitives {
		if primitive.Kind != app.RectanglePrimitive || primitive.Radius <= 0 {
			continue
		}
		b := primitive.Bounds
		if b.X == button.X && b.Y == button.Y && b.Width == button.Width && b.Height == button.Height {
			return b, true
		}
	}
	return gfx.Rect{}, false
}

// noteHitRole is the role of the control named name, or zero when the name is
// only painted text.
func noteHitRole(t *testing.T, driver *app.Driver, name string) gfx.Role {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == name && !hit.IsLabel {
			return hit.Role
		}
	}
	return 0
}

// markLeftOfGrip is the icon painted in the gutter just left of a grip, as the
// box the triangles of its strokes cover. The grip's own mark sits inside the
// grip's box; vector text paints triangles too, so the search stays in the few
// points of gutter between the grip and the pane's edge, where only this mark
// stands.
func markLeftOfGrip(driver *app.Driver, grip gfx.Rect) (gfx.Rect, bool) {
	left, top := float32(1e9), float32(1e9)
	right, bottom := float32(-1e9), float32(-1e9)
	found := false
	for _, primitive := range driver.Snapshot().Primitives {
		if primitive.Kind != app.TrianglePrimitive {
			continue
		}
		x0, y0 := primitive.Points[0].X, primitive.Points[0].Y
		x1, y1 := x0, y0
		for _, point := range primitive.Points[1:] {
			x0, y0 = min(x0, point.X), min(y0, point.Y)
			x1, y1 = max(x1, point.X), max(y1, point.Y)
		}
		if x1 > grip.X || x0 < grip.X-40 || y1 < grip.Y-8 || y0 > grip.Y+grip.Height+8 {
			continue
		}
		left, top = min(left, x0), min(top, y0)
		right, bottom = max(right, x1), max(bottom, y1)
		found = true
	}
	return gfx.Rect{X: left, Y: top, Width: right - left, Height: bottom - top}, found
}

// writeLongNote writes a note whose body is taller than its pane: title, then
// lines of text, one per block.
func writeLongNote(t *testing.T, driver *app.Driver, title string, lines int) {
	t.Helper()
	createNote(t, driver)
	if err := driver.Type(title); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "笔记正文")
	for index := range lines {
		if err := driver.Type(fmt.Sprintf("第%d行", index+1)); err != nil {
			t.Fatal(err)
		}
		if err := driver.Key(gfx.KeyEnter, 0); err != nil {
			t.Fatal(err)
		}
	}
	advance(t, driver)
	// The caret ended on the last line, so the view is at the end of the note:
	// scroll it back to the first line for what the test does next.
	last := noteTextBounds(t, driver, fmt.Sprintf("第%d行", lines))
	if err := driver.Scroll(gfx.ScrollEvent{
		X: last.X + 40, Y: last.Y + last.Height/2, DeltaY: -100000,
	}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
}

// footerReading reads the figure the note's footer paints after a label: the next
// text on the label's own line.
func footerReading(t *testing.T, driver *app.Driver, label string) string {
	t.Helper()
	var line gfx.Rect
	found := false
	for _, painted := range driver.Snapshot().Labels {
		if painted.Value == label {
			line, found = painted.Bounds, true
		}
	}
	if !found {
		t.Fatalf("the footer does not name %q", label)
	}
	value, valueX := "", float32(1e9)
	for _, painted := range driver.Snapshot().Labels {
		if painted.Bounds.Y-line.Y > 2 || line.Y-painted.Bounds.Y > 2 {
			continue
		}
		if painted.Bounds.X < line.X+line.Width-1 || painted.Bounds.X >= valueX {
			continue
		}
		value, valueX = painted.Value, painted.Bounds.X
	}
	if value == "" {
		t.Fatalf("the footer paints no figure after %q", label)
	}
	return value
}

// windowState is the fake per-workspace view state the page was given.
func windowState(t *testing.T, model *Model) *fakeWindow {
	t.Helper()
	window, ok := model.window.(*fakeWindow)
	if !ok {
		t.Fatalf("the notes page has window state %T, want *fakeWindow", model.window)
	}
	return window
}

// imageData is one stored picture's bytes, failing when the fake has no such file.
func imageData(t *testing.T, repo *fakeRepository, relative string) []byte {
	t.Helper()
	data, ok := repo.images.files[relative]
	if !ok {
		t.Fatalf("no stored image %q in the fake workspace", relative)
	}
	return data
}

// imageSize decodes one stored picture and reports its pixel size.
func imageSize(t *testing.T, repo *fakeRepository, relative string) (int, int) {
	t.Helper()
	picture, err := decodeImage(imageData(t, repo, relative))
	if err != nil {
		t.Fatalf("decode stored image %q: %v", relative, err)
	}
	bounds := picture.Bounds()
	return bounds.Dx(), bounds.Dy()
}

// openRowMenu presses the actions button of the tree row named name, which the
// row shows under the pointer: the pointer goes onto the row first, then onto
// the button that appears at its right.
func openRowMenu(t *testing.T, driver *app.Driver, name string) {
	t.Helper()
	row := noteControlBounds(t, driver, name)
	if err := driver.Move(row.X+row.Width/2, row.Y+row.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "更多操作 "+strings.TrimPrefix(name, "笔记 "))
}

// dragRow drags the row named from onto the row named to, at share down that
// row: under half drops before it, over half after it.
func dragRow(t *testing.T, driver *app.Driver, from, to string, share float32) {
	t.Helper()
	source := noteControlBounds(t, driver, from)
	target := noteControlBounds(t, driver, to)
	x, y := target.X+target.Width/2, target.Y+target.Height*share
	if err := driver.Press(source.X+source.Width/2, source.Y+source.Height/2, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := driver.Move(x, y); err != nil {
			t.Fatal(err)
		}
	}
	if err := driver.Release(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
}

// insertPicture inserts a picture through the body's "/" menu, the only visible
// insert command now that the page band is gone.
func insertPicture(t *testing.T, driver *app.Driver) {
	t.Helper()
	click(t, driver, "笔记正文")
	if err := driver.Type("/"); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "图片")
	advance(t, driver)
}

// createNote makes a note in the selected folder through the column's 新建笔记
// command, which the shell's tree no longer duplicates in a row menu.
func createNote(t *testing.T, driver *app.Driver) {
	t.Helper()
	click(t, driver, "新建笔记")
}

// hasControl and clickLast are this package's names for the harness verbs; the
// walk itself lives in pagetest.
func hasControl(driver *app.Driver, name string) bool { return pagetest.HasControl(driver, name) }

func clickLast(t *testing.T, driver *app.Driver, name string) { pagetest.ClickLast(t, driver, name) }

// linkMark and boldMark build one mark for a literal list.
func linkMark(start, end int, target string) domain.NoteMark {
	return domain.NoteMark{Kind: domain.MarkLink, Start: start, End: end, Target: target}
}

func boldMark(start, end int) domain.NoteMark {
	return domain.NoteMark{Kind: domain.MarkBold, Start: start, End: end}
}

func strikeMark(start, end int) domain.NoteMark {
	return domain.NoteMark{Kind: domain.MarkStrike, Start: start, End: end}
}

// linkMarks is a block's link marks in order: the tests that only care about links
// read them through this, whatever else the block carries.
func linkMarks(block domain.NoteBlock) []domain.NoteMark {
	kept := make([]domain.NoteMark, 0, len(block.Marks))
	for _, mark := range block.Marks {
		if mark.Kind == domain.MarkLink {
			kept = append(kept, mark)
		}
	}
	return kept
}

// boldMarks is a block's bold runs in order.
func boldMarks(block domain.NoteBlock) []domain.NoteMark {
	kept := make([]domain.NoteMark, 0, len(block.Marks))
	for _, mark := range block.Marks {
		if mark.Kind == domain.MarkBold {
			kept = append(kept, mark)
		}
	}
	return kept
}

// strikeMarks is a block's 删除线 runs in order.
func strikeMarks(block domain.NoteBlock) []domain.NoteMark {
	kept := make([]domain.NoteMark, 0, len(block.Marks))
	for _, mark := range block.Marks {
		if mark.Kind == domain.MarkStrike {
			kept = append(kept, mark)
		}
	}
	return kept
}

// sameMarks compares two mark lists in order.
func sameMarks(left, right []domain.NoteMark) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
