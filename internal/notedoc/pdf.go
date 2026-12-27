package notedoc

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/go-pdf/fpdf"

	"transactions/internal/domain"
)

const (
	pdfPageWidth  = 210.0
	pdfPageHeight = 297.0
	pdfMargin     = 20.0
	pdfMMPerPoint = 25.4 / 72.0

	pdfBodySize  = 10.5
	pdfTitleSize = 22.0
	pdfCodeSize  = 9.0
)

type pdfColor struct{ r, g, b int }

var (
	pdfInk       = pdfColor{17, 24, 39}
	pdfMuted     = pdfColor{107, 114, 128}
	pdfLink      = pdfColor{29, 78, 216}
	pdfCodeFill  = pdfColor{243, 244, 246}
	pdfCodeInk   = pdfColor{31, 41, 55}
	pdfRuleColor = pdfColor{209, 213, 219}
)

type pdfImage struct {
	name          string
	kind          string
	width, height int
}

type pdfWriter struct {
	pdf    *fpdf.Fpdf
	fonts  pdfFontSet
	mono   string
	y      float64
	images map[string]pdfImage
}

func exportPDF(destination string, doc Document, images map[string][]byte) error {
	fonts, err := findPDFFonts()
	if err != nil {
		return fmt.Errorf("准备 PDF 字体失败：%w", err)
	}
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetAutoPageBreak(false, 0)
	pdf.SetMargins(pdfMargin, pdfMargin, pdfMargin)
	pdf.SetTitle(doc.Title, true)
	pdf.SetAuthor("Transactions", true)
	pdf.SetCreator("Transactions", true)
	if doc.CreatedAt > 0 {
		pdf.SetCreationDate(time.Unix(doc.CreatedAt, 0))
	}
	if doc.UpdatedAt > 0 {
		pdf.SetModificationDate(time.Unix(doc.UpdatedAt, 0))
	}
	pdf.AddUTF8Font("body", "", fonts.Regular)
	pdf.AddUTF8Font("body", "B", fonts.Bold)
	if pdf.Error() != nil {
		return fmt.Errorf("加载 PDF 字体失败：%w", pdf.Error())
	}
	mono := "body"
	if !sameFile(fonts.Mono, fonts.Regular) {
		pdf.AddUTF8Font("mono", "", fonts.Mono)
		if pdf.Error() != nil {
			return fmt.Errorf("加载 PDF 等宽字体失败：%w", pdf.Error())
		}
		mono = "mono"
	}
	w := &pdfWriter{
		pdf: pdf, fonts: fonts, mono: mono, y: pdfMargin,
		images: make(map[string]pdfImage),
	}
	if err := w.registerImages(doc, images); err != nil {
		return err
	}
	pdf.AddPage()
	w.writeText([]Run{{Text: doc.Title, Bold: true}}, pdfTitleSize, pdfInk)
	w.space(4)

	for _, block := range doc.Blocks {
		switch block.Kind {
		case domain.NoteBlockHeading:
			size := headingSize(block.Level)
			w.space(headingBefore(block.Level))
			w.writeText(forceBold(block.Runs), size, pdfInk)
			w.space(headingAfter(block.Level))
		case domain.NoteBlockText:
			w.writeText(block.Runs, pdfBodySize, pdfInk)
			w.space(2.5)
		case domain.NoteBlockBullet, domain.NoteBlockOrdered:
			w.writeListItem(block)
		case domain.NoteBlockCode:
			w.writeCodeBlock(block.Text)
		case domain.NoteBlockDivider:
			w.writeDivider()
		case domain.NoteBlockImage:
			w.writeImage(block)
		}
	}
	if err := pdf.Error(); err != nil {
		return fmt.Errorf("生成 PDF 失败：%w", err)
	}
	if err := pdf.OutputFileAndClose(destination); err != nil {
		return fmt.Errorf("写入 PDF 失败：%w", err)
	}
	return nil
}

func headingSize(level int) float64 {
	switch level {
	case 1:
		return 18
	case 2:
		return 16
	case 3:
		return 14
	case 4:
		return 12
	default:
		return 11
	}
}

func headingBefore(level int) float64 {
	switch level {
	case 1:
		return 5
	case 2:
		return 4
	case 3:
		return 3.5
	default:
		return 3
	}
}

func headingAfter(level int) float64 {
	switch level {
	case 1:
		return 3
	case 2:
		return 2.5
	case 3:
		return 2
	default:
		return 2
	}
}

func forceBold(runs []Run) []Run {
	out := make([]Run, len(runs))
	copy(out, runs)
	for index := range out {
		out[index].Bold = true
	}
	return out
}

