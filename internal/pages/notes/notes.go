// Package notes is the 笔记 section: a tree of folders and notes on the left and
// the open note on the right. A folder may hold folders and notes, a note is
// always a leaf, and the root holds folders only. The body of a note is a list
// of blocks — headings h1-h5, text and pictures — painted by its own editor,
// because the framework's text controls paint one font size and cannot claim
// Enter, Backspace or the arrow keys while the platform is editing.
//
// The page owns no SQL and no files: the workspace reaches it as Repository and
// WindowState through SetDataSource, and pictures, the file dialog and the
// clipboard reach it as Commands from the shell.
package notes

import (
	"context"
	"fmt"
	"strings"
	"time"

	vivacomponents "github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components"
	"transactions/internal/components/emptystate"
	"transactions/internal/components/imageviewer"
	"transactions/internal/components/layout"
	"transactions/internal/components/semantic"
	"transactions/internal/components/state"
	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
	"transactions/internal/pages/page"
)

// saveDelay is how long the editor waits after the last keystroke before it
// writes, the same 600 ms 日记 uses.
const saveDelay = 600 * time.Millisecond

// treeIndent is one level of the notes tree.
const treeIndent = 16

// leafInset is how far a row without a chevron starts past the tree's own inset:
// a branch gives its chevron 24 pixels (Viva's tree), and a note — or a folder
// that holds nothing and so has none — takes the same room, so the icons of a
// level line up down the column.
const leafInset float32 = 24

// railMinWidth and editorMinWidth are how far the divider between the two
// columns may travel: the tree still fits its title and its four commands, and
// the note keeps a measure that reads.
const (
	railMinWidth   float32 = 240
	editorMinWidth float32 = 420
)

// outlineIndent is one heading level's step in the rail's outline; H5 therefore
// stands four steps in.
const outlineIndent float32 = 12

// savePhase is what the header says about the draft.
type savePhase uint8

const (
	saveSaved savePhase = iota
	savePending
	saveFailed
)

// Commands are the shell's picture and export capabilities. The page never
// opens a file: it asks for a picture's path, imports it into the workspace,
// loads a bitmap to paint, pastes the clipboard's picture, or asks the shell
// to save a snapshot of the current note in one of the export formats.
type Commands struct {
	// PickImage opens the platform's picture dialog and returns one path.
	PickImage func() (string, error)
	// ImportImage copies source into notes/<noteID>/ and returns the stored
	// path relative to data/assets plus the picture's pixel size.
	ImportImage func(noteID, source string) (string, int, int, error)
	// PasteImage stores the clipboard's picture the way ImportImage does.
	PasteImage func(noteID string) (string, int, int, error)
	// CopyImage puts a stored picture on the system clipboard as the picture
	// itself, so any application's Paste inserts it. The shell decodes and writes
	// what the clipboard takes; the page only names the stored file.
	CopyImage func(relative string) error
	// LoadImage decodes a stored picture for painting.
	LoadImage func(relative string, maxEdge int) (gfx.Bitmap, error)
	// LoadView decodes a stored picture's view copy: the same picture, already
	// scaled and encoded at import, so opening a note or its lightbox does not
	// decode a camera original. Optional: LoadImage stands in when it is nil.
	LoadView func(relative string, maxEdge int) (gfx.Bitmap, error)
	// CopyText puts a block's source text on the system clipboard.
	CopyText func(string) error
	// OpenURL opens a text link's address in the user's browser.
	OpenURL func(string) error
	// ExportNote writes a snapshot of the current note in the given format. The
	// shell asks for a destination with the platform's save dialog and returns
	// the chosen path, or an empty path when the dialog was canceled.
	ExportNote func(note domain.Note, format domain.NoteExportFormat) (string, error)
}

// treeRow is one visible row of the tree: the node it shows and how deep the
// tree has it.
type treeRow struct {
	node  string
	depth int
}

// outlineItem is one heading in the note's outline: the block it belongs to, its
// level and its words. It is derived from the draft, never stored.
type outlineItem struct {
	block int
	level int
	text  string
}

// railView is what the left rail shows: the notes directory or the open note's
// outline. It is view state, not note data, and the page starts in the
// directory on every launch.
type railView uint8

const (
	railDirectory railView = iota
	railOutline
)

// nodeForm is the 新建文件夹 / 重命名 dialog.
type nodeForm struct {
	open   bool
	mode   string // "folder" (create) or "rename"
	node   string // the node renamed
	parent string // the folder a new folder goes into
	field  ui.Field
	// err is the sentence under the field: what stopped the last 确定. errOn is
	// the field's text when it was set, so the first keystroke clears it.
	err   string
	errOn string
}

// deleteForm is the confirmation for a node and its subtree.
type deleteForm struct {
	open  bool
	node  string
	title string
}

// Repository is the workspace data the 笔记 page reads and writes: the tree,
// one note with its blocks, and the node / block commands.
type Repository interface {
	NoteTree(ctx context.Context) ([]domain.NoteNode, error)
	Note(ctx context.Context, id string) (domain.Note, error)
	CreateNoteNode(ctx context.Context, parentID, kind, title string) (domain.NoteNode, error)
	RenameNoteNode(ctx context.Context, id, title string) error
	DeleteNoteNode(ctx context.Context, id string) (domain.NoteDeleted, error)
	MoveNoteNode(ctx context.Context, id, parentID string, position int) error
	SetNoteNodeExpanded(ctx context.Context, id string, expanded bool) error
	SetNoteFoldersExpanded(ctx context.Context, expanded bool) error
	SaveNote(ctx context.Context, note domain.Note) (domain.Note, error)
}

// WindowState is the per-workspace view state the page keeps across launches:
// the note opened last, and the tree column's width and whether it was hidden.
// It is not note data, so it has its own seam.
type WindowState interface {
	LastNoteID(ctx context.Context) (string, error)
	SetLastNoteID(ctx context.Context, id string) error
	NoteRailWidth(ctx context.Context) (float32, error)
	SetNoteRailWidth(ctx context.Context, width float32) error
	NoteRailHidden(ctx context.Context) (bool, error)
	SetNoteRailHidden(ctx context.Context, hidden bool) error
}

var (
	_ page.Page          = (*Model)(nil)
	_ page.EnterReloader = (*Model)(nil)
	_ page.Scroller      = (*Model)(nil)
	_ page.Overlayer     = (*Model)(nil)
)

