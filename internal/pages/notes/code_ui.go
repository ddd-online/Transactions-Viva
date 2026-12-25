package notes

import (
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
)

// codeActionKind is one of the controls in a code block's head.
type codeActionKind uint8

const (
	codeActionLanguage codeActionKind = iota
	codeActionFormat
	codeActionCopy
)

// codeAction is one declared head control. The last paint's list is what the
// pointer hit test reads, because the head is painted on the body canvas.
type codeAction struct {
	block int
	kind  codeActionKind
	part  int
	rect  gfx.Rect
}

// codeMenuState is the language menu of one code block.
type codeMenuState struct {
	open  bool
	block int
	at    gfx.Point
}

const (
	// partCodeActionBase is the first code-head part inside the body control. The
	// four slots per block keep the identity stable across paints.
	partCodeActionBase = 2000
)

// codeLanguageActionID is the part of one code-head action.
func codeLanguageActionID(block int, kind codeActionKind) int {
	return partCodeActionBase + block*4 + int(kind)
}

// codeActionFromPart decodes a body part into a code-head action.
func codeActionFromPart(index int) (int, codeActionKind, bool) {
	if index < partCodeActionBase {
		return 0, 0, false
	}
	relative := index - partCodeActionBase
	block := relative / 4
	kind := codeActionKind(relative % 4)
	if kind > codeActionCopy {
		return 0, 0, false
	}
	return block, kind, true
}

// codeActive reports whether a code block's head is open: the pointer is on the
// block or the caret is inside it.
func (m *Model) codeActive(block int) bool {
	if m.hoverBlock == block {
		return true
	}
	return m.caretBlock() == block && m.canvas != nil && m.canvas.Focused() == m.bodyKey
}

// paintCode paints every code block: its surface, head and syntax-colored rows.
// The body is one canvas control, so the head's hits are declared here and read
// by bodyPointer.
func (m *Model) paintCode(canvas *gfx.Canvas, theme *ui.Theme, rect gfx.Rect,
	column, offsetY, width float32) {
	m.codeActions = m.codeActions[:0]
	for block := range m.draft.blocks() {
		if m.draft.blocks()[block].Kind != domain.NoteBlockCode {
			continue
		}
		extent := m.bodyLayout.extent[block]
		top := offsetY + extent.top
		if top+extent.height < rect.Y || top > rect.Y+rect.Height {
			continue
		}
		surface := gfx.Rect{X: column, Y: top, Width: width, Height: extent.height}
		radius := theme.Metrics.RadiusControl
		canvas.RoundedBorder(surface, radius, 1, theme.Border, theme.Muted)
		m.paintCodeHead(canvas, theme, block, surface, width)
		m.paintCodeRows(canvas, theme, block, surface, column, offsetY, width)
	}
}