func (w *pdfWriter) registerImages(doc Document, images map[string][]byte) error {
	index := 0
	for _, block := range doc.Blocks {
		if block.Kind != domain.NoteBlockImage {
			continue
		}
		if _, done := w.images[block.Image]; done {
			continue
		}
		raw := images[block.Image]
		prepared, err := prepareImage(raw)
		if err != nil {
			return fmt.Errorf("准备 PDF 图片 %s 失败：%w", block.Image, err)
		}
		name := fmt.Sprintf("note-image-%d", index)
		index++
		w.pdf.RegisterImageOptionsReader(name, fpdf.ImageOptions{ImageType: strings.ToUpper(prepared.Extension)}, bytes.NewReader(prepared.Data))
		if err := w.pdf.Error(); err != nil {
			return fmt.Errorf("嵌入 PDF 图片 %s 失败：%w", block.Image, err)
		}
		w.images[block.Image] = pdfImage{
			name: name, kind: strings.ToUpper(prepared.Extension),
			width: prepared.Width, height: prepared.Height,
		}
	}
	return nil
}

func (w *pdfWriter) space(height float64) {
	w.y += height
}

func (w *pdfWriter) contentWidth() float64 {
	return pdfPageWidth - 2*pdfMargin
}

func (w *pdfWriter) lineHeight(size float64) float64 {
	return size * 1.45 * pdfMMPerPoint
}

func (w *pdfWriter) ensure(height float64) {
	if w.y+height <= pdfPageHeight-pdfMargin {
		return
	}
	w.pdf.AddPage()
	w.y = pdfMargin
}

func (w *pdfWriter) baseline(top, lineHeight, size float64) float64 {
	w.pdf.SetFont("body", "", size)
	desc := w.pdf.GetFontDesc("body", "")
	ascent := float64(desc.Ascent) / 1000 * size * pdfMMPerPoint
	descent := float64(desc.Descent) / 1000 * size * pdfMMPerPoint
	total := ascent - descent
	if total < lineHeight {
		top += (lineHeight - total) / 2
	}
	return top + ascent
}

func (w *pdfWriter) writeText(runs []Run, size float64, color pdfColor) {
	lineHeight := w.lineHeight(size)
	if len(runs) == 0 {
		w.ensure(lineHeight)
		w.y += lineHeight
		return
	}
	lines := w.layoutLines(runs, size, w.contentWidth())
	for _, line := range lines {
		w.ensure(lineHeight)
		w.drawLine(line, pdfMargin, w.y, lineHeight, size, color)
		w.y += lineHeight
	}
}

type inlineGlyph struct {
	r     rune
	run   Run
	width float64
}

type inlineUnit struct {
	glyphs    []inlineGlyph
	width     float64
	space     bool
	hardBreak bool
}

func (w *pdfWriter) measureRune(run Run, size float64, r rune) float64 {
	w.setFont(run, size)
	return w.pdf.GetStringWidth(string(r))
}

func (w *pdfWriter) styleFor(run Run) string {
	style := ""
	if run.Bold {
		style += "B"
	}
	if run.Strike {
		style += "S"
	}
	if run.Link {
		style += "U"
	}
	return style
}

func (w *pdfWriter) setFont(run Run, size float64) {
	w.pdf.SetFont("body", w.styleFor(run), size)
}

func (w *pdfWriter) layoutLines(runs []Run, size float64, width float64) [][]inlineGlyph {
	units := make([]inlineUnit, 0, len(runs))
	var word []inlineGlyph
	wordWidth := 0.0
	flushWord := func() {
		if len(word) == 0 {
			return
		}
		units = append(units, inlineUnit{glyphs: word, width: wordWidth})
		word, wordWidth = nil, 0
	}
	for _, run := range runs {
		for _, r := range run.Text {
			if r == '\r' {
				continue
			}
			glyph := inlineGlyph{r: r, run: run, width: w.measureRune(run, size, r)}
			switch {
			case r == '\n':
				flushWord()
				units = append(units, inlineUnit{hardBreak: true})
			case unicode.IsSpace(r):
				flushWord()
				units = append(units, inlineUnit{glyphs: []inlineGlyph{glyph}, width: glyph.width, space: true})
			case breakableRune(r):
				flushWord()
				units = append(units, inlineUnit{glyphs: []inlineGlyph{glyph}, width: glyph.width})
			default:
				word = append(word, glyph)
				wordWidth += glyph.width
			}
		}
	}
	flushWord()

	var lines [][]inlineGlyph
	var line []inlineGlyph
	lineWidth := 0.0
	for index := 0; index < len(units); {
		unit := units[index]
		if unit.hardBreak {
			lines = append(lines, trimRightGlyphs(line))
			line, lineWidth = nil, 0
			index++
			continue
		}
		if unit.space {
			if len(line) > 0 {
				line = append(line, unit.glyphs...)
				lineWidth += unit.width
			}
			index++
			continue
		}
		if lineWidth > 0 && lineWidth+unit.width > width {
			lines = append(lines, trimRightGlyphs(line))
			line, lineWidth = nil, 0
			continue
		}
		if len(line) == 0 && unit.width > width {
			for _, glyph := range unit.glyphs {
				if lineWidth > 0 && lineWidth+glyph.width > width {
					lines = append(lines, trimRightGlyphs(line))
					line, lineWidth = nil, 0
				}
				line = append(line, glyph)
				lineWidth += glyph.width
			}
			index++
			continue
		}
		line = append(line, unit.glyphs...)
		lineWidth += unit.width
		index++
	}
	if len(line) > 0 {
		lines = append(lines, trimRightGlyphs(line))
	}
	if len(lines) == 0 {
		lines = append(lines, nil)
	}
	return lines
}

