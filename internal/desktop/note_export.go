package desktop

import (
	"errors"
	"fmt"
	"os"

	"github.com/vivaui/viva/app"

	"transactions/internal/assets"
	"transactions/internal/domain"
	"transactions/internal/notedoc"
	"transactions/internal/repository"
)

// exportNote is the shell side of the notes page's export command. The page
// owns the snapshot of the note; the shell owns the native save dialog, the
// workspace's image files and the file write.
func (m *Model) exportNote(note domain.Note, format domain.NoteExportFormat) (string, error) {
	if m.workspace == nil {
		return "", repository.ErrNoWorkspace
	}
	if format.Extension() == "" {
		return "", fmt.Errorf("不支持的导出格式：%s", format)
	}
	if m.pickSaveFile == nil {
		return "", errors.New("无法打开保存对话框")
	}
	destination, err := m.pickSaveFile(app.SaveFileOptions{
		Title:            "导出笔记",
		SuggestedName:    notedoc.SuggestedName(note.Node.Title, format),
		DefaultExtension: format.Extension(),
		Filters: []app.FileFilter{{
			Name:    format.Label() + " 文档",
			Pattern: "*." + format.Extension(),
		}},
	})
	if errors.Is(err, app.ErrCanceled) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if destination == "" {
		return "", nil
	}
	workspace := m.workspace.Directory()
	load := func(relative string) ([]byte, error) {
		full, err := assets.Resolve(workspace, relative)
		if err != nil {
			return nil, err
		}
		return os.ReadFile(full)
	}
	if err := notedoc.Export(destination, format, note, load); err != nil {
		return "", fmt.Errorf("导出笔记失败：%w", err)
	}
	return destination, nil
}