// paintCodeHead paints the language and, while the block is active, the format
// and copy actions. It declares each visible control's hit at the same time.
func (m *Model) paintCodeHead(canvas *gfx.Canvas, theme *ui.Theme, block int,
	surface gfx.Rect, width float32) {
	language := m.draft.blocks()[block].Language
	label := codeLanguageLabel(language)
	labelWidth := canvas.TextWidth(label, typography.SizeCaption)
	langRect := gfx.Rect{
		X: surface.X + codePadX, Y: surface.Y + (codeHeaderHeight-codeChipHeight)/2,
		Width: labelWidth + 2*codeChipPadX + codeChevronGap + codeChevronSize, Height: codeChipHeight,
	}
	langID := m.bodyInput.Parts().At(codeLanguageActionID(block, codeActionLanguage))
	canvas.HitWithOptions(langID, langRect, "代码语言 "+label, gfx.HitOptions{
		Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand, SkipFocus: true,
	})
	if canvas.Hovered() == langID {
		canvas.Rounded(langRect, theme.Metrics.RadiusItem(), theme.Hover)
	}
	style := gfx.TextStyle{Size: typography.SizeCaption, Color: theme.MutedForeground}
	canvas.Label(label, gfx.Rect{
		X: langRect.X + codeChipPadX, Y: langRect.Y, Width: labelWidth, Height: langRect.Height,
	}, style)
	canvas.DrawIcon(icons.ChevronDown, gfx.Rect{
		X:     langRect.X + codeChipPadX + labelWidth + codeChevronGap,
		Y:     langRect.Y + (langRect.Height-codeChevronSize)/2,
		Width: codeChevronSize, Height: codeChevronSize,
	}, theme.MutedForeground)
	m.codeActions = append(m.codeActions, codeAction{
		block: block, kind: codeActionLanguage, part: codeLanguageActionID(block, codeActionLanguage), rect: langRect,
	})

	if !m.codeActive(block) {
		return
	}
	text := m.draft.blockText(block)
	right := surface.X + width - codePadX
	if strings.TrimSpace(text) != "" {
		right = m.codeHeadAction(canvas, theme, block, codeActionCopy, "复制", right, surface.Y)
	}
	if domain.NoteLanguageFormattable(language) && strings.TrimSpace(text) != "" {
		m.codeHeadAction(canvas, theme, block, codeActionFormat, "格式化", right, surface.Y)
	}
}

// codeHeadAction paints one trailing head control and returns the right edge the
// next one starts from.
func (m *Model) codeHeadAction(canvas *gfx.Canvas, theme *ui.Theme, block int,
	kind codeActionKind, label string, right, surfaceY float32) float32 {
	width := canvas.TextWidth(label, typography.SizeCaption) + 2*codeChipPadX
	rect := gfx.Rect{X: right - width, Y: surfaceY + (codeHeaderHeight-codeChipHeight)/2, Width: width, Height: codeChipHeight}
	part := codeLanguageActionID(block, kind)
	id := m.bodyInput.Parts().At(part)
	canvas.HitWithOptions(id, rect, label+"代码", gfx.HitOptions{
		Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand, SkipFocus: true,
	})
	if canvas.Hovered() == id {
		canvas.Rounded(rect, theme.Metrics.RadiusItem(), theme.Hover)
	}
	canvas.LabelAligned(label, rect, gfx.TextStyle{Size: typography.SizeCaption, Color: theme.Foreground}, gfx.AlignCenter)
	m.codeActions = append(m.codeActions, codeAction{block: block, kind: kind, part: part, rect: rect})
	return rect.X - 4
}