func trimRightGlyphs(glyphs []inlineGlyph) []inlineGlyph {
	for len(glyphs) > 0 && unicode.IsSpace(glyphs[len(glyphs)-1].r) {
		glyphs = glyphs[:len(glyphs)-1]
	}
	return glyphs
}

func breakableRune(r rune) bool {
	if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Bopomofo) {
		return true
	}
	// Chinese punctuation, full-width punctuation and emoji-like symbols are
	// one visual unit each; Latin words, including their ASCII punctuation,
	// stay together.
	return r >= 0x2000 && r != '\u00a0'
}

func (w *pdfWriter) drawLine(glyphs []inlineGlyph, x, top, lineHeight, size float64, color pdfColor) {
	if len(glyphs) == 0 {
		return
	}
	baseline := w.baseline(top, lineHeight, size)
	for start := 0; start < len(glyphs); {
		end := start + 1
		for end < len(glyphs) && sameGlyphStyle(glyphs[start].run, glyphs[end].run) {
			end++
		}
		var text strings.Builder
		for _, glyph := range glyphs[start:end] {
			text.WriteRune(glyph.r)
		}
		run := glyphs[start].run
		w.drawSegment(text.String(), run, size, color, x, baseline, top, lineHeight, false)
		x += w.pdf.GetStringWidth(text.String())
		start = end
	}
}

func sameGlyphStyle(a, b Run) bool {
	return a.Bold == b.Bold && a.Strike == b.Strike && a.Link == b.Link && a.Target == b.Target
}

func (w *pdfWriter) drawSegment(text string, run Run, size float64, color pdfColor, x, baseline, top, lineHeight float64, mono bool) {
	family := "body"
	if mono {
		family = w.mono
	}
	w.pdf.SetFont(family, w.styleFor(run), size)
	if run.Link {
		w.pdf.SetTextColor(pdfLink.r, pdfLink.g, pdfLink.b)
		w.pdf.SetDrawColor(pdfLink.r, pdfLink.g, pdfLink.b)
	} else {
		w.pdf.SetTextColor(color.r, color.g, color.b)
		w.pdf.SetDrawColor(color.r, color.g, color.b)
	}
	if run.Bold && w.fonts.SyntheticBold {
		w.pdf.SetLineWidth(size * 0.012)
		w.pdf.SetTextRenderingMode(2)
	} else {
		w.pdf.SetTextRenderingMode(0)
	}
	w.pdf.Text(x, baseline, text)
	if run.Link && run.Target != "" {
		w.pdf.LinkString(x, top, w.pdf.GetStringWidth(text), lineHeight, run.Target)
	}
	if run.Bold && w.fonts.SyntheticBold {
		w.pdf.SetTextRenderingMode(0)
	}
}

func (w *pdfWriter) writeListItem(block Block) {
	lineHeight := w.lineHeight(pdfBodySize)
	w.ensure(lineHeight)
	indent := float64(block.Depth) * 5
	marker := "•"
	if block.Kind == domain.NoteBlockOrdered {
		number := block.Number
		if number < 1 {
			number = 1
		}
		marker = strconv.Itoa(number) + "."
	}
	w.drawPlain(marker, pdfMargin+indent, w.y, lineHeight, pdfBodySize, pdfMuted)
	textX := pdfMargin + indent + 6.0
	w.writeInlineAt(block.Runs, textX, pdfMargin+w.contentWidth()-textX, pdfBodySize, pdfInk)
	w.space(0.8)
}

func (w *pdfWriter) writeInlineAt(runs []Run, x, width, size float64, color pdfColor) {
	if len(runs) == 0 {
		lineHeight := w.lineHeight(size)
		w.ensure(lineHeight)
		w.y += lineHeight
		return
	}
	lines := w.layoutLines(runs, size, width)
	lineHeight := w.lineHeight(size)
	for _, line := range lines {
		w.ensure(lineHeight)
		w.drawLine(line, x, w.y, lineHeight, size, color)
		w.y += lineHeight
	}
}