// Model is the 笔记 page's state.
type Model struct {
	repo   Repository
	window WindowState
	cmds   Commands

	// nodes and children are the whole tree; rows are the visible part of it,
	// rebuilt when the tree, a fold or the filter changed, and tree is the Viva
	// tree that shows them.
	nodes     map[string]domain.NoteNode
	children  map[string][]string
	rows      []treeRow
	rowsDirty bool
	expanded  map[string]bool
	tree      ui.TreeState
	// linkEditor is the 链接 popup, linkPress a press on a link's words that may
	// become a drag or a click, and linkHits the fragments the body painted last.
	linkEditor linkEditorState
	linkPress  linkPress
	linkHits   []linkHit
	// linkCaretStart and linkCaretEnd are the selection the last snap saw, so a
	// caret stepping through a link knows which way it was going.
	linkCaretStart int
	linkCaretEnd   int
	// linkTip is the address tooltip of the link under the pointer.
	linkTip vivacomponents.HoverTooltip
	// rowKeys name a node's row for the tree, so a row keeps its focus and its
	// identity while rows open and close above it. nextRowKey hands them out.
	rowKeys    map[string]int
	nextRowKey int
	// rowMenu is the actions menu of one row, opened by its "…" button.
	rowMenu rowMenuState
	// noteMenu is the band's note-info dropdown: created and updated times.
	noteMenu bool
	// headingMenu is the band's heading dropdown: the five levels as icon keys.
	headingMenu bool
	// bandWidth is the editor pane's width from the last body layout, used by
	// the band to keep the path only when it has room.
	bandWidth float32
	// codeScroll is each code block's horizontal offset, keyed by block index.
	// It is view state, not note data.
	codeScroll map[int]float32
	// codeMenu is the code block's language menu, and codeActions are the header
	// actions the last paint declared.
	codeMenu    codeMenuState
	codeActions []codeAction
	// node is the selected tree row (a folder or a note), selected the open
	// note. They differ while a folder is selected.
	node     string
	selected string

	// filter is the title search: filterText is what it holds and filterID its
	// identity. searchOpen says whether the toolbar's 搜索笔记 has it showing,
	// and findFocus asks the paint that shows it to put the keyboard in it.
	filter     ui.Field
	filterText string
	filterID   gfx.ID
	searchOpen bool
	findFocus  bool

	// split is the divider between the tree and the note: Pos is the tree's
	// width, kept in pixels so a wider window gives the extra room to the note.
	// railLoaded is true once the stored width was read, and railDragged the
	// last paint's drag state, so the width is written when the drag ends.
	split       ui.SplitterState
	railLoaded  bool
	railDragged bool
	// railHidden hides the tree column: the note then has the whole window,
	// which is what the band's panel button is for.
	railHidden bool
	// railView is what the left rail shows: the notes directory or the open
	// note's outline. railMenu is the mode menu under the rail's header button.
	// The page starts in the directory on every launch.
	railView railView
	railMenu bool
	// outline is the note's headings in document order, rebuilt when an edit
	// marks it dirty; outlineActive is the section the reader is in, and
	// outlineList is the rail's keyboard and scrolling state.
	outline       []outlineItem
	outlineActive int
	outlineList   ui.ListState
	// outlineDirty says an edit since the last paint changed the blocks the
	// outline reads. The rail is declared before the body, so the outline is
	// rebuilt at the start of the paint, not inside the body's layout.
	outlineDirty bool

	// title is the note's title field, titleText its last read value and
	// titleID its identity in the band.
	title     ui.Field
	titleText string
	titleID   gfx.ID

	bodyKey    gfx.ID
	bodyDraw   func(*ui.DrawContext)
	bodyInput  ui.Handlers
	bodyLayout bodyLayout
	// wraps caches each line's row breaks from the last layout, keyed by block, so
	// typing in one block re-measures that block and nothing else. It is dropped
	// when the column's width changes, the only other thing the breaks depend on.
	wraps map[int]lineWrap
	// scroll is the body's offset, as the scroll area last had it; the caret moves
	// it before the area places the blocks. caretShown is the caret the body last
	// brought into view, and caretViewport the height it brought it into: a caret
	// that did not move leaves the scroll where the user put it.
	scroll        float32
	caretShown    int
	caretViewport float32
	// selectedImage is the picture block the user clicked, or -1.
	selectedImage int

	// draft owns the save state and undo history for the document.
	draft draft
	// chars, words and images are what the footer reads, kept from the last change:
	// countsDirty says a write happened since, so the paint recounts once instead of
	// walking the whole note every frame.
	chars, words, images int
	countsDirty          bool

	// drag and drop between blocks. column is the body's layout: the text
	// control and the grip of the block it shows.
	blockDrag  ui.DragState
	hoverBlock int
	dragBlock  int
	// gripHover is the block whose grip the pointer is on, or -1: the handle
	// marks its block (see blockWash).
	gripHover int
	// dropSlot is the insertion slot the drag would land in, or -1 while the
	// pointer cannot reorder. A slot is between blocks: 0 before the first,
	// len(blocks) after the last. dragScrollDir paces edge auto-scrolling for
	// the active drag.
	dropSlot      int
	dragScrollDir int
	dragScrollAt  time.Duration
	// flashBlock is the block a reorder just settled on; its wash fades over
	// blockFlashDuration so the user sees where the block went.
	flashBlock int
	flashUntil time.Duration
	blockMenu  blockMenuState
	resize     resizeState
	column     blockColumn
	// area is the body's scroll area as the last paint declared it: the wheel and
	// a drag on its bar reach it between paints.
	area *ui.ScrollState
	// gripBlock is the block whose grip the last paint declared, or -1: the press
	// that starts a drag is on it, so a drag takes its block from here. gripID is
	// that grip's identity, which the wheel over the gutter names.
	gripBlock int
	gripID    gfx.ID

	// pictures: the open note's decoded blocks and the lightbox's one picture
	imageEffect    *ui.EffectState[map[string]gfx.Bitmap, noteImageKey]
	noteImages     map[string]gfx.Bitmap
	lightboxEffect *ui.EffectState[gfx.Bitmap, string]
	lightbox       lightbox
	viewer         *imageviewer.Viewer

	// dialogs
	form   nodeForm
	remove deleteForm

	toaster      ui.Toaster
	errorMessage string

	// focusTitle asks the next paint to put the keyboard in the title, which a
	// note just created does.
	focusTitle bool

	// measure and measureTheme are the last paint's canvas and theme, kept only
	// for the text measurements the movements and the caret hit test need
	// between paints (there is no other way to measure a proportional face).
	// Nothing else is painted through them.
	now      time.Duration
	undoneAt time.Duration
	canvas   *gfx.Canvas
	theme    *ui.Theme
	bodyPane gfx.Rect
	// pageSize is how wide the body's page is; 笔记设置 owns it and the shell
	// keeps it current through SetPageSize.
	pageSize PageSize
	slash    slashState
	// imageMenu is the picture block's right-click menu: the block it commands and
	// the point under the pointer it hangs from.
	imageMenu   imageMenuState
	pickPending bool
	focusBody   bool

	// imageKey names the pictures the open note shows, so the effect that decodes
	// them runs again whenever that set changes.
	imageKey noteImageKey

	// defaultFolder is set once the first entry to an empty tree made the
	// default folder, so a failure is not retried every entry.
	defaultFolder bool
	// loaded is true after the tree was read at least once.
	loaded bool
}

// noteImageKey says whose pictures to decode: the note it is showing, and the stored
// paths of that note's picture blocks. The paths are in the key because a picture can
// be in the note on screen before it is in the saved one — a decode that read the
// saved note left a just-inserted picture grey until the page was left and entered
// again. A note opened again keeps its decoded copy, so entering it costs nothing.
type noteImageKey struct {
	note  string
	paths string
}

// PageSize is how wide the note's page is: A4's fixed sheet, or a share of the
// editor pane. 笔记设置 chooses it and the shell hands it in with SetPageSize.
type PageSize struct {
	A4    bool
	Scale float32 // the pane's share, 0.5 to 1, when A4 is false
}

// SetPageSize changes the width of the note's page. The page repaints from it
// on the next frame; no note has to be reopened, because the page is a measure
// and not part of the document.
func (m *Model) SetPageSize(size PageSize) {
	if size.Scale <= 0 {
		size.Scale = 0.8
	}
	size.Scale = min(max(size.Scale, 0.5), 1)
	m.pageSize = size
}

// New returns the page with nothing loaded; desktop calls SetDataSource once a
// workspace is open.
func New() *Model {
	m := &Model{
		nodes:         map[string]domain.NoteNode{},
		children:      map[string][]string{},
		expanded:      map[string]bool{},
		rowKeys:       map[string]int{},
		noteImages:    map[string]gfx.Bitmap{},
		selectedImage: -1,
		caretShown:    -1,
		hoverBlock:    -1,
		gripHover:     -1,
		dragBlock:     -1,
		dropSlot:      -1,
		flashBlock:    -1,
		blockMenu:     blockMenuState{block: -1},
		resize:        resizeState{block: -1},
		imageMenu:     imageMenuState{block: -1},
		codeScroll:    map[int]float32{},
		codeMenu:      codeMenuState{block: -1},
		outlineActive: -1,
		draft:         newDraft(),
		viewer:        imageviewer.New(),
		split:         ui.SplitterState{Pos: layout.RailWidth},
		pageSize:      PageSize{A4: true, Scale: 0.8},
	}
	m.bindTree()
	m.bodyDraw = m.drawBody
	m.column = blockColumn{m: m, block: -1}
	m.gripBlock = -1
	m.outlineList.Label = m.outlineLabel
	m.bodyInput.Key = m.bodyKeyEvent
	m.bodyInput.Pointer = m.bodyPointer
	m.bodyInput.Text = m.bodyText
	m.imageEffect = ui.NewEffectKeyed(m.loadNoteImages)
	m.lightboxEffect = ui.NewEffectKeyed(m.loadLightboxImage)
	return m
}