// paintCodeRows paints the code text, selection and composition inside one code
// block. The head is already painted, so this clips to the code area.
func (m *Model) paintCodeRows(canvas *gfx.Canvas, theme *ui.Theme, block int,
	surface gfx.Rect, column, offsetY, width float32) {
	text := m.draft.blockText(block)
	style := gfx.TextStyle{Size: codeFontSize, Weight: gfx.WeightRegular, Mono: true, Color: theme.Foreground}
	m.followCodeScroll(canvas, block, surface, width, text, style)
	scroll := m.codeScroll[block]
	textX := column + codePadX - scroll
	area := gfx.Rect{
		X: column + 1, Y: surface.Y + codeHeaderHeight,
		Width: max(width-2, 0), Height: max(surface.Height-codeHeaderHeight, 0),
	}
	canvas.Clip(area)
	defer canvas.Unclip()
	if text == "" && !m.draft.editor().CompositionActive() &&
		m.draft.blocks()[block].Kind == domain.NoteBlockCode {
		placeholder := gfx.TextStyle{Size: codeFontSize, Weight: gfx.WeightRegular, Mono: true, Color: theme.MutedForeground}
		canvas.Label("输入代码", gfx.Rect{X: textX, Y: surface.Y + codeHeaderHeight + codePadY,
			Width: max(width-2*codePadX, 0), Height: lineHeight(codeFontSize)}, placeholder)
		return
	}
	selection := m.draft.editor().Selection()
	selStart, selEnd := m.draft.editor().ByteOffset(selection.Start), m.draft.editor().ByteOffset(selection.End)
	if selStart > selEnd {
		selStart, selEnd = selEnd, selStart
	}
	compositionStart, compositionEnd := 0, 0
	if composition, ok := m.draft.editor().Composition(); ok {
		compositionStart = m.draft.editor().ByteOffset(composition.Start)
		compositionEnd = m.draft.editor().ByteOffset(composition.End)
	}
	outline := theme.Primary.WithAlpha(0.22)
	for _, row := range m.bodyLayout.rows {
		if row.block != block || row.start > len(text) {
			continue
		}
		end := min(row.end, len(text))
		line := text[row.start:end]
		y := offsetY + row.y
		if y+row.height < area.Y || y > area.Y+area.Height {
			continue
		}
		global := m.draft.blockStart(block) + row.start
		if selEnd > selStart && selEnd > global && selStart < global+len(line) {
			start := max(selStart, global) - global
			end := min(selEnd, global+len(line)) - global
			x := textX + canvas.TextCaretStyle(line, style, start)
			right := textX + canvas.TextCaretStyle(line, style, end)
			canvas.Fill(gfx.Rect{X: x, Y: y, Width: right - x, Height: row.height}, outline)
		}
		m.paintCodeLine(canvas, theme, line, textX, y, row.height, style, m.draft.blocks()[block].Language)
		if compositionEnd > compositionStart && compositionEnd > global && compositionStart < global+len(line) {
			start := max(compositionStart, global) - global
			end := min(compositionEnd, global+len(line)) - global
			if end > start {
				x := textX + canvas.TextCaretStyle(line, style, start)
				right := textX + canvas.TextCaretStyle(line, style, end)
				canvas.Fill(gfx.Rect{X: x, Y: y + row.height - 2, Width: right - x, Height: 1}, theme.Foreground)
			}
		}
	}
}

// paintCodeLine paints one physical code line: plain gaps with the foreground,
// then each syntax run with its own ink. The monospace face makes the running x
// exact without shaping the whole line again.
func (m *Model) paintCodeLine(canvas *gfx.Canvas, theme *ui.Theme, line string, x, y, height float32,
	style gfx.TextStyle, language string) {
	spans := highlightCode(language, line)
	cursor := 0
	for _, span := range spans {
		if span.start > cursor {
			m.paintCodeRun(canvas, line[cursor:span.start], x, y, height, style, theme.Foreground)
			x += canvas.TextWidthStyle(line[cursor:span.start], style)
		}
		run := line[span.start:span.end]
		m.paintCodeRun(canvas, run, x, y, height, style, codeColor(*theme, span.kind))
		x += canvas.TextWidthStyle(run, style)
		cursor = span.end
	}
	if cursor < len(line) {
		m.paintCodeRun(canvas, line[cursor:], x, y, height, style, theme.Foreground)
	}
}

func (m *Model) paintCodeRun(canvas *gfx.Canvas, run string, x, y, height float32, style gfx.TextStyle, color gfx.Color) {
	if run == "" {
		return
	}
	style.Color = color
	canvas.Label(run, gfx.Rect{X: x, Y: y, Width: 10000, Height: height}, style)
}

// codeBlockAtY finds a code block from a window y, header included.
func (m *Model) codeBlockAtY(y float32) int {
	local := y - bodyOffset(m.bodyPane)
	for block, extent := range m.bodyLayout.extent {
		if block >= len(m.draft.blocks()) || m.draft.blocks()[block].Kind != domain.NoteBlockCode {
			continue
		}
		if local >= extent.top && local <= extent.top+extent.height {
			return block
		}
	}
	return -1
}

