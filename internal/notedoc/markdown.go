package notedoc

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"transactions/internal/domain"
)

// Markdown renders doc as a Markdown file. imageLinks maps each stored image
// path (the block's ImagePath) to the relative path the Markdown file should
// refer to; the caller writes those image files beside the Markdown file.
func Markdown(doc Document, imageLinks map[string]string) ([]byte, error) {
	var out strings.Builder
	out.WriteString("# ")
	out.WriteString(escapeMarkdownText(singleLine(doc.Title)))
	out.WriteString("\n\n")
	for index, block := range doc.Blocks {
		switch block.Kind {
		case domain.NoteBlockHeading:
			out.WriteString(strings.Repeat("#", block.Level))
			out.WriteByte(' ')
			writeRunsMarkdown(&out, block.Runs)
			out.WriteString("\n\n")
		case domain.NoteBlockText:
			writeRunsMarkdown(&out, block.Runs)
			out.WriteString("\n\n")
		case domain.NoteBlockBullet, domain.NoteBlockOrdered:
			out.WriteString(strings.Repeat("    ", block.Depth))
			if block.Kind == domain.NoteBlockBullet {
				out.WriteString("- ")
			} else {
				number := block.Number
				if number < 1 {
					number = 1
				}
				out.WriteString(strconv.Itoa(number))
				out.WriteString(". ")
			}
			writeRunsMarkdown(&out, block.Runs)
			out.WriteByte('\n')
			if index+1 >= len(doc.Blocks) || !IsList(doc.Blocks[index+1].Kind) {
				out.WriteByte('\n')
			}
		case domain.NoteBlockCode:
			fence := markdownFence(block.Text)
			out.WriteString(fence)
			if block.Language != "" {
				out.WriteString(block.Language)
			}
			out.WriteByte('\n')
			out.WriteString(block.Text)
			if block.Text != "" && !strings.HasSuffix(block.Text, "\n") {
				out.WriteByte('\n')
			}
			out.WriteString(fence)
			out.WriteString("\n\n")
		case domain.NoteBlockDivider:
			out.WriteString("---\n\n")
		case domain.NoteBlockImage:
			link := ""
			if imageLinks != nil {
				link = imageLinks[block.Image]
			}
			if link == "" {
				return nil, fmt.Errorf("导出图片缺少文件：%s", block.Image)
			}
			out.WriteString("![](")
			out.WriteString(markdownFilePath(link))
			out.WriteString(")\n\n")
		}
	}
	return []byte(out.String()), nil
}

func writeRunsMarkdown(out *strings.Builder, runs []Run) {
	for _, run := range runs {
		if run.Link {
			out.WriteByte('[')
		}
		if run.Bold {
			out.WriteString("**")
		}
		if run.Strike {
			out.WriteString("~~")
		}
		out.WriteString(escapeMarkdownText(run.Text))
		if run.Strike {
			out.WriteString("~~")
		}
		if run.Bold {
			out.WriteString("**")
		}
		if run.Link {
			out.WriteString("](")
			out.WriteString(markdownDestination(run.Target))
			out.WriteByte(')')
		}
	}
}

// escapeMarkdownText protects text that came from the note from turning into
// Markdown syntax. Inline punctuation is escaped everywhere; block markers are
// escaped only where they start a line, so ordinary prose stays readable.
func escapeMarkdownText(text string) string {
	runes := []rune(text)
	var out strings.Builder
	lineStart := true
	for index := 0; index < len(runes); index++ {
		r := runes[index]
		if r == '\r' {
			continue
		}
		if r == '\n' {
			out.WriteByte('\n')
			lineStart = true
			continue
		}
		if lineStart && r == ' ' {
			out.WriteByte(' ')
			continue
		}
		if lineStart {
			switch {
			case r == '#' || r == '>':
				out.WriteByte('\\')
			case (r == '-' || r == '+') && index+1 < len(runes) && runes[index+1] == ' ':
				out.WriteByte('\\')
			case unicode.IsDigit(r):
				end := index
				for end < len(runes) && unicode.IsDigit(runes[end]) {
					end++
				}
				if end < len(runes) && (runes[end] == '.' || runes[end] == ')') &&
					end+1 < len(runes) && runes[end+1] == ' ' {
					out.WriteString(string(runes[index:end]))
					out.WriteByte('\\')
					out.WriteRune(runes[end])
					index = end
					lineStart = false
					continue
				}
			}
			lineStart = false
		}
		switch r {
		case '\\', '`', '*', '_', '[', ']', '~', '<', '&':
			out.WriteByte('\\')
		}
		out.WriteRune(r)
	}
	return out.String()
}

func markdownDestination(target string) string {
	return strings.NewReplacer(
		"\\", "%5C",
		" ", "%20",
		"(", "%28",
		")", "%29",
		"<", "%3C",
		">", "%3E",
		"\n", "%0A",
		"\r", "",
	).Replace(target)
}

// markdownFilePath escapes a file path written beside the Markdown file. Each
// segment is a literal filesystem name, so its percent sign is escaped too;
// URLs keep their existing escapes and use markdownDestination instead.
func markdownFilePath(target string) string {
	segments := strings.Split(target, "/")
	for index, segment := range segments {
		segments[index] = strings.NewReplacer(
			"%", "%25", " ", "%20", "(", "%28", ")", "%29",
			"#", "%23", "?", "%3F", "<", "%3C", ">", "%3E",
		).Replace(segment)
	}
	return strings.Join(segments, "/")
}

func markdownFence(code string) string {
	longest := 0
	for index := 0; index < len(code); {
		if code[index] != '`' {
			index++
			continue
		}
		end := index
		for end < len(code) && code[end] == '`' {
			end++
		}
		if run := end - index; run > longest {
			longest = run
		}
		index = end
	}
	if longest < 3 {
		longest = 3
	} else {
		longest++
	}
	return strings.Repeat("`", longest)
}

func singleLine(text string) string {
	text = strings.ReplaceAll(text, "\r\n", " ")
	text = strings.ReplaceAll(text, "\n", " ")
	return text
}