// Sources are the two workspace seams the 笔记 page needs: the tree and the
// window state that remembers how the page was left. The shell sets both from
// one workspace, or leaves them empty to clear the page.
type Sources struct {
	Tree   Repository
	Window WindowState
}

// SetDataSource connects the page to a workspace. Empty sources clear
// everything, as on closing the workspace.
func (m *Model) SetDataSource(sources Sources) {
	m.repo, m.window = sources.Tree, sources.Window
	m.loaded = false
	m.defaultFolder = false
	m.nodes = map[string]domain.NoteNode{}
	m.children = map[string][]string{}
	m.rows = nil
	m.expanded = map[string]bool{}
	m.rowKeys = map[string]int{}
	m.nextRowKey = 0
	m.searchOpen, m.findFocus = false, false
	m.filterText = ""
	m.filter.SetText("")
	m.tree = ui.TreeState{}
	m.rowMenu = rowMenuState{}
	m.noteMenu = false
	m.bandWidth = 0
	m.codeScroll = map[int]float32{}
	m.codeMenu = codeMenuState{block: -1}
	m.codeActions = nil
	m.bindTree()
	m.node, m.selected = "", ""
	m.titleText = ""
	m.focusTitle = false
	m.draft.reset()
	m.errorMessage = ""
	// The tree's width belongs to the workspace that was open, so another one
	// starts at the default until its own width is read.
	m.railLoaded, m.railDragged = false, false
	m.railHidden = false
	m.split.Pos = layout.RailWidth
	m.railView, m.railMenu = railDirectory, false
	m.outline, m.outlineActive = nil, -1
	m.outlineList = ui.ListState{}
	m.outlineList.Label = m.outlineLabel
	m.noteImages = map[string]gfx.Bitmap{}
	if m.repo == nil {
		m.draft.document.clear()
		m.bodyLayout = bodyLayout{}
	}
}

// SetCommands supplies the shell's picture capabilities.
func (m *Model) SetCommands(cmds Commands) { m.cmds = cmds }

// Reload rereads the tree, keeping the open note when it still exists.
func (m *Model) Reload() {
	if m.repo == nil {
		return
	}
	if !m.railLoaded {
		// The tree's width and its visibility are read once, so a reload never
		// undoes what the user just did to them.
		m.railLoaded = true
		if m.window != nil {
			if width, err := m.window.NoteRailWidth(context.Background()); err == nil && width > 0 {
				m.split.Pos = width
			}
			if hidden, err := m.window.NoteRailHidden(context.Background()); err == nil {
				m.railHidden = hidden
			}
		}
	}
	m.Read()
	if len(m.nodes) == 0 && !m.defaultFolder {
		// The first entry into an empty workspace makes the default folder, so
		// 新建笔记 always has somewhere to go.
		m.defaultFolder = true
		if folder, err := m.repo.CreateNoteNode(context.Background(), "",
			domain.NoteKindFolder, "我的笔记"); err == nil {
			m.node = folder.ID
			m.Read()
			m.rebuildRows()
			return
		}
	}
	if m.selected != "" {
		if node, ok := m.nodes[m.selected]; ok && node.Kind == domain.NoteKindNote {
			m.rebuildRows()
			return
		}
	}
	m.selected = ""
	m.titleText = ""
	m.focusTitle = false
	m.draft.document.clear()
	m.draft.open()
	m.outlineDirty = true
	m.rebuildRows()
	if m.window != nil {
		if last, err := m.window.LastNoteID(context.Background()); err == nil && last != "" {
			if node, ok := m.nodes[last]; ok && node.Kind == domain.NoteKindNote {
				m.node, m.selected = "", ""
				m.openNote(last)
			}
		}
	}
}

// Read rereads the tree without the first-entry default folder logic.
func (m *Model) Read() {
	if m.repo == nil {
		return
	}
	m.loaded = true
	nodes, err := m.repo.NoteTree(context.Background())
	if err != nil {
		m.report(err)
		return
	}
	m.nodes = make(map[string]domain.NoteNode, len(nodes))
	m.children = map[string][]string{}
	for _, node := range nodes {
		m.nodes[node.ID] = node
		m.expanded[node.ID] = node.Expanded
	}
	for _, node := range nodes {
		m.children[node.ParentID] = append(m.children[node.ParentID], node.ID)
	}
	for parent := range m.children {
		m.sortChildren(parent)
	}
	m.rowsDirty = true
}

// CloseOverlays closes everything floating, as the shell leaves the section.
// The draft itself is committed by Leave.
func (m *Model) CloseOverlays() {
	m.form.open = false
	m.remove.open = false
	m.noteMenu = false
	m.railMenu = false
	m.codeMenu.open = false
	m.codeActions = nil
	m.closeLightbox()
}

// View paints the section.
func (m *Model) View() {
	if m.repo != nil && !m.loaded {
		m.Reload()
	}
	m.now = ui.Canvas().Now()
	m.syncBlockDragFrame()
	m.advanceBlockDragScroll()
	m.advanceBlockFlash()
	// Events have no timestamp of their own; the canvas clock is read when the
	// event arrives, so its time is the edit's, not the last frame's.
	canvas := ui.Canvas()
	m.draft.clock = func() time.Time { return time.Unix(0, int64(canvas.Now())) }
	if m.selected != "" && !m.bodyKey.IsZero() && ui.Canvas().Focused() == m.bodyKey {
		if ui.Shortcut(ui.Primary, "z") && m.undoneAt != m.now {
			m.undo()
			m.undoneAt = m.now
		}
		m.blockShortcuts()
	}
	m.noticeEdits()
	m.settleDraft()
	if m.outlineDirty {
		m.buildOutline()
		m.outlineDirty = false
	}
	// The grip's menu is Viva's, which closes itself on a choice, on Escape and on
	// a press outside: its rows go away with the keyboard. The note takes the
	// keyboard back in the paint after the close.
	if m.blockMenu.wasOpen && !m.blockMenu.open {
		m.focusBody = true
	}
	m.blockMenu.wasOpen = m.blockMenu.open
	if m.focusBody && !m.bodyKey.IsZero() {
		ui.Canvas().RequestFocus(m.bodyKey)
		m.focusBody = false
	}
	if m.rowsDirty {
		m.rebuildRows()
	}
	m.imageKey = noteImageKey{note: m.selected, paths: picturePaths(m.draft.blocks())}
	ui.Effect(m.imageEffect, m.imageKey)
	if images, err, ok := m.imageEffect.Take(); ok {
		if err == nil {
			m.noteImages = images
		}
	}
	m.settleSplit()
	ui.Row().Grow(1).FillWidth().Children(func() {
		if !m.railHidden {
			m.rail()
			// The splitter is the column's edge: one hairline that the pointer can
			// drag, instead of a fixed width and a divider.
			ui.Splitter(&m.split).SplitterThickness(1).Mins(railMinWidth, editorMinWidth).
				HitWith(ui.ID(), "调整笔记目录宽度", gfx.HitOptions{
					Role: gfx.RoleSeparator, SkipFocus: true, Cursor: gfx.PointerCursorResizeHorizontal,
				})
		}
		m.detail()
	})
	m.formDialog()
	m.deleteDialog()
	m.lightboxView()
	ui.Toasts(&m.toaster)
}

// rail is the left column. Its header is the mode button: the notes directory
// with the four tree commands, or the open note's outline with no commands. The
// outline is derived from the note's headings, so it lives in this rail instead
// of a second one on the right.
func (m *Model) rail() {
	width := m.split.Pos
	if width <= 0 {
		width = layout.RailWidth
	}
	layout.Rail(width, func() {
		layout.SectionHeader(layout.Inset).Children(func() {
			m.railModeButton()
			ui.Spacer()
			if m.railView == railDirectory {
				m.toolbar()
			}
		})
		if m.railView == railOutline {
			ui.Divider()
			m.outlineBody()
			return
		}
		m.treeBody()
	})
}