// scrollCode moves one code block sideways by delta pixels and clamps the offset
// to the longest line it holds.
func (m *Model) scrollCode(block int, delta float32) {
	if m.canvas == nil || block < 0 || block >= len(m.draft.blocks()) {
		return
	}
	style := codeTextStyle(m.theme)
	text := m.draft.blockText(block)
	maxLine := float32(0)
	for _, line := range strings.Split(text, "\n") {
		maxLine = max(maxLine, m.canvas.TextWidthStyle(line, style))
	}
	available := max(m.bodyLayout.width-2*codePadX, 1)
	limit := max(maxLine-available, 0)
	m.codeScroll[block] = min(max(m.codeScroll[block]+delta, 0), limit)
}

// followCodeScroll keeps the caret of a code block inside the visible code
// width. A long line scrolls sideways under the caret; a short one returns to
// its start instead of keeping an offset with nothing to reveal.
func (m *Model) followCodeScroll(canvas *gfx.Canvas, block int, surface gfx.Rect, width float32, text string, style gfx.TextStyle) {
	if m.caretBlock() != block {
		return
	}
	caret := m.draft.editor().ByteOffset(m.draft.editor().Caret())
	_, inBlock := m.draft.position(caret)
	row, ok := m.rowOf(block, inBlock)
	if !ok {
		return
	}
	if row.start > len(text) {
		return
	}
	line := ""
	if row.start < len(text) {
		line = text[row.start:min(row.end, len(text))]
	}
	caretX := canvas.TextCaretStyle(line, style, max(0, min(inBlock-row.start, len(line))))
	available := max(width-2*codePadX, 1)
	scroll := m.codeScroll[block]
	if caretX-scroll > available-8 {
		scroll = caretX - available + 8
	}
	if caretX-scroll < 0 {
		scroll = caretX
	}
	if lineWidth := canvas.TextWidthStyle(line, style); scroll > max(lineWidth-available, 0) {
		scroll = max(lineWidth-available, 0)
	}
	m.codeScroll[block] = max(scroll, 0)
}

// codeLanguageMenu declares the language menu of the code block whose head was
// clicked. It is a context menu at the language control, not a second dropdown
// implementation.
func (m *Model) codeLanguageMenu(body ui.Box) {
	if !m.codeMenu.open {
		return
	}
	block := m.codeMenu.block
	if block < 0 || block >= len(m.draft.blocks()) ||
		m.draft.blocks()[block].Kind != domain.NoteBlockCode {
		m.codeMenu.open = false
		return
	}
	ui.ContextMenuAt(body, &m.codeMenu.open, m.codeMenu.at, func(items *ui.MenuItems) {
		current := m.draft.blocks()[block].Language
		for _, option := range codeLanguages {
			item := items.Item(option.label).Chosen(option.value == current)
			if item.Clicked() {
				m.setCodeLanguage(block, option.value)
				return
			}
		}
	})
}

// codeActionAt turns a body part into the head action it names, if it is visible.
func (m *Model) codeActionAt(target gfx.ID) (codeAction, bool) {
	index, ok := target.In(m.bodyInput.Parts())
	if !ok {
		return codeAction{}, false
	}
	for _, action := range m.codeActions {
		if action.part == index {
			return action, true
		}
	}
	return codeAction{}, false
}

// codeActionAtPoint finds a head control by its painted rectangle. The body's
// text hit can win the pointer over a small canvas hit, so the press is also
// located from the point the head declared.
func (m *Model) codeActionAtPoint(x, y float32) (codeAction, bool) {
	for _, action := range m.codeActions {
		if x >= action.rect.X && x <= action.rect.X+action.rect.Width &&
			y >= action.rect.Y && y <= action.rect.Y+action.rect.Height {
			return action, true
		}
	}
	return codeAction{}, false
}

// handleCodeAction runs one head control. The caller has already checked that
// the press is a primary click on an action.
func (m *Model) handleCodeAction(action codeAction) {
	if action.block < 0 || action.block >= len(m.draft.blocks()) {
		return
	}
	switch action.kind {
	case codeActionLanguage:
		m.codeMenu = codeMenuState{open: true, block: action.block,
			at: gfx.Point{X: action.rect.X, Y: action.rect.Y + action.rect.Height + 4}}
	case codeActionFormat:
		m.formatCodeBlock(action.block)
	case codeActionCopy:
		m.copyCodeBlock(action.block)
	}
}

