package notedoc

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"

	"transactions/internal/domain"
)

// Export writes note to destination in format. load supplies the bytes of each
// image path the note references. Markdown writes its images beside the file
// in <name>_files/; PDF and DOCX embed them.
func Export(destination string, format domain.NoteExportFormat, note domain.Note, load ImageLoader) error {
	if strings.TrimSpace(destination) == "" {
		return errors.New("导出路径为空")
	}
	doc := Build(note)
	images, err := loadImages(doc, load)
	if err != nil {
		return err
	}
	switch format {
	case domain.NoteExportMarkdown:
		return exportMarkdown(destination, doc, images)
	case domain.NoteExportPDF:
		return exportPDF(destination, doc, images)
	case domain.NoteExportDOCX:
		return exportDOCX(destination, doc, images)
	default:
		return fmt.Errorf("不支持的导出格式：%s", format)
	}
}

// SuggestedName is the plain file name a save dialog offers for a note title.
// The title has already been through domain.NoteDisplayTitle by the caller;
// this still protects against characters Windows forbids, reserved names and
// a title that would overflow the filesystem's component limit.
func SuggestedName(title string, format domain.NoteExportFormat) string {
	title = strings.TrimSpace(title)
	if title == "" {
		title = domain.NoteDefaultTitle
	}
	title = safeFileName(title)
	if extension := format.Extension(); extension != "" {
		return title + "." + extension
	}
	return title
}

func safeFileName(name string) string {
	var out strings.Builder
	for _, r := range name {
		switch {
		case r == 0 || r == '\r' || r == '\n' || r == '\t' || unicode.IsControl(r):
			out.WriteByte(' ')
		case strings.ContainsRune(`<>:"/\|?*`, r):
			out.WriteByte('_')
		default:
			out.WriteRune(r)
		}
	}
	name = strings.TrimSpace(out.String())
	name = strings.TrimRight(name, ". ")
	if name == "" {
		name = domain.NoteDefaultTitle
	}
	runes := []rune(name)
	if len(runes) > 100 {
		name = strings.TrimRight(string(runes[:100]), ". ")
	}
	base := name
	if cut := strings.IndexByte(base, '.'); cut >= 0 {
		base = base[:cut]
	}
	switch strings.ToUpper(strings.TrimSpace(base)) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		name = "_" + name
	}
	return name
}

func exportMarkdown(destination string, doc Document, images map[string][]byte) error {
	base := strings.TrimSuffix(filepath.Base(destination), filepath.Ext(destination))
	if base == "" {
		base = domain.NoteDefaultTitle
	}
	folder := base + "_files"
	links := make(map[string]string)
	names := make(map[string]string)
	used := make(map[string]bool)
	for _, block := range doc.Blocks {
		if block.Kind != domain.NoteBlockImage {
			continue
		}
		if _, done := links[block.Image]; done {
			continue
		}
		name := uniqueAssetName(path.Base(block.Image), used)
		names[block.Image] = name
		links[block.Image] = folder + "/" + name
	}
	content, err := Markdown(doc, links)
	if err != nil {
		return err
	}
	directory := filepath.Join(filepath.Dir(destination), folder)
	createdDirectory := false
	if len(names) > 0 {
		if _, err := os.Stat(directory); errors.Is(err, os.ErrNotExist) {
			createdDirectory = true
		}
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return fmt.Errorf("创建 Markdown 图片目录失败：%w", err)
		}
	}
	written := make([]string, 0, len(names))
	cleanup := func() {
		for _, file := range written {
			_ = os.Remove(file)
		}
		if createdDirectory {
			_ = os.Remove(directory)
		}
	}
	for relative, name := range names {
		full := filepath.Join(directory, name)
		if err := os.WriteFile(full, images[relative], 0o644); err != nil {
			cleanup()
			return fmt.Errorf("写入 Markdown 图片失败：%w", err)
		}
		written = append(written, full)
	}
	if err := os.WriteFile(destination, content, 0o644); err != nil {
		cleanup()
		return fmt.Errorf("写入 Markdown 失败：%w", err)
	}
	return nil
}

func uniqueAssetName(name string, used map[string]bool) string {
	name = safeFileName(name)
	if name == domain.NoteDefaultTitle {
		name = "image"
	}
	if !used[name] {
		used[name] = true
		return name
	}
	extension := path.Ext(name)
	stem := strings.TrimSuffix(name, extension)
	for index := 2; ; index++ {
		candidate := fmt.Sprintf("%s-%d%s", stem, index, extension)
		if !used[candidate] {
			used[candidate] = true
			return candidate
		}
	}
}