// railModeButton is the rail's header: the current mode's name and a chevron,
// opening the menu that switches between the note directory and the outline. It
// lights while its menu is open, like the note's own menu.
func (m *Model) railModeButton() {
	theme := ui.PageTheme()
	label := "目录"
	if m.railView == railOutline {
		label = "大纲"
	}
	row := ui.Row().Height(bandControlHeight).Gap(4).Items(ui.Center).PadX(6).
		HitWith(ui.ID(), "切换侧栏视图", gfx.HitOptions{
			Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand,
		}).Hover(ui.Look{}.Background(state.Hover(*theme))).
		Focus(ui.Look{}.Ring(2, theme.Ring)).
		Radius(theme.Metrics.RadiusControl)
	if m.railMenu {
		row.Background(state.Selected(*theme))
	}
	row.Children(func() {
		typography.Section(label)
		ui.Icon(icons.ChevronDown).Size(12, 12).Color(theme.MutedForeground)
	})
	if row.Clicked() {
		m.railMenu = !m.railMenu
	}
	ui.Menu(row, &m.railMenu, func(items *ui.MenuItems) {
		items.WidthRange(160, 160)
		if items.Item("目录").Checked(m.railView == railDirectory).Clicked() {
			m.setRailView(railDirectory)
		}
		if items.Item("大纲").Checked(m.railView == railOutline).Clicked() {
			m.setRailView(railOutline)
		}
	})
}

// setRailView switches what the rail shows. Switching away from the directory
// closes its title search, which only filters the tree; the mode is not
// remembered, so every launch opens in the directory.
func (m *Model) setRailView(view railView) {
	m.railMenu = false
	if m.railView == view {
		return
	}
	m.railView = view
	if m.searchOpen {
		m.closeSearch()
	}
}

// treeBody is the directory: the title search while 搜索笔记 has it open, then
// the tree.
func (m *Model) treeBody() {
	text := strings.TrimSpace(m.filter.Text())
	if text != m.filterText {
		m.filterText = text
		m.rowsDirty = true
		m.rebuildRows()
	}
	if m.searchOpen {
		ui.Column().FillWidth().PadX(layout.Inset).PadBottom(4).Children(func() {
			ui.Key("note-search")
			m.filterID = ui.ID()
			// The button that opened it painted before this field in the
			// same pass, so the request lands on the field the pass declares.
			if m.findFocus {
				ui.Canvas().RequestFocus(m.filterID)
				m.findFocus = false
			}
			field := ui.TextField(&m.filter, "过滤笔记", "搜索文件夹、笔记", ui.WithID(m.filterID)).FillWidth()
			field.OnKey(func(event gfx.KeyEvent) gfx.EventResult {
				if event.Key != gfx.KeyEscape {
					return gfx.EventResult{}
				}
				m.closeSearch()
				return gfx.EventResult{Handled: true, Repaint: true}
			})
		})
	}
	// The rule under the header stays; the rows begin right below it, so
	// the header and its tree are one block with no gap between them.
	ui.Divider()
	if len(m.rows) == 0 && m.filterText != "" {
		emptystate.Notice("没有匹配的笔记或文件夹")
	} else {
		// The tree keeps the page's inset on both sides, so a row's highlight
		// floats inside the rail instead of touching its edges, and the trees' own
		// inset above, so the first row starts below the header's rule.
		ui.Column().Grow(1).FillWidth().PadX(layout.Inset).PadTop(layout.TreeTopInset).Children(func() {
			ui.Tree(&m.tree, len(m.rows), m.rowLabel, func(index int) {
				m.rowContent(index)
			}).Label("笔记列表").Grow(1)
		})
		m.treeChanges()
	}
}

// outlineBody is the open note's heading index: every heading in document
// order, with the rail header naming it above and none of the directory's
// commands. It shares the list state that carries the keyboard, the active fill
// and the rail's own scroll.
func (m *Model) outlineBody() {
	if m.selected == "" {
		m.outlineHint()
		return
	}
	if len(m.outline) == 0 {
		emptystate.Notice("暂无标题")
		return
	}
	m.syncOutline()
	ui.Column().Grow(1).FillWidth().PadX(layout.Inset).PadTop(layout.TreeTopInset).
		Children(func() {
			ui.List(&m.outlineList, len(m.outline), m.outlineRow).
				Label("笔记大纲").Grow(1)
			// Enter and a double click submit the row the keyboard is on;
			// a single click jumps in outlineRow, where the row itself is.
			if row, ok := m.outlineList.Submitted(); ok {
				m.jumpToOutline(row)
			}
		})
}

// outlineHint is the outline rail with no note open. The pane beside it already
// carries the page's 选择一篇笔记 empty state, so the rail does not repeat that
// headline: it offers the way back to the directory as one actionable line under
// the header rule.
func (m *Model) outlineHint() {
	theme := ui.PageTheme()
	ui.Column().FillWidth().PadX(layout.Inset).PadTop(8).Children(func() {
		row := ui.Row().Height(28).FillWidth().Items(ui.Center).
			HitWith(ui.ID(), "回到笔记目录", gfx.HitOptions{
				Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand,
			}).Hover(ui.Look{}.Background(state.Hover(*theme))).
			Focus(ui.Look{}.Ring(2, theme.Ring)).
			Radius(theme.Metrics.RadiusControl)
		row.Children(func() {
			typography.Body("在「目录」里选择一篇笔记").Color(theme.Primary)
		})
		if row.Clicked() {
			m.setRailView(railDirectory)
		}
	})
}

// outlineRow is one heading: the active section's fill, the pointer wash, the
// keyboard ring, and the words at their level's indent. The active fill and the
// keyboard ring are separate states: arrows move the ring, the note's reading
// position moves the fill.
func (m *Model) outlineRow(row ui.ListRow) {
	item := m.outline[row.Index]
	theme := ui.PageTheme()
	active := m.outlineActive == row.Index
	element := row.Element.Height(layout.TreeRowHeight).FillWidth().PadX(8).
		Items(ui.Center).Radius(theme.Metrics.RadiusItem())
	if active {
		element = element.Background(theme.Accent).
			Hover(ui.Look{}.Background(theme.Accent.Over(theme.Hover)))
	} else {
		element = element.Hover(ui.Look{}.Background(state.Hover(*theme)))
	}
	element.Focus(ui.Look{}.Ring(2, theme.Ring)).Children(func() {
		ui.Text(item.text).FontSize(typography.SizeBody).
			MaxLines(1).Ellipsis().MinWidth(0).Grow(1).
			PadLeft(float32(item.level-1) * outlineIndent)
	})
	if element.Clicked() {
		m.jumpToOutline(row.Index)
	}
}

// outlineLabel names a row for typeahead and assistive technology: the heading
// itself.
func (m *Model) outlineLabel(row int) string {
	if row < 0 || row >= len(m.outline) {
		return ""
	}
	return m.outline[row].text
}

// syncOutline keeps the list's keyboard row and its scroll on the section the
// reader is in. The fill follows the reader even when the keyboard is somewhere
// else, so the list is scrolled only when that section leaves the rail.
func (m *Model) syncOutline() {
	m.outlineActive = m.activeOutlineIndex()
	if m.outlineActive < 0 {
		return
	}
	if !m.outlineList.HasFocus() && m.outlineList.Selected() != m.outlineActive {
		m.outlineList.Select(m.outlineActive)
	}
	if first, last := m.outlineList.Visible(); m.outlineActive < first || m.outlineActive > last {
		m.outlineList.ScrollIntoView(m.outlineActive)
	}
}

// activeOutlineIndex is the heading whose section the reader is in: the caret's
// section when the body has the keyboard and the caret is in sight, otherwise
// the last heading at or above the top of the body's viewport. Before the first
// heading there is no section, so no row is active.
func (m *Model) activeOutlineIndex() int {
	if len(m.outline) == 0 || m.area == nil {
		return -1
	}
	if !m.bodyKey.IsZero() && ui.Canvas().Focused() == m.bodyKey {
		block, inLine := m.draft.position(m.draft.editor().Caret())
		if row, ok := m.rowOf(block, inLine); ok {
			top := titleRowHeight() + bodyTopInset + row.y
			if top+row.height > m.scroll && top < m.scroll+m.area.Viewport {
				return m.outlineAt(block)
			}
		}
	}
	for index := len(m.outline) - 1; index >= 0; index-- {
		if row, ok := m.rowOf(m.outline[index].block, 0); ok &&
			titleRowHeight()+bodyTopInset+row.y <= m.scroll {
			return index
		}
	}
	return -1
}