// setCodeLanguage changes one code block's language and keeps the change in the
// draft's undo history.
func (m *Model) setCodeLanguage(block int, language string) {
	if block < 0 || block >= len(m.draft.blocks()) ||
		m.draft.blocks()[block].Kind != domain.NoteBlockCode ||
		m.draft.blocks()[block].Language == domain.NoteLanguage(language) {
		m.codeMenu.open = false
		return
	}
	m.metaEdit(func() {
		m.draft.document.setBlockLanguage(block, language)
		m.codeMenu.open = false
	})
}

// formatCodeBlock formats one Go or JSON block. The text is replaced only when
// the formatter accepts it; a failure leaves the note untouched.
func (m *Model) formatCodeBlock(block int) {
	if block < 0 || block >= len(m.draft.blocks()) {
		return
	}
	code := m.draft.blocks()[block]
	if code.Kind != domain.NoteBlockCode || !domain.NoteLanguageFormattable(code.Language) {
		return
	}
	formatted, err := formatCode(code.Language, m.draft.blockText(block))
	if err != nil {
		m.toaster.Show(err.Error(), "", ui.ToastError)
		return
	}
	m.metaEdit(func() {
		m.draft.document.setBlockText(block, formatted)
	})
}

// copyCodeBlock puts the block's source, without its head, on the clipboard.
func (m *Model) copyCodeBlock(block int) {
	if block < 0 || block >= len(m.draft.blocks()) || m.cmds.CopyText == nil {
		return
	}
	if err := m.cmds.CopyText(m.draft.blockText(block)); err != nil {
		m.toaster.Show(err.Error(), "", ui.ToastError)
		return
	}
	m.toaster.Show("已复制代码", "", ui.ToastDefault)
}

// insertCodeBlock adds a code block at the caret and focuses it.
func (m *Model) insertCodeBlock() {
	if m.selected == "" {
		return
	}
	block := -1
	m.metaEdit(func() {
		block = m.draft.document.insertCode(domain.NoteLanguagePlain)
		m.focusBody = true
	})
	if block < 0 {
		return
	}
}

// codeBlockMenu is the grip menu for a code block: language, format and copy,
// then delete. Conversion out of code is deliberately absent.
func (m *Model) codeBlockMenu(items *ui.MenuItems, block int) {
	code := m.draft.blocks()[block]
	items.Sub("代码语言", func(sub *ui.MenuItems) {
		for _, option := range codeLanguages {
			item := sub.Item(option.label).Chosen(option.value == code.Language)
			if item.Clicked() {
				m.setCodeLanguage(block, option.value)
				return
			}
		}
	}).Icon(icons.Languages)
	text := m.draft.blockText(block)
	if domain.NoteLanguageFormattable(code.Language) && strings.TrimSpace(text) != "" {
		if items.Item("格式化代码").Icon(icons.Code).Clicked() {
			m.formatCodeBlock(block)
		}
	}
	if strings.TrimSpace(text) != "" {
		if items.Item("复制代码").Icon(icons.Copy).Clicked() {
			m.copyCodeBlock(block)
		}
	}
	items.Separator()
	if items.Item("上移一块").Icon(icons.ArrowUpWideNarrow).Disabled(block <= 0).Clicked() {
		m.chooseBlockMenu(block, bodyCommand{label: "上移一块", move: -1, icon: icons.ArrowUpWideNarrow})
		return
	}
	if items.Item("下移一块").Icon(icons.ArrowDownNarrowWide).
		Disabled(block >= len(m.draft.blocks())-1).Clicked() {
		m.chooseBlockMenu(block, bodyCommand{label: "下移一块", move: 1, icon: icons.ArrowDownNarrowWide})
		return
	}
	items.Separator()
	if items.Item("删除块").Icon(icons.Trash2).Destructive().Clicked() {
		m.deleteBlock(block)
	}
}

