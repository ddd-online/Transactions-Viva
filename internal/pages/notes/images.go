package notes

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/imageviewer"
	"transactions/internal/domain"
)

const (
	// imageEdge is the longest edge a note picture is decoded at. The lightbox
	// shows nine tenths of the window, and the body draws the same bitmap scaled
	// down to its column, so one decode serves both: opening the note decodes a
	// picture once, and opening it again in the lightbox decodes nothing.
	imageEdge = 2048
)

// errNoImage is the lightbox's report while the shell cannot decode a picture.
var errNoImage = errors.New("没有可显示的图片")

// imageMenuState is a picture block's right-click menu: the block it commands and
// the point of the body it hangs from, so it opens under the pointer.
type imageMenuState struct {
	open  bool
	block int
	at    gfx.Point
}

// imageScaleChoices are the sizes a picture's menu offers, as fractions of its base
// width — its own pixel width, the column for a picture wider than the page. One is
// the size it arrives at; 缩放大小 is the pointer-free version of the grip under it.
var imageScaleChoices = []float64{0.25, 0.3, 0.5, 0.75, 1}

// imageContextMenu declares the picture's menu as a Viva context menu at the point
// the secondary press landed, the way the "/" menu hangs from the caret. It is
// declared after the body, so the press that opens it never reaches the text.
func (m *Model) imageContextMenu(c ui.C, body ui.Box) {
	if !m.imageMenu.open {
		return
	}
	block := m.imageMenu.block
	ui.ContextMenuAt(c, body, &m.imageMenu.open, m.imageMenu.at, func(items *ui.MenuItems) {
		items.Sub("缩放大小", func(sizes *ui.MenuItems) {
			current := m.imageFraction(block)
			for _, fraction := range imageScaleChoices {
				item := sizes.Item(strconv.Itoa(int(math.Round(fraction*100))) + "%")
				// One of several, not a switch: the picture is always at exactly one
				// of these sizes once it has been chosen.
				item = item.Chosen(math.Abs(current-fraction) < 0.005)
				if item.Clicked() {
					m.scaleImage(block, fraction)
				}
			}
		})
		if items.Item("复制图片到剪贴板").Clicked() {
			m.copyImage(block)
			return
		}
		if items.Item("删除图片块").Destructive().Clicked() {
			m.deleteImage(block)
		}
	})
}

// imageFraction is the fraction of its base width the picture draws at now, for the
// menu's chosen mark. A block the page cannot size reads as the default.
func (m *Model) imageFraction(block int) float64 {
	if block < 0 || block >= len(m.draft.blocks()) {
		return 1
	}
	one := m.draft.blocks()[block]
	if one.Kind != domain.NoteBlockImage {
		return 1
	}
	return domain.NoteImageFraction(one.ImageWidth, one.ImageScale, float64(m.bodyLayout.width))
}

// scaleImage sets one picture's width to a fraction of its base width. It is one
// undo step, like dragging the grip that far.
func (m *Model) scaleImage(block int, fraction float64) {
	if block < 0 || block >= len(m.draft.blocks()) {
		return
	}
	one := m.draft.blocks()[block]
	if one.Kind != domain.NoteBlockImage {
		return
	}
	scale := domain.NoteImageScaleForFraction(one.ImageWidth, fraction, float64(m.bodyLayout.width))
	if scale == one.ImageScale {
		return
	}
	one.ImageScale = scale
	m.metaEdit(func() {
		m.draft.document.replace(block, one)
	})
}

// openImageMenu puts the menu under the pointer over one picture block, and marks
// that block selected so the picture the menu commands is the one in the frame.
func (m *Model) openImageMenu(block int, at gfx.Point) {
	m.imageMenu = imageMenuState{open: true, block: block, at: at}
	m.selectedImage = block
}

// copyImage puts the picture on the clipboard as the picture itself and says so:
// any application's Paste inserts it, the way copying one from a photo viewer does.
func (m *Model) copyImage(block int) {
	m.imageMenu = imageMenuState{block: -1}
	if block < 0 || block >= len(m.draft.blocks()) || m.draft.blocks()[block].Kind != domain.NoteBlockImage ||
		m.cmds.CopyImage == nil {
		return
	}
	if err := m.cmds.CopyImage(m.draft.blocks()[block].ImagePath); err != nil {
		m.report(err)
		return
	}
	m.focusBody = true
	m.toast("图片已复制到剪贴板")
}

// deleteImage takes a picture block out of the note: the lines around it close up,
// and one undo brings the picture back.
func (m *Model) deleteImage(block int) {
	m.imageMenu = imageMenuState{block: -1}
	m.deleteBlock(block)
}

// lightbox is the picture the viewer shows. The viewer owns the zoom, the pan and
// the dialog; the page owns which picture it is and the decode behind it.
type lightbox struct {
	path string
	// width and height are the picture's own pixel size, taken from the block
	// that holds it: the dialog takes its shape from them, so it opens at its
	// final size before anything is decoded.
	width, height int
	bitmap        gfx.Bitmap
}