// outlineAt is the last outline row at or before a block, in document order.
func (m *Model) outlineAt(block int) int {
	active := -1
	for index := range m.outline {
		if m.outline[index].block > block {
			break
		}
		active = index
	}
	return active
}

// jumpToOutline scrolls a heading to the top of the body without moving the
// caret: the outline is a way to read a note, not a way to edit it.
func (m *Model) jumpToOutline(row int) {
	if row < 0 || row >= len(m.outline) {
		return
	}
	layout, ok := m.rowOf(m.outline[row].block, 0)
	if !ok {
		return
	}
	target := titleRowHeight() + bodyTopInset + layout.y
	if m.area != nil {
		target = min(target, m.area.Max())
	}
	m.scroll = max(target, 0)
}

// toggleRail shows or hides the tree column, and remembers which the workspace
// was left in. The rail's mode inside it is not remembered.
func (m *Model) toggleRail() {
	m.setRailHidden(!m.railHidden)
}

func (m *Model) setRailHidden(hidden bool) {
	m.railHidden = hidden
	if m.window == nil {
		return
	}
	if err := m.window.SetNoteRailHidden(context.Background(), hidden); err != nil {
		m.report(err)
	}
}

// toggleSearch shows or hides the title search under the toolbar. Hiding it
// clears the query too, so the tree never stays filtered by a field the user
// cannot see.
func (m *Model) toggleSearch() {
	if m.searchOpen {
		m.closeSearch()
		return
	}
	m.searchOpen = true
	m.findFocus = true
}

// closeSearch hides the field like the query it held never existed.
func (m *Model) closeSearch() {
	m.searchOpen = false
	m.findFocus = false
	m.filter.SetText("")
	if m.filterText != "" {
		m.filterText = ""
		m.rowsDirty = true
		m.rebuildRows()
	}
}

// settleSplit writes the tree's width when the user lets go of the divider. The
// width is the one piece of the page's layout that belongs to the user, so it
// goes back into the workspace and returns with it.
func (m *Model) settleSplit() {
	if m.split.Dragging() {
		m.railDragged = true
		return
	}
	if !m.railDragged {
		return
	}
	m.railDragged = false
	if m.window == nil {
		return
	}
	if err := m.window.SetNoteRailWidth(context.Background(), m.split.Pos); err != nil {
		m.report(err)
	}
}

// toolbar is the column's four commands, the row that sits above its tree:
// search, a note, a folder, and opening or closing every folder. They are bare
// icons with the appearance toggle's hover and press, not outlined buttons.
func (m *Model) toolbar() {
	ui.Row().Gap(2).Shrink(0).Children(func() {
		search := m.iconButton("搜索笔记", icons.Search, m.toggleSearch)
		if m.searchOpen {
			// The command holds the field open, so it reads as on.
			search.Background(state.Selected(*ui.PageTheme()))
		}
		m.iconButton("新建笔记", icons.SquarePen, m.createNote)
		m.iconButton("新建文件夹", icons.FolderPlus, m.openCreateFolder)
		label, icon := "展开全部", icons.ListTree
		if m.allExpanded() {
			label, icon = "收起全部", icons.ListX
		}
		m.iconButton(label, icon, m.toggleExpandAll)
	})
}

// iconButton is one bare icon command of the page: the toolbar's four and the
// band's panel button.
func (m *Model) iconButton(label string, icon gfx.Icon, action func()) ui.Box {
	return components.IconKey(label, icon, action)
}

// allExpanded reports whether every folder that holds something is open, which
// is the state 收起全部 leaves the tree in.
func (m *Model) allExpanded() bool {
	found := false
	for id, node := range m.nodes {
		if node.Kind != domain.NoteKindFolder || len(m.children[id]) == 0 {
			continue
		}
		if !m.expanded[id] {
			return false
		}
		found = true
	}
	return found
}

// toggleExpandAll opens every folder, or closes them all when they already are
// open. The filter opens folders on its own, so the command does nothing while
// a query is typed.
func (m *Model) toggleExpandAll() {
	if m.repo == nil || m.filterText != "" {
		return
	}
	expanded := !m.allExpanded()
	if err := m.repo.SetNoteFoldersExpanded(context.Background(), expanded); err != nil {
		m.report(err)
		return
	}
	for id, node := range m.nodes {
		if node.Kind == domain.NoteKindFolder {
			m.expanded[id] = expanded
		}
	}
	m.rowsDirty = true
	m.rebuildRows()
}

// rowMenuState is the actions menu one row opened: which node it belongs to and
// whether it is showing.
type rowMenuState struct {
	open bool
	node string
}

// bindTree gives the tree the page's callbacks. Viva's tree owns the rows'
// geometry, the chevron, the selection, the keyboard walk and the drag, so the
// page only describes a row and answers what the user did to it.
func (m *Model) bindTree() {
	m.tree.Key = m.rowKey
	m.tree.Node = m.treeNode
	m.tree.Label = m.rowLabel
	m.tree.RowHeight = layout.TreeRowHeight
	m.tree.Indent = treeIndent
	m.tree.CanDrop = m.canDropRow
}

// rowKey is a node's row identity. The tree keeps a row's focus by this number,
// so a node keeps the one it was given while rows open and close above it.
func (m *Model) rowKey(index int) int {
	if index < 0 || index >= len(m.rows) {
		return -1
	}
	id := m.rows[index].node
	if key, ok := m.rowKeys[id]; ok {
		return key
	}
	m.nextRowKey++
	m.rowKeys[id] = m.nextRowKey
	return m.nextRowKey
}

// treeNode describes row i to the tree: how deep it is, whether it has children
// and shows them, and whether it is the one the page has selected.
func (m *Model) treeNode(index int) ui.TreeNode {
	if index < 0 || index >= len(m.rows) {
		return ui.TreeNode{}
	}
	row := m.rows[index]
	node, ok := m.nodes[row.node]
	if !ok {
		return ui.TreeNode{}
	}
	folder := node.Kind == domain.NoteKindFolder
	return ui.TreeNode{
		Depth:    row.depth,
		Branch:   folder && len(m.children[node.ID]) > 0,
		Expanded: m.expanded[node.ID] || m.filterText != "",
		Selected: node.ID == m.selected || node.ID == m.node,
	}
}

// rowLabel is a row's accessible name, which a folder and a note spell with
// their own word.
func (m *Model) rowLabel(index int) string {
	if index < 0 || index >= len(m.rows) {
		return ""
	}
	node, ok := m.nodes[m.rows[index].node]
	if !ok {
		return ""
	}
	if node.Kind == domain.NoteKindFolder {
		return "文件夹 " + m.rowName(node)
	}
	return "笔记 " + m.rowName(node)
}

// rowName is the name a row shows: a note without a title is 未命名笔记.
func (m *Model) rowName(node domain.NoteNode) string {
	if node.Kind == domain.NoteKindNote {
		return domain.NoteDisplayTitle(node.Title)
	}
	return strings.TrimSpace(node.Title)
}