// codeFenceMarks are the marks a prose line can hold to become a code block when
// Enter follows: the Markdown ``` and the Chinese ···, which Chinese punctuation
// types without leaving the input method. Either mark may be followed by a
// language name.
var codeFenceMarks = [...]string{"```", "···"}

// codeFence reports the block whose text is a complete fence and the language
// named after it. It is read before Enter commits the fence.
func (m *Model) codeFence() (int, string, bool) {
	offset := m.draft.editor().ByteOffset(m.draft.editor().Caret())
	block, inBlock := m.draft.position(offset)
	if block < 0 || block >= len(m.draft.blocks()) ||
		m.draft.blocks()[block].Kind != domain.NoteBlockText {
		return 0, "", false
	}
	line := m.draft.blockText(block)
	if inBlock != len(line) {
		return 0, "", false
	}
	mark, ok := codeFenceMark(line)
	if !ok {
		return 0, "", false
	}
	suffix := strings.TrimSpace(strings.TrimPrefix(line, mark))
	if strings.ContainsAny(suffix, "`· \t") {
		return 0, "", false
	}
	return block, codeLanguageFromFence(suffix), true
}

// codeFenceMark reports the fence mark a line starts with.
func codeFenceMark(line string) (string, bool) {
	for _, mark := range codeFenceMarks {
		if strings.HasPrefix(line, mark) {
			return mark, true
		}
	}
	return "", false
}

// commitCodeFence turns a fence into a code block. The fence marks leave the
// text and the caret starts inside the new block.
func (m *Model) commitCodeFence(block int, language string) {
	m.metaEdit(func() {
		m.draft.document.setBlockText(block, "")
		m.draft.document.setKind(block, domain.NoteBlockCode, 0)
		m.draft.document.setBlockLanguage(block, language)
		if block+1 >= len(m.draft.blocks()) {
			m.draft.document.appendText()
		}
		m.draft.document.moveTo(m.draft.blockStart(block), false)
		m.focusBody = true
	})
}

// codeTextStyle is the monospace style every code measurement uses.
func codeTextStyle(theme *ui.Theme) gfx.TextStyle {
	return gfx.TextStyle{Size: codeFontSize, Weight: gfx.WeightRegular, Mono: true, Color: theme.Foreground}
}

// codeBlockAtCaret reports the code block holding the caret and the caret's
// offset inside that block.
func (m *Model) codeBlockAtCaret() (int, int, bool) {
	if m.draft.editor() == nil {
		return 0, 0, false
	}
	block, inBlock := m.draft.position(m.draft.editor().ByteOffset(m.draft.editor().Caret()))
	if block < 0 || block >= len(m.draft.blocks()) ||
		m.draft.blocks()[block].Kind != domain.NoteBlockCode {
		return 0, 0, false
	}
	return block, inBlock, true
}

// codeTab inserts four spaces in a code block, or removes one level of leading
// spaces on Shift+Tab. It is one undo step and only touches the active code
// block.
func (m *Model) codeTab(shift bool) {
	block, inBlock, ok := m.codeBlockAtCaret()
	if !ok {
		return
	}
	text := m.draft.blockText(block)
	lineStart := strings.LastIndex(text[:min(inBlock, len(text))], "\n") + 1
	count := 0
	if shift {
		for lineStart+count < len(text) && count < 4 && text[lineStart+count] == ' ' {
			count++
		}
		if count == 0 {
			return
		}
	}
	m.metaEdit(func() {
		if shift {
			m.draft.document.setBlockText(block, text[:lineStart]+text[lineStart+count:])
			m.draft.document.moveTo(m.draft.blockStart(block)+max(lineStart, inBlock-count), false)
			m.focusBody = true
			return
		}
		m.draft.document.setBlockText(block, text[:inBlock]+"    "+text[inBlock:])
		m.draft.document.moveTo(m.draft.blockStart(block)+inBlock+4, false)
		m.focusBody = true
	})
}