// loadNoteImages decodes the pictures the open note shows. It runs off the paint,
// and it decodes the paths the page named — the picture blocks on screen, which can
// be newer than the saved note's. The view copies are read, not the originals: a
// note's pictures are scaled once when they are imported or first shown, and coming
// back to the note decodes a few megapixels instead of every camera original again.
func (m *Model) loadNoteImages(_ context.Context, key noteImageKey) (map[string]gfx.Bitmap, error) {
	images := map[string]gfx.Bitmap{}
	if key.note == "" || key.paths == "" || m.cmds.LoadImage == nil {
		return images, nil
	}
	for _, relative := range strings.Split(key.paths, pictureKeySeparator) {
		if relative == "" {
			continue
		}
		if _, ok := images[relative]; ok {
			continue
		}
		if bitmap, err := m.loadPicture(relative, imageEdge); err == nil {
			images[relative] = bitmap
		}
	}
	return images, nil
}

// picturePaths is the picture blocks of a note, as the key the decode runs on.
func picturePaths(blocks []domain.NoteBlock) string {
	paths := make([]string, 0, len(blocks))
	for _, block := range blocks {
		if block.Kind == domain.NoteBlockImage && block.ImagePath != "" {
			paths = append(paths, block.ImagePath)
		}
	}
	return strings.Join(paths, pictureKeySeparator)
}

// pictureKeySeparator joins the paths in a key: a stored path never holds it, so two
// different sets of pictures never read as one.
const pictureKeySeparator = "\x00"

// loadPicture decodes one stored picture at maxEdge, through its view copy when
// the platform makes one.
func (m *Model) loadPicture(relative string, maxEdge int) (gfx.Bitmap, error) {
	if m.cmds.LoadView != nil {
		return m.cmds.LoadView(relative, maxEdge)
	}
	return m.cmds.LoadImage(relative, maxEdge)
}

// loadLightboxImage decodes the one picture the lightbox shows.
func (m *Model) loadLightboxImage(_ context.Context, key string) (gfx.Bitmap, error) {
	if m.cmds.LoadImage == nil {
		return gfx.Bitmap{}, errNoImage
	}
	return m.loadPicture(key, imageEdge)
}

// lightboxKey names the lightbox's work: the path alone, so the same picture is
// decoded once and reopening it is a lookup.
func (m *Model) lightboxKey() string {
	return m.lightbox.path
}

// openLightbox shows one picture, whose pixel size the block already knows. The
// note decoded it for its body too — same picture, same edge — so the dialog
// opens on those pixels; the effect in View only stands in when that decode has
// not landed yet.
func (m *Model) openLightbox(path string, width, height int) {
	if path == "" {
		return
	}
	m.lightbox = lightbox{path: path, width: width, height: height}
	if bitmap, ok := m.noteImages[path]; ok && bitmap.Width > 0 {
		m.lightbox.bitmap = bitmap
	}
	m.viewer.Show(m.lightboxPicture())
}

// closeLightbox closes the picture.
func (m *Model) closeLightbox() {
	m.lightbox = lightbox{}
	m.viewer.Hide()
}

// lightboxPicture is what the viewer paints this paint: the copy the note decoded
// for its body, or the one the lightbox's own effect brought.
func (m *Model) lightboxPicture() imageviewer.Picture {
	return imageviewer.Picture{
		Path:   m.lightbox.path,
		Width:  m.lightbox.width,
		Height: m.lightbox.height,
		Bitmap: m.lightbox.bitmap,
	}
}

// lightboxView opens the viewer on the picture the page holds. The dialog is
// sized to the picture, nine tenths of the window at most, and the decoding runs
// off the paint.
func (m *Model) lightboxView(c ui.C) {
	if m.lightbox.path != "" {
		if bitmap, ok := m.noteImages[m.lightbox.path]; ok && bitmap.Width > 0 {
			m.lightbox.bitmap = bitmap
		} else {
			ui.Effect(c, m.lightboxEffect, m.lightboxKey())
			if bitmap, err, ok := m.lightboxEffect.Take(); ok && err == nil && bitmap.Width > 0 {
				m.lightbox.bitmap = bitmap
			}
		}
		m.viewer.Show(m.lightboxPicture())
	}
	if !m.viewer.View(c, imageviewer.Spec{Title: "笔记图片", Label: "笔记图片预览"}) {
		// The dialog closed itself: Escape, a press on the dim, or the close.
		m.lightbox = lightbox{}
	}
}

// pickPicture asks the shell for a picture and inserts it after the caret.
// pickPicture asks the shell for a picture from an input pass that has no C: the
// deferred call runs after the pointer pass, never inside the paint.
func (m *Model) pickPicture() {
	if m.cmds.PickImage == nil || m.selected == "" || m.canvas == nil {
		return
	}
	m.canvas.AfterPaint(func() { m.pickAndInsert() })
}

// pickAndInsert runs the picture dialog. The shell calls it from c.After, so the
// native dialog never runs inside a paint.
func (m *Model) pickAndInsert() {
	if m.selected == "" || m.cmds.PickImage == nil || m.cmds.ImportImage == nil {
		return
	}
	source, err := m.cmds.PickImage()
	if err != nil || source == "" {
		return
	}
	path, width, height, err := m.cmds.ImportImage(m.selected, source)
	if err != nil {
		m.report(err)
		return
	}
	m.insertPicture(domain.NoteBlock{
		Kind: domain.NoteBlockImage, ImagePath: path, ImageWidth: width,
		ImageHeight: height, ImageScale: domain.NoteImageDefaultScale,
	})
}

// dropImage forgets a picture the workspace deleted.
func (m *Model) dropImage(path string) {
	delete(m.noteImages, path)
	if m.lightbox.path == path {
		m.closeLightbox()
	}
}