// rowContent declares what one row holds: the icon, the name, and the actions
// menu's button where the row is lit. The tree owns the row itself, so the
// chevron, the indent, the selected fill and the drop marks are its work.
func (m *Model) rowContent(index int) {
	if index < 0 || index >= len(m.rows) {
		return
	}
	node, ok := m.nodes[m.rows[index].node]
	if !ok {
		return
	}
	theme := ui.PageTheme()
	// A folder wears the tree's one hue and a note the secondary ink: the colour
	// marks the rows that hold other rows, so a note never reads as a link.
	icon, color := icons.Note, semantic.LeafInk(*theme)
	if node.Kind == domain.NoteKindFolder {
		icon, color = icons.Folder, semantic.FolderInk(*theme)
	}
	// One child of the tree's row, not three: the tree spaces its row's children
	// by GapItem, and the icon belongs to the name, one pixel from it.
	inset := float32(0)
	if !(node.Kind == domain.NoteKindFolder && len(m.children[node.ID]) > 0) {
		inset = leafInset
	}
	ui.Row().FillWidth().PadLeft(inset).Gap(1).Items(ui.Center).Children(func() {
		ui.Icon(icon).Size(15, 15).Color(color).Shrink(0)
		typography.Body(m.rowName(node)).Grow(1).MinWidth(0).MaxLines(1).Ellipsis()

		// A right click on the row is the same command as the actions key: it opens
		// the row's menu, and the key appears for it in the same paint, so the menu
		// has its anchor. Consume keeps the tree from reading the press as a click.
		if rowID := m.tree.RowID(index); !rowID.IsZero() {
			if event, ok := ui.Canvas().PointerOn(rowID); ok &&
				event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonSecondary {
				m.rowMenu = rowMenuState{open: true, node: node.ID}
				ui.Canvas().Consume()
			}
		}
		// The key names its identity before it is declared: while the pointer is on
		// the key itself the row is no longer the hovered target, and without this
		// the row would un-light, the key would vanish under the pointer, the pointer
		// would fall back on the row — the two flicker and the click never lands.
		ui.Key("note-row-menu-" + node.ID)
		keyID := ui.ID()
		// The actions are quiet until the row is lit: the pointer is on it or on its
		// key, it has the keyboard, it is the row the menu belongs to, or it is the
		// row the editor shows.
		lit := m.rowMenu.open && m.rowMenu.node == node.ID
		if rowID := m.tree.RowID(index); !rowID.IsZero() {
			lit = lit || ui.Canvas().Hovered() == rowID || ui.Canvas().FocusVisible() == rowID
		}
		if lit = lit || ui.Canvas().Hovered() == keyID || node.ID == m.selected; !lit {
			return
		}
		button := ui.ButtonBase("更多操作 "+m.rowName(node)).Size(24, 24).
			HitWith(keyID, "更多操作 "+m.rowName(node), gfx.HitOptions{
				Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand,
			}).
			Radius(theme.Metrics.RadiusControl).
			Hover(ui.Look{}.Background(state.Hover(*theme))).
			Pressed(ui.Look{}.Background(state.Pressed(*theme))).
			Focus(ui.Look{}.Ring(2, theme.Ring)).
			Tooltip("更多操作").Shrink(0)
		button.Children(func() {
			ui.Icon(icons.Ellipsis).Size(15, 15).Color(theme.MutedForeground)
		})
		if button.Clicked() {
			m.rowMenu = rowMenuState{open: true, node: node.ID}
		}
		// Only the row the menu belongs to declares it: a menu per lit row would
		// paint the same items twice, once under the chosen row and once under
		// whichever row happens to be under the pointer.
		if m.rowMenu.open && m.rowMenu.node == node.ID {
			ui.Menu(button, &m.rowMenu.open, func(items *ui.MenuItems) {
				m.rowMenuItems(items, node)
			})
		}
	})
}

// rowMenuItems is a row's actions: a folder makes notes and folders, both kinds
// rename and delete.
func (m *Model) rowMenuItems(items *ui.MenuItems, node domain.NoteNode) {
	if node.Kind == domain.NoteKindFolder {
		if items.Item("新建笔记").Clicked() {
			m.node = node.ID
			m.createNote()
		}
		if items.Item("新建文件夹").Clicked() {
			m.openCreateFolderAt(node.ID)
		}
		items.Separator()
	}
	if items.Item("重命名").Clicked() {
		m.openRename(node.ID)
	}
	if items.Item("删除").Destructive().Clicked() {
		m.askDelete(node.ID)
	}
}

// treeChanges applies what the tree reported this paint: a branch opened or
// closed, a row chosen, or a row dropped on another. The rows it paints next
// follow from the state set here, which the click's own repaint shows.
func (m *Model) treeChanges() {
	if index, ok := m.tree.Toggled(); ok {
		if index < len(m.rows) {
			m.toggleFolder(m.rows[index].node)
		}
	}
	if index, ok := m.tree.Chosen(); ok {
		if index < len(m.rows) {
			m.selectNode(m.rows[index].node)
		}
	}
	if move, ok := m.tree.Dropped(); ok {
		m.applyTreeMove(move)
	}
}

// canDropRow reports whether the tree may let row from go at where of row to.
// A folder never lands inside itself or its own subtree, only a folder takes a
// row into it, and a note never lands at the root, which holds folders only.
func (m *Model) canDropRow(from, to int, where ui.TreeDrop) bool {
	if from < 0 || to < 0 || from >= len(m.rows) || to >= len(m.rows) || from == to {
		return false
	}
	source, ok := m.nodes[m.rows[from].node]
	if !ok {
		return false
	}
	target, ok := m.nodes[m.rows[to].node]
	if !ok || m.subtreeContains(source.ID, target.ID) {
		return false
	}
	if where == ui.TreeDropInside {
		return target.Kind == domain.NoteKindFolder
	}
	return target.ParentID != "" || source.Kind == domain.NoteKindFolder
}

// applyTreeMove moves the dropped row where it was let go and opens the folder
// that received it, so a row dropped into a folded folder is seen arriving.
func (m *Model) applyTreeMove(move ui.TreeMove) {
	if move.From < 0 || move.To < 0 || move.From >= len(m.rows) || move.To >= len(m.rows) {
		return
	}
	from, to := m.rows[move.From].node, m.rows[move.To].node
	parent := m.nodes[to].ParentID
	if move.Where == ui.TreeDropInside {
		parent = to
	}
	m.moveRow(from, parent, m.dropPosition(from, to, parent, move.Where))
}

// dropPosition is where the moved row goes among its new siblings, counted
// without itself: the store inserts it there.
func (m *Model) dropPosition(from, to, parent string, where ui.TreeDrop) int {
	if where == ui.TreeDropInside {
		return -1
	}
	position := 0
	for _, id := range m.children[parent] {
		if id == from {
			continue
		}
		if id == to {
			break
		}
		position++
	}
	if where == ui.TreeDropAfter {
		position++
	}
	return position
}

// moveRow moves a node under parent at position and rereads the tree.
func (m *Model) moveRow(from, parent string, position int) {
	if m.repo == nil {
		return
	}
	if err := m.repo.MoveNoteNode(context.Background(), from, parent, position); err != nil {
		m.report(err)
		return
	}
	m.Read()
	if parent != "" {
		m.expanded[parent] = true
		if err := m.repo.SetNoteNodeExpanded(context.Background(), parent, true); err != nil {
			m.report(err)
		}
	}
	m.rebuildRows()
}

// detail is the right column: the block editor's band, then the document. The
// title is the first line of the document itself, scrolling with its blocks, so
// the note reads as one page rather than a field above the writing surface.
func (m *Model) detail() {
	if m.selected == "" {
		// A hidden tree leaves the empty state without its command, so the
		// band comes back for the button that shows the tree again.
		if m.railHidden {
			layout.SectionHeader(layout.Inset).Children(func() { m.railButton() })
			ui.Divider()
		}
		emptystate.Page(&icons.Note, "选择一篇笔记",
			"新建一篇，或在目录里选一篇已有的。", func() {
				if ui.Button("新建文件夹").Secondary().Clicked() {
					m.openCreateFolder()
				}
				if ui.Button("新建笔记").Primary().Clicked() {
					m.createNote()
				}
			})
		return
	}
	ui.Column().Grow(1).FillHeight().FillWidth().Children(func() {
		m.editorBand()
		ui.Column().Grow(1).FillWidth().PadX(layout.Inset).Children(func() {
			m.bodyView()
		})
		m.footer()
	})
}

// titleRow is the note's title as the first line of the document: the same
// editable field at a document's top, in the body's column and scrolling with
// its blocks. The two gaps keep that column centred, as the body's is.
func (m *Model) titleRow() {
	ui.Row().FillWidth().Height(titleRowHeight()).Items(ui.Center).
		PadTop(titleRowPadTop).PadBottom(titleRowPadBottom).Children(func() {
		ui.Spacer().Grow(1).Shrink(1).Basis(0).MinWidth(pageMargin)
		m.titleField()
		ui.Spacer().Grow(1).Shrink(1).Basis(0).MinWidth(pageMargin)
	})
}

