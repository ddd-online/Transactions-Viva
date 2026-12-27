package domain

// NoteExportFormat 是一篇笔记能导出成的文件形态。格式名是给菜单看的，扩展名是
// 给系统保存对话框与文件名看的；导出文档本身由 internal/notedoc 从同一份笔记块
// 模型生成，格式只决定最终写哪一种文件。
type NoteExportFormat string

const (
	// NoteExportMarkdown 是 Markdown（.md），图片随文件放在同目录的
	// <文件名>_files/ 下。
	NoteExportMarkdown NoteExportFormat = "markdown"
	// NoteExportPDF 是 A4 纵向的 PDF（.pdf），文字可选中、图片嵌入。
	NoteExportPDF NoteExportFormat = "pdf"
	// NoteExportDOCX 是 Word 文档（.docx），标题与列表使用 Word 样式，图片嵌入。
	NoteExportDOCX NoteExportFormat = "docx"
)

// NoteExportFormats 是笔记信息菜单里的顺序。
var NoteExportFormats = [...]NoteExportFormat{
	NoteExportMarkdown,
	NoteExportPDF,
	NoteExportDOCX,
}

// Label 是格式在菜单里的名字。
func (f NoteExportFormat) Label() string {
	switch f {
	case NoteExportMarkdown:
		return "Markdown"
	case NoteExportPDF:
		return "PDF"
	case NoteExportDOCX:
		return "DOCX"
	default:
		return ""
	}
}

// Extension 是格式的扩展名，不带点。
func (f NoteExportFormat) Extension() string {
	switch f {
	case NoteExportMarkdown:
		return "md"
	case NoteExportPDF:
		return "pdf"
	case NoteExportDOCX:
		return "docx"
	default:
		return ""
	}
}