func (w *pdfWriter) drawPlain(text string, x, top, lineHeight, size float64, color pdfColor) {
	baseline := w.baseline(top, lineHeight, size)
	w.pdf.SetFont("body", "", size)
	w.pdf.SetTextColor(color.r, color.g, color.b)
	w.pdf.SetTextRenderingMode(0)
	w.pdf.Text(x, baseline, text)
}

func (w *pdfWriter) writeCodeBlock(code string) {
	w.space(1.5)
	lineHeight := w.lineHeight(pdfCodeSize)
	x := pdfMargin + 2.5
	width := w.contentWidth() - 5.0
	text := strings.ReplaceAll(code, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "\t", "    ")
	sourceLines := strings.Split(text, "\n")
	if code == "" {
		sourceLines = []string{""}
	}
	for _, source := range sourceLines {
		for _, line := range w.wrapCodeLine(source, pdfCodeSize, width) {
			w.ensure(lineHeight)
			w.pdf.SetFillColor(pdfCodeFill.r, pdfCodeFill.g, pdfCodeFill.b)
			w.pdf.Rect(pdfMargin, w.y, w.contentWidth(), lineHeight, "F")
			w.drawCodeLine(line, x, w.y, lineHeight, pdfCodeSize)
			w.y += lineHeight
		}
	}
	w.space(1.5)
}

func (w *pdfWriter) wrapCodeLine(line string, size, width float64) []string {
	if line == "" {
		return []string{""}
	}
	var lines []string
	var current strings.Builder
	currentWidth := 0.0
	for _, r := range line {
		family := w.mono
		if r >= 0x2E80 {
			family = "body"
		}
		w.pdf.SetFont(family, "", size)
		runeWidth := w.pdf.GetStringWidth(string(r))
		if currentWidth+runeWidth > width && current.Len() > 0 {
			lines = append(lines, current.String())
			current.Reset()
			currentWidth = 0
		}
		current.WriteRune(r)
		currentWidth += runeWidth
	}
	if current.Len() > 0 || len(lines) == 0 {
		lines = append(lines, current.String())
	}
	return lines
}

func (w *pdfWriter) drawCodeLine(line string, x, top, lineHeight, size float64) {
	baseline := w.baseline(top, lineHeight, size)
	w.pdf.SetFont(w.mono, "", size)
	w.pdf.SetTextColor(pdfCodeInk.r, pdfCodeInk.g, pdfCodeInk.b)
	w.pdf.SetTextRenderingMode(0)
	cursor := x
	var segment strings.Builder
	segmentFamily := w.mono
	flush := func() {
		if segment.Len() == 0 {
			return
		}
		w.pdf.SetFont(segmentFamily, "", size)
		text := segment.String()
		w.pdf.Text(cursor, baseline, text)
		advance := w.pdf.GetStringWidth(text)
		cursor += advance
		segment.Reset()
	}
	for _, r := range line {
		family := w.mono
		if r >= 0x2E80 {
			family = "body"
		}
		if family != segmentFamily && segment.Len() > 0 {
			flush()
		}
		segmentFamily = family
		segment.WriteRune(r)
	}
	flush()
}

func (w *pdfWriter) writeDivider() {
	w.space(3)
	w.ensure(0.5)
	w.pdf.SetDrawColor(pdfRuleColor.r, pdfRuleColor.g, pdfRuleColor.b)
	w.pdf.SetLineWidth(0.2)
	w.pdf.Line(pdfMargin, w.y, pdfMargin+w.contentWidth(), w.y)
	w.space(3)
}

func (w *pdfWriter) writeImage(block Block) {
	image, ok := w.images[block.Image]
	if !ok {
		return
	}
	scale := block.ImageScale
	if scale <= 0 {
		scale = domain.NoteImageDefaultScale
	}
	width := w.contentWidth() * scale
	if width > w.contentWidth() {
		width = w.contentWidth()
	}
	imageWidth, imageHeight := image.width, image.height
	if imageWidth <= 0 || imageHeight <= 0 {
		imageWidth, imageHeight = block.ImageWidth, block.ImageHeight
	}
	height := width
	if imageWidth > 0 && imageHeight > 0 {
		height = width * float64(imageHeight) / float64(imageWidth)
	}
	maxHeight := pdfPageHeight - 2*pdfMargin
	if height > maxHeight {
		width = width * maxHeight / height
		height = maxHeight
	}
	w.space(1.5)
	w.ensure(height)
	options := fpdf.ImageOptions{ImageType: image.kind}
	w.pdf.ImageOptions(image.name, pdfMargin, w.y, width, height, false, options, 0, "")
	if w.pdf.Error() != nil {
		return
	}
	w.y += height
	w.space(3)
}
