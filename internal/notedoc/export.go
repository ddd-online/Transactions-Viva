package notedoc

import (
	"bytes"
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
	directory := filepath.Join(filepath.Dir(destination), folder)
	links := make(map[string]string)
	used := make(map[string]bool)
	type imageWrite struct {
		name, relative string
	}
	var writes []imageWrite
	for _, block := range doc.Blocks {
		if block.Kind != domain.NoteBlockImage {
			continue
		}
		if _, done := links[block.Image]; done {
			continue
		}
		name, write, err := markdownImageName(path.Base(block.Image), directory, images[block.Image], used)
		if err != nil {
			return err
		}
		links[block.Image] = folder + "/" + name
		if write {
			writes = append(writes, imageWrite{name: name, relative: block.Image})
		}
	}
	content, err := Markdown(doc, links)
	if err != nil {
		return err
	}
	createdDirectory := false
	if len(writes) > 0 {
		if _, err := os.Stat(directory); errors.Is(err, os.ErrNotExist) {
			createdDirectory = true
		}
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return fmt.Errorf("创建 Markdown 图片目录失败：%w", err)
		}
	}
	written := make([]string, 0, len(writes))
	cleanup := func() {
		for _, file := range written {
			_ = os.Remove(file)
		}
		if createdDirectory {
			_ = os.Remove(directory)
		}
	}
	for _, image := range writes {
		full := filepath.Join(directory, image.name)
		file, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			cleanup()
			return fmt.Errorf("创建 Markdown 图片失败：%w", err)
		}
		if _, err := file.Write(images[image.relative]); err != nil {
			_ = file.Close()
			_ = os.Remove(full)
			cleanup()
			return fmt.Errorf("写入 Markdown 图片失败：%w", err)
		}
		if err := file.Close(); err != nil {
			_ = os.Remove(full)
			cleanup()
			return fmt.Errorf("写入 Markdown 图片失败：%w", err)
		}
		written = append(written, full)
	}
	if err := writeMarkdown(destination, content); err != nil {
		cleanup()
		return fmt.Errorf("写入 Markdown 失败：%w", err)
	}
	return nil
}

// markdownImageName picks the image's name inside the sidecar directory. An
// existing file with the same bytes is reused, so exporting the same note
// again does not grow the folder. A different file is left alone and the new
// image takes the next free suffix instead of overwriting someone else's file.
func markdownImageName(name, directory string, data []byte, used map[string]bool) (string, bool, error) {
	name = safeFileName(name)
	if name == domain.NoteDefaultTitle {
		name = "image"
	}
	extension := path.Ext(name)
	stem := strings.TrimSuffix(name, extension)
	for index := 1; ; index++ {
		candidate := name
		if index > 1 {
			candidate = fmt.Sprintf("%s-%d%s", stem, index, extension)
		}
		if used[candidate] {
			continue
		}
		full := filepath.Join(directory, candidate)
		info, err := os.Stat(full)
		if errors.Is(err, os.ErrNotExist) {
			used[candidate] = true
			return candidate, true, nil
		}
		if err != nil {
			return "", false, fmt.Errorf("读取 Markdown 图片位置失败：%w", err)
		}
		if info.IsDir() {
			continue
		}
		existing, err := os.ReadFile(full)
		if err != nil {
			return "", false, fmt.Errorf("读取已有 Markdown 图片失败：%w", err)
		}
		if bytes.Equal(existing, data) {
			used[candidate] = true
			return candidate, false, nil
		}
	}
}

// writeMarkdown stages the file beside its destination and moves it into place
// only after the complete content is written. Replacing an existing Markdown
// file therefore does not truncate it when the write fails.
func writeMarkdown(destination string, content []byte) error {
	file, err := os.CreateTemp(filepath.Dir(destination), ".transactions-export-*.md")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	if _, err := file.Write(content); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Chmod(temporary, 0o644); err != nil {
		return err
	}
	return os.Rename(temporary, destination)
}
