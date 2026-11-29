package notes

import (
	"bytes"
	"encoding/json"
	"errors"
	goformat "go/format"
	"strings"

	"github.com/vivaui/viva/gfx"

	"transactions/internal/components/semantic"
	"transactions/internal/domain"
)

// codeKind is one syntax category the code block paints. The lexer is small on
// purpose: a note snippet needs its comments, strings, numbers and keywords to
// read apart, not a compiler-accurate grammar.
type codeKind uint8

const (
	codePlain codeKind = iota
	codeKeyword
	codeString
	codeNumber
	codeComment
)

// codeSpan is one colored stretch of one physical code line, in bytes.
type codeSpan struct {
	start, end int
	kind       codeKind
}

// codeLanguages are the code block languages in menu order.
var codeLanguages = []struct {
	value string
	label string
}{
	{domain.NoteLanguagePlain, "纯文本"},
	{domain.NoteLanguageGo, "Go"},
	{domain.NoteLanguageJSON, "JSON"},
	{domain.NoteLanguageYAML, "YAML"},
	{domain.NoteLanguageShell, "Shell"},
}

func codeLanguageLabel(language string) string {
	for _, option := range codeLanguages {
		if option.value == domain.NoteLanguage(language) {
			return option.label
		}
	}
	return "纯文本"
}

// codeLanguageFromFence reads the language after a ``` fence; unknown aliases
// become plain text.
func codeLanguageFromFence(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "go":
		return domain.NoteLanguageGo
	case "json":
		return domain.NoteLanguageJSON
	case "yaml", "yml":
		return domain.NoteLanguageYAML
	case "sh", "bash", "shell":
		return domain.NoteLanguageShell
	}
	return domain.NoteLanguagePlain
}

// codeColor is the theme ink of one syntax category.
func codeColor(theme gfx.Theme, kind codeKind) gfx.Color {
	switch kind {
	case codeKeyword:
		return semantic.CodeKeyword(theme)
	case codeString:
		return semantic.CodeString(theme)
	case codeNumber:
		return semantic.CodeNumber(theme)
	case codeComment:
		return semantic.CodeComment(theme)
	}
	return theme.Foreground
}

// highlightCode returns the colored spans of one physical line. Plain text has
// none; the painter can then use one run for the whole line.
func highlightCode(language, line string) []codeSpan {
	switch domain.NoteLanguage(language) {
	case domain.NoteLanguageGo:
		return scanCode(line, goKeywords, true)
	case domain.NoteLanguageJSON:
		return scanCode(line, jsonKeywords, false)
	case domain.NoteLanguageYAML:
		return scanYAML(line)
	case domain.NoteLanguageShell:
		return scanShell(line)
	}
	return nil
}

var goKeywords = wordSet(
	"break", "case", "chan", "const", "continue", "default", "defer", "else",
	"fallthrough", "for", "func", "go", "goto", "if", "import", "interface",
	"map", "package", "range", "return", "select", "struct", "switch", "type", "var",
)

var jsonKeywords = wordSet("true", "false", "null")

func wordSet(words ...string) map[string]bool {
	set := make(map[string]bool, len(words))
	for _, word := range words {
		set[word] = true
	}
	return set
}

// scanCode is the common C-like scanner: comments, quoted strings, numbers and
// identifiers. It is close enough for Go and JSON, whose string and number rules
// the two need.
func scanCode(line string, keywords map[string]bool, goComments bool) []codeSpan {
	var spans []codeSpan
	for index := 0; index < len(line); {
		switch {
		case goComments && strings.HasPrefix(line[index:], "//"):
			spans = append(spans, codeSpan{start: index, end: len(line), kind: codeComment})
			index = len(line)
		case goComments && strings.HasPrefix(line[index:], "/*"):
			end := strings.Index(line[index+2:], "*/")
			if end < 0 {
				end = len(line)
			} else {
				end = index + 2 + end + 2
			}
			spans = append(spans, codeSpan{start: index, end: end, kind: codeComment})
			index = end
		case line[index] == '"' || line[index] == '`':
			end := quotedEnd(line, index, line[index])
			spans = append(spans, codeSpan{start: index, end: end, kind: codeString})
			index = end
		case line[index] == '\'':
			end := quotedEnd(line, index, '\'')
			spans = append(spans, codeSpan{start: index, end: end, kind: codeString})
			index = end
		case isDigit(line[index]) || (line[index] == '-' && index+1 < len(line) && isDigit(line[index+1])):
			end := numberEnd(line, index)
			spans = append(spans, codeSpan{start: index, end: end, kind: codeNumber})
			index = end
		case isWordStart(line[index]):
			end := index + 1
			for end < len(line) && isWord(line[end]) {
				end++
			}
			if keywords[line[index:end]] {
				spans = append(spans, codeSpan{start: index, end: end, kind: codeKeyword})
			}
			index = end
		default:
			index++
		}
	}
	return spans
}