// railButton shows or hides the tree column. It lives in the band rather than
// the tree, so it is still there to bring the tree back.
func (m *Model) railButton() {
	label := "隐藏目录"
	if m.railHidden {
		label = "显示目录"
	}
	m.iconButton(label, icons.PanelLeft, m.toggleRail)
}

// titleRowHeight is the height the title's row takes in the document: the
// twenty-four pixel document title on its own leading, set off from the band
// above it and held close to the first block below.
func titleRowHeight() float32 {
	return lineHeight(typography.SizeMetric) + titleRowPadTop + titleRowPadBottom
}

const (
	// titleRowPadTop is the document's opening air below the editor band.
	titleRowPadTop float32 = 24
	// titleRowPadBottom keeps the title with the writing below it; the body adds
	// its own top inset and block gap before the first block.
	titleRowPadBottom float32 = 4
)

// titleField is the note's title, the first editable line of the document. It is
// a borderless field, not a form control: the title reads as part of the page,
// with the caret and selection marking where typing goes.
//
// The field is as wide as the page and centred with it, so the note's name
// starts on the same left edge as the first line of its text. A4 gives it the
// sheet's width and lets a narrow window shrink it; the scaled mode gives it the
// same share of the pane the body takes.
func (m *Model) titleField() {
	ui.Key("note-title")
	m.titleID = ui.ID()
	field := ui.TextFieldBase(&m.title, "笔记标题", "未命名笔记", ui.WithID(m.titleID)).
		FontSize(typography.SizeMetric).Weight(gfx.WeightBold).
		Grow(0).Shrink(1).MinWidth(0)
	if m.pageSize.A4 {
		field = field.Width(pageA4Width)
	} else {
		field = field.WidthPercent(m.pageSize.Scale * 100)
	}
	if m.focusTitle {
		ui.Canvas().RequestFocus(m.titleID)
		m.focusTitle = false
	}
	if field.Submitted() {
		// Enter in the title goes on in the body, the way a document's title
		// leads into its text.
		ui.Canvas().RequestFocus(m.bodyKey)
	}
}

// saveState is the draft's word at the left of the footer: quietly saved, still
// waiting for the pause, or failed. It is the footer's leading edge the way the note's
// size is its trailing one, and it keeps its own room so a narrow window shortens
// nothing that matters — three characters are never the thing to cut.
func (m *Model) saveState() {
	theme := ui.PageTheme()
	label, color := "已保存", theme.MutedForeground
	switch m.draft.phase {
	case savePending:
		label = "未保存"
	case saveFailed:
		label, color = "保存失败", theme.Danger
	}
	typography.Caption(label).Color(color).Shrink(0)
}

// rebuildRows flattens the tree into the visible rows, honouring the folded
// folders and the title filter.
//
// The filter reads every title, folders included: a folder that matches brings
// the notes inside it, because searching a folder's name is how a person opens it
// — a folder standing alone in the results would be a door with nothing behind
// it. A note that matches brings its way in: the folders above it, opened.
func (m *Model) rebuildRows() {
	m.rowsDirty = false
	rows := m.rows[:0]
	visible := map[string]bool{}
	forced := map[string]bool{}
	if m.filterText != "" {
		needle := strings.ToLower(m.filterText)
		// walked keeps a folder's subtree from being marked twice: a folder can be
		// both a match and the way to another one.
		walked := map[string]bool{}
		var mark func(id string)
		mark = func(id string) {
			visible[id] = true
			for parent := m.nodes[id].ParentID; parent != ""; parent = m.nodes[parent].ParentID {
				visible[parent] = true
				forced[parent] = true
			}
			if m.nodes[id].Kind != domain.NoteKindFolder || walked[id] {
				return
			}
			walked[id] = true
			forced[id] = true
			for _, child := range m.children[id] {
				mark(child)
			}
		}
		for id, node := range m.nodes {
			if strings.Contains(strings.ToLower(domain.NoteDisplayTitle(node.Title)), needle) {
				mark(id)
			}
		}
	}
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		for _, id := range m.children[parent] {
			node := m.nodes[id]
			if m.filterText != "" && !visible[id] {
				continue
			}
			rows = append(rows, treeRow{node: id, depth: depth})
			if node.Kind != domain.NoteKindFolder {
				continue
			}
			if m.expanded[id] || forced[id] {
				walk(id, depth+1)
			}
		}
	}
	walk("", 0)
	m.rows = rows
}

// sortChildren orders one folder's children by their stored sort order.
func (m *Model) sortChildren(parent string) {
	ids := m.children[parent]
	for i := 1; i < len(ids); i++ {
		for j := i; j > 0 && m.nodes[ids[j]].SortOrder < m.nodes[ids[j-1]].SortOrder; j-- {
			ids[j], ids[j-1] = ids[j-1], ids[j]
		}
	}
}

// toggleFolder opens or closes a folder and stores the state.
func (m *Model) toggleFolder(id string) {
	open := !m.expanded[id]
	m.expanded[id] = open
	if m.repo != nil {
		if err := m.repo.SetNoteNodeExpanded(context.Background(), id, open); err != nil {
			m.report(err)
		}
	}
	m.rowsDirty = true
}

// selectNode selects a tree row: a folder folds and unfolds, a note opens.
func (m *Model) selectNode(id string) {
	node, ok := m.nodes[id]
	if !ok {
		return
	}
	m.node = id
	if node.Kind == domain.NoteKindFolder {
		m.toggleFolder(id)
		return
	}
	m.openNote(id)
}

// openNote writes the current draft and loads another note.
func (m *Model) openNote(id string) {
	if id == m.selected {
		return
	}
	m.flush()
	note, err := m.repo.Note(context.Background(), id)
	if err != nil {
		m.report(err)
		return
	}
	m.selected = id
	m.node = id
	m.noteMenu = false
	m.bandWidth = 0
	m.codeScroll = map[int]float32{}
	m.codeMenu = codeMenuState{block: -1}
	m.codeActions = nil
	m.titleText = note.Node.Title
	m.title.SetText(m.titleText)
	m.focusTitle = false
	m.loadBlocks(note.Blocks)
	m.draft.open()
	m.bodyKey = gfx.ID{}
	m.bodyLayout = bodyLayout{}
	m.area = nil
	m.gripID = gfx.ID{}
	m.scroll, m.caretShown, m.caretViewport = 0, -1, 0
	m.selectedImage = -1
	m.noteImages = map[string]gfx.Bitmap{}
	if m.window != nil {
		if err := m.window.SetLastNoteID(context.Background(), id); err != nil {
			m.report(err)
		}
	}
}

// loadBlocks copies a note's blocks into the editor. The editor keeps the text
// in doc and the block attributes beside it, one block per line.
func (m *Model) loadBlocks(blocks []domain.NoteBlock) {
	m.countsDirty = true
	m.outlineDirty = true
	m.draft.document.load(blocks)
	m.bodyLayout = bodyLayout{}
}

// createNote creates a note in the selected folder, or beside the selected
// note, and opens it with the title field focused.
func (m *Model) createNote() {
	if m.repo == nil {
		return
	}
	parent := m.newParent()
	if parent == "" {
		m.toast("先建一个文件夹，笔记要放在文件夹里")
		return
	}
	m.flush()
	node, err := m.repo.CreateNoteNode(context.Background(), parent, domain.NoteKindNote, "")
	if err != nil {
		m.report(err)
		return
	}
	if !m.expanded[parent] {
		m.expanded[parent] = true
		if err := m.repo.SetNoteNodeExpanded(context.Background(), parent, true); err != nil {
			m.report(err)
		}
	}
	m.selected = ""
	m.Read()
	m.node = node.ID
	m.openNote(node.ID)
	m.focusTitle = true
	m.rebuildRows()
}

// newParent is the folder a new note or folder goes into: the selected folder,
// the selected note's folder, or the first root folder.
func (m *Model) newParent() string {
	if node, ok := m.nodes[m.node]; ok {
		if node.Kind == domain.NoteKindFolder {
			return node.ID
		}
		return node.ParentID
	}
	for _, id := range m.children[""] {
		if m.nodes[id].Kind == domain.NoteKindFolder {
			return id
		}
	}
	return ""
}

// openCreateFolder opens 新建文件夹 on the selected folder.
func (m *Model) openCreateFolder() {
	m.openCreateFolderAt(m.newParent())
}

