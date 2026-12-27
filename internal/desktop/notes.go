package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"transactions/internal/assets"
	"transactions/internal/config"
	notespage "transactions/internal/pages/notes"
	"transactions/internal/repository"
)

// setNotesPageSize stores the note page's width and hands it to the 笔记 page.
// The page is a measure, not content: the next paint wraps at it, and no note is
// reloaded.
func (m *Model) setNotesPageSize(page config.NotePage) error {
	if page.Mode != config.NotePageA4 && page.Mode != config.NotePageRatio {
		page.Mode = config.NotePageA4
	}
	page.Scale = config.ClampScale(page.Scale)
	if err := m.updateConfig(func(c *config.AppConfig) error {
		c.NotesPage = page
		return nil
	}); err != nil {
		return err
	}
	m.notes.SetPageSize(notesPageSize(page))
	return nil
}

// notesPageSize maps the configuration onto the page's own measure. The config
// keeps whole percent because it is what the slider and the file hold; the page
// wants the share.
func notesPageSize(page config.NotePage) notespage.PageSize {
	if page.Mode == config.NotePageRatio {
		return notespage.PageSize{Scale: float32(page.Scale) / 100}
	}
	return notespage.PageSize{A4: true}
}

// notesCommands is the platform work the 笔记 page asks for: the picture dialog,
// the workspace's picture files and the clipboard.
func (m *Model) notesCommands() notespage.Commands {
	return notespage.Commands{
		PickImage:   m.pickNoteImage,
		ImportImage: m.importNoteImage,
		PasteImage:  m.pasteNoteImage,
		CopyImage:   m.copyNoteImage,
		LoadImage:   m.loadNoteImage,
		LoadView:    m.loadNoteView,
		CopyText:    app.SetClipboardText,
		OpenURL:     app.OpenURL,
		ExportNote:  m.exportNote,
	}
}

// pickNoteImage opens the picture dialog and returns the chosen file. The
// picker is the shell's own, so a test can answer it without a native dialog.
func (m *Model) pickNoteImage() (string, error) {
	if m.pickNoteFile == nil {
		return "", nil
	}
	path, err := m.pickNoteFile()
	if errors.Is(err, app.ErrCanceled) {
		return "", nil
	}
	return path, err
}

// importNoteImage stores one file under notes/<noteID>/ and reports its size.
func (m *Model) importNoteImage(noteID, source string) (string, int, int, error) {
	if m.workspace == nil {
		return "", 0, 0, repository.ErrNoWorkspace
	}
	display, format, width, height, err := readNotePicture(source)
	if err != nil {
		return "", 0, 0, err
	}
	path, err := assets.SaveNoteImage(m.workspace.Directory(), noteID, assets.NewName(), display, format)
	if err != nil {
		return "", 0, 0, err
	}
	return path, width, height, nil
}

// pasteNoteImage stores the clipboard's picture under notes/<noteID>/.
func (m *Model) pasteNoteImage(noteID string) (string, int, int, error) {
	if m.workspace == nil {
		return "", 0, 0, repository.ErrNoWorkspace
	}
	data, err := app.ClipboardImagePNG()
	if err != nil {
		return "", 0, 0, err
	}
	picture, err := assets.Decode(data)
	if err != nil {
		return "", 0, 0, err
	}
	path, err := assets.SaveNoteImage(m.workspace.Directory(), noteID, assets.NewName(), data, assets.FormatPNG)
	if err != nil {
		return "", 0, 0, err
	}
	bounds := picture.Bounds()
	return path, bounds.Dx(), bounds.Dy(), nil
}

// copyNoteImage puts a stored picture on the clipboard as the picture itself, the
// way a photo viewer's Copy does: any application's Paste inserts it. A stored PNG
// goes over byte for byte; another format is decoded and written once as PNG, and a
// picture the clipboard refuses as too large is scaled down until it fits.
func (m *Model) copyNoteImage(relative string) error {
	if m.workspace == nil {
		return repository.ErrNoWorkspace
	}
	full, err := assets.Resolve(m.workspace.Directory(), relative)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return fmt.Errorf("读取图片失败：%w", err)
	}
	if assets.Sniff(data) == assets.FormatPNG {
		if err := app.SetClipboardImage(data); !errors.Is(err, app.ErrTooLarge) {
			return err
		}
	}
	picture, err := assets.Decode(data)
	if err != nil {
		return err
	}
	return putClipboardPicture(picture)
}

// putClipboardPicture writes a decoded picture to the clipboard as PNG. The
// clipboard takes 32 MiB of PNG within 32 megapixels, which a stored photograph can
// exceed, so a picture it refuses is scaled down and written again: half a photograph
// still pastes, where an entry that only ever reports "too large" does not.
func putClipboardPicture(picture image.Image) error {
	for {
		var buffer bytes.Buffer
		if err := png.Encode(&buffer, picture); err != nil {
			return fmt.Errorf("生成图片失败：%w", err)
		}
		err := app.SetClipboardImage(buffer.Bytes())
		if !errors.Is(err, app.ErrTooLarge) {
			return err
		}
		bounds := picture.Bounds()
		edge := max(bounds.Dx(), bounds.Dy())
		if edge < 64 {
			return err
		}
		picture = assets.Fit(picture, edge*3/4)
	}
}

// loadNoteImage decodes one stored picture for painting.
func (m *Model) loadNoteImage(relative string, maxEdge int) (gfx.Bitmap, error) {
	if m.workspace == nil {
		return gfx.Bitmap{}, repository.ErrNoWorkspace
	}
	return assets.Load(m.workspace.Directory(), relative, maxEdge)
}

// loadNoteView decodes a picture's view copy: the picture scaled and encoded once
// beside the original, so opening a note or its lightbox decodes a few
// megapixels instead of the camera original. A picture imported before the copy
// existed gets one on its first open, and never pays for it again.
func (m *Model) loadNoteView(relative string, maxEdge int) (gfx.Bitmap, error) {
	if m.workspace == nil {
		return gfx.Bitmap{}, repository.ErrNoWorkspace
	}
	return assets.LoadView(m.workspace.Directory(), relative, maxEdge)
}

// readNotePicture reads one file and returns the bytes to store, their format
// and the picture's size. HEIC is transcoded to JPEG first: the workspace keeps
// one display copy, and the editor decodes that copy.
func readNotePicture(source string) ([]byte, assets.Format, int, int, error) {
	data, err := os.ReadFile(source)
	if err != nil {
		return nil, "", 0, 0, fmt.Errorf("读取图片失败：%w", err)
	}
	if len(data) > assets.MaxImageBytes {
		return nil, "", 0, 0, fmt.Errorf("图片超过 %d MB", assets.MaxImageBytes>>20)
	}
	picture, err := assets.Decode(data)
	if err != nil {
		return nil, "", 0, 0, err
	}
	format := assets.Sniff(data)
	if format == assets.FormatHEIC {
		data, err = assets.EncodeJPEG(picture, assets.DisplayJPEGQuality)
		if err != nil {
			return nil, "", 0, 0, err
		}
		format = assets.FormatJPEG
	}
	if !format.Displayable() {
		return nil, "", 0, 0, fmt.Errorf("不支持的图片格式：%s", format)
	}
	bounds := picture.Bounds()
	return data, format, bounds.Dx(), bounds.Dy(), nil
}