// scanYAML colors comments, quoted strings, keys, numbers and the three scalar
// words that behave like constants. A key is the first indented word before a
// colon; a list dash before it does not hide the key.
func scanYAML(line string) []codeSpan {
	var spans []codeSpan
	for index := 0; index < len(line); {
		switch {
		case line[index] == '#':
			spans = append(spans, codeSpan{start: index, end: len(line), kind: codeComment})
			index = len(line)
		case line[index] == '"' || line[index] == '\'':
			end := quotedEnd(line, index, line[index])
			spans = append(spans, codeSpan{start: index, end: end, kind: codeString})
			index = end
		case isDigit(line[index]) || (line[index] == '-' && index+1 < len(line) && isDigit(line[index+1])):
			end := numberEnd(line, index)
			spans = append(spans, codeSpan{start: index, end: end, kind: codeNumber})
			index = end
		case isWordStart(line[index]):
			end := index + 1
			for end < len(line) && isWord(line[end]) {
				end++
			}
			word := line[index:end]
			next := end
			for next < len(line) && (line[next] == ' ' || line[next] == '\t') {
				next++
			}
			switch {
			case next < len(line) && line[next] == ':':
				spans = append(spans, codeSpan{start: index, end: end, kind: codeKeyword})
			case word == "true" || word == "false" || word == "null" || word == "~":
				spans = append(spans, codeSpan{start: index, end: end, kind: codeKeyword})
			}
			index = end
		default:
			index++
		}
	}
	return spans
}

// scanShell colors comments, both quote styles, variables and the shell's
// structural words. It deliberately stays line-local; a heredoc is shown as
// ordinary text rather than parsed.
func scanShell(line string) []codeSpan {
	var spans []codeSpan
	for index := 0; index < len(line); {
		switch {
		case line[index] == '#' && (index == 0 || line[index-1] == ' ' || line[index-1] == '\t'):
			spans = append(spans, codeSpan{start: index, end: len(line), kind: codeComment})
			index = len(line)
		case line[index] == '\'' || line[index] == '"':
			end := quotedEnd(line, index, line[index])
			spans = append(spans, codeSpan{start: index, end: end, kind: codeString})
			index = end
		case line[index] == '$' && index+1 < len(line):
			end := index + 1
			if line[end] == '{' {
				end++
				for end < len(line) && line[end] != '}' {
					end++
				}
				if end < len(line) {
					end++
				}
			} else {
				for end < len(line) && isWord(line[end]) {
					end++
				}
			}
			spans = append(spans, codeSpan{start: index, end: end, kind: codeKeyword})
			index = end
		case isDigit(line[index]):
			end := numberEnd(line, index)
			spans = append(spans, codeSpan{start: index, end: end, kind: codeNumber})
			index = end
		case isWordStart(line[index]):
			end := index + 1
			for end < len(line) && isWord(line[end]) {
				end++
			}
			if shellKeywords[line[index:end]] {
				spans = append(spans, codeSpan{start: index, end: end, kind: codeKeyword})
			}
			index = end
		default:
			index++
		}
	}
	return spans
}

var shellKeywords = wordSet(
	"if", "then", "else", "elif", "fi", "for", "while", "until", "do", "done",
	"case", "esac", "in", "function", "select", "time",
)

func isDigit(value byte) bool { return value >= '0' && value <= '9' }

func isWordStart(value byte) bool {
	return value == '_' || value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z'
}

func isWord(value byte) bool { return isWordStart(value) || isDigit(value) }

// quotedEnd is the first byte after the closing quote, or the end of the line
// when the quote stays open.
func quotedEnd(line string, start int, quote byte) int {
	for index := start + 1; index < len(line); index++ {
		if line[index] == '\\' && quote != '\'' {
			index++
			continue
		}
		if line[index] == quote {
			return index + 1
		}
	}
	return len(line)
}

// numberEnd reads a number-shaped run: digits, a decimal point, an exponent and
// the x/b/o prefixes Go and JSON accept.
func numberEnd(line string, start int) int {
	index := start
	if line[index] == '-' {
		index++
	}
	for index < len(line) {
		value := line[index]
		if isDigit(value) || value >= 'a' && value <= 'f' || value >= 'A' && value <= 'F' ||
			value == 'x' || value == 'X' || value == 'o' || value == 'O' || value == 'b' ||
			value == 'B' || value == '.' || value == '_' || value == '+' || value == '-' ||
			value == 'e' || value == 'E' {
			index++
			continue
		}
		break
	}
	return index
}

// formatCode rewrites one code block for its language. Only the two languages
// with a safe, standard formatter are accepted.
func formatCode(language, value string) (string, error) {
	switch domain.NoteLanguage(language) {
	case domain.NoteLanguageGo:
		if strings.TrimSpace(value) == "" {
			return "", errors.New("没有可格式化的代码")
		}
		out, err := goformat.Source([]byte(value))
		if err != nil {
			return "", err
		}
		// gofmt indents with tabs; a note's Tab key writes four spaces, and the
		// canvas labels show spaces as cells. Keep the same four-space indent the
		// user sees while typing.
		return strings.ReplaceAll(strings.TrimSuffix(string(out), "\n"), "\t", "    "), nil
	case domain.NoteLanguageJSON:
		if strings.TrimSpace(value) == "" {
			return "", errors.New("没有可格式化的代码")
		}
		var buffer bytes.Buffer
		if err := json.Indent(&buffer, []byte(value), "", "  "); err != nil {
			return "", err
		}
		return strings.TrimRight(buffer.String(), " \t\r\n"), nil
	}
	return "", errors.New("该语言暂不支持格式化")
}