// openCreateFolderAt opens 新建文件夹 inside parent.
func (m *Model) openCreateFolderAt(parent string) {
	m.form = nodeForm{open: true, mode: "folder", parent: parent}
	m.form.field.SetText("")
}

// openRename opens 重命名 for one node.
func (m *Model) openRename(id string) {
	node, ok := m.nodes[id]
	if !ok {
		return
	}
	m.form = nodeForm{open: true, mode: "rename", node: id}
	m.form.field.SetText(node.Title)
}

// askDelete opens the confirmation for one node.
func (m *Model) askDelete(id string) {
	node, ok := m.nodes[id]
	if !ok {
		return
	}
	title := domain.NoteDisplayTitle(node.Title)
	if node.Kind == domain.NoteKindFolder {
		title = strings.TrimSpace(node.Title)
	}
	m.remove = deleteForm{open: true, node: id, title: title}
}

// formDialog is 新建文件夹 / 重命名.
func (m *Model) formDialog() {
	title := "新建文件夹"
	placeholder := "文件夹名称"
	if m.form.mode == "rename" {
		title = "重命名"
		placeholder = "名称"
	}
	// The error belongs to the text it complained about: typing again removes it.
	if m.form.err != "" && m.form.field.Text() != m.form.errOn {
		m.form.err, m.form.errOn = "", ""
	}
	theme := ui.PageTheme()
	ui.Modal(&m.form.open, title, ui.ModalSpec{Width: 380}, func() {
		ui.Column().FillWidth().Gap(6).Children(func() {
			typography.Caption("名称")
			field := ui.TextField(&m.form.field, "名称", placeholder).AutoFocus()
			if m.form.err != "" {
				field.Invalid(true)
				typography.Caption(m.form.err).Color(theme.Danger)
			}
		})
	}, func() {
		ui.Row().Gap(layout.Gap).Justify(ui.End).Children(func() {
			if ui.Button("取消").Secondary().Clicked() {
				m.form.open = false
			}
			if ui.Button("确定").Primary().Clicked() {
				m.submitForm()
			}
		})
	})
}

// submitForm creates a folder or renames a node.
func (m *Model) submitForm() {
	name := strings.TrimSpace(m.form.field.Text())
	if name == "" {
		m.formFail("名称不能为空")
		return
	}
	ctx := context.Background()
	if m.form.mode == "rename" {
		if err := m.repo.RenameNoteNode(ctx, m.form.node, name); err != nil {
			m.formFail(err.Error())
			return
		}
		if m.form.node == m.selected {
			m.titleText = name
			m.title.SetText(name)
			m.markDirty()
		}
		m.form.open = false
		m.Read()
		return
	}
	folder, err := m.repo.CreateNoteNode(ctx, m.form.parent, domain.NoteKindFolder, name)
	if err != nil {
		m.formFail(err.Error())
		return
	}
	m.form.open = false
	m.Read()
	m.node = folder.ID
	m.expanded[folder.ID] = true
	// The folder opens in view: a new folder inside a folded one would
	// otherwise be created where the user cannot see it.
	if parent := folder.ParentID; parent != "" && !m.expanded[parent] {
		m.expanded[parent] = true
		if err := m.repo.SetNoteNodeExpanded(ctx, parent, true); err != nil {
			m.report(err)
		}
	}
	m.rebuildRows()
}

// formFail puts a sentence under the dialog's field, where the app's other forms
// report what stopped them; the dialog stays open on the text it complained
// about.
func (m *Model) formFail(sentence string) {
	m.form.err, m.form.errOn = sentence, m.form.field.Text()
}

// deleteDialog confirms deleting a node and its subtree.
func (m *Model) deleteDialog() {
	sentence := "删除后无法恢复。"
	if node, ok := m.nodes[m.remove.node]; ok && node.Kind == domain.NoteKindFolder {
		sentence = "文件夹里的笔记和图片会一并删除，无法恢复。"
	}
	ui.Modal(&m.remove.open, "删除「"+m.remove.title+"」？",
		ui.ModalSpec{Width: 420, Description: sentence}, nil, func() {
			ui.Row().Gap(layout.Gap).Justify(ui.End).Children(func() {
				if ui.Button("取消").Secondary().Clicked() {
					m.remove.open = false
				}
				if ui.Button("删除").Danger().Clicked() {
					m.confirmDelete()
				}
			})
		})
}

// confirmDelete removes the node and cleans the pictures it referenced.
func (m *Model) confirmDelete() {
	id := m.remove.node
	m.remove.open = false
	if m.repo == nil {
		return
	}
	deleted, err := m.repo.DeleteNoteNode(context.Background(), id)
	if err != nil {
		m.report(err)
		return
	}
	for _, path := range deleted.ImagePaths {
		m.dropImage(path)
	}
	if m.selected != "" && containsString(deleted.NoteIDs, m.selected) {
		m.selected = ""
		m.titleText = ""
		m.focusTitle = false
		m.draft.reset()
	}
	if m.node == id {
		m.node = ""
	}
	m.Read()
	m.rebuildRows()
}

// subtreeContains reports whether target is inside root's subtree.
func (m *Model) subtreeContains(root, target string) bool {
	for id := target; id != ""; id = m.nodes[id].ParentID {
		if id == root {
			return true
		}
	}
	return false
}

// noticeEdits reads the title and the body and marks the draft dirty when they
// changed since the last frame.
func (m *Model) noticeEdits() {
	if m.selected == "" || m.repo == nil {
		return
	}
	title := m.title.Text()
	if title != m.titleText {
		m.titleText = title
		if node, ok := m.nodes[m.selected]; ok {
			node.Title = domain.NoteTitle(title)
			m.nodes[m.selected] = node
			m.rowsDirty = true
		}
		m.edited()
	}
}

// edited records a change for the draft and recounts the footer.
func (m *Model) edited() {
	m.draft.touch()
	m.countsDirty = true
	m.outlineDirty = true
}

// markDirty records a change that has no undo step of its own, such as a rename.
func (m *Model) markDirty() { m.edited() }

// settleDraft writes the draft when the pause elapsed. An input method owns the
// text until it commits: saving under an open preedit would take the editor the
// preedit lives in, and the letters still being converted would stay in the note.
func (m *Model) settleDraft() {
	if !m.draft.dirty || m.draft.editor().CompositionActive() {
		return
	}
	wait := saveDelay - m.draft.now().Sub(m.draft.editedAt)
	if wait > 0 {
		ui.Canvas().RequestFrameIn(wait)
		return
	}
	m.flush()
}

// flush writes the open note. A failed write keeps the draft, reports it and
// returns the error so a leaving page can stop the shell from discarding it.
func (m *Model) flush() error {
	if m.repo == nil || m.selected == "" || !m.draft.dirty {
		return nil
	}
	m.draft.document.commit()
	node := m.nodes[m.selected]
	node.Title = m.titleText
	blocks := m.draft.document.noteBlocks(m.selected)
	saved, err := m.repo.SaveNote(context.Background(), domain.Note{Node: node, Blocks: blocks})
	if err != nil {
		m.draft.failed()
		m.report(err)
		return fmt.Errorf("保存笔记失败：%w", err)
	}
	m.draft.saved(saved.Blocks)
	m.nodes[m.selected] = saved.Node
	m.rowsDirty = true
	return nil
}

// report shows a write or read failure and keeps it on the page.
func (m *Model) report(err error) {
	if err == nil {
		return
	}
	m.errorMessage = err.Error()
	m.toaster.Show(err.Error(), "", ui.ToastError)
}

// toast is a short informational message.
func (m *Model) toast(text string) {
	m.errorMessage = ""
	m.toaster.Show(text, "", ui.ToastDefault)
}

func containsString(list []string, value string) bool {
	for _, one := range list {
		if one == value {
			return true
		}
	}
	return false
}

// ReloadOnEnter rereads the section when the shell enters it.
func (m *Model) ReloadOnEnter() { m.Reload() }

// Leave writes the open note before the shell hides the section, swaps the
// workspace or exits, and reports a failed write.
func (m *Model) Leave() error {
	m.noticeEdits()
	return m.flush()
}
