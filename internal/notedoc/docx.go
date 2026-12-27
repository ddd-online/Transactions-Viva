package notedoc

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"transactions/internal/domain"
)

const (
	docxPageWidth  = 11906 // A4, twips
	docxPageHeight = 16838
	docxMargin     = 1134 // 20 mm
	docxContent    = docxPageWidth - 2*docxMargin
	docxEMUPerInch = 914400
	docxTwipsPerI  = 1440
)

type docxRelationship struct {
	id       string
	kind     string
	target   string
	external bool
}

type docxMedia struct {
	name      string
	extension string
	relID     string
	data      []byte
	width     int
	height    int
}

type docxOrderedNumber struct {
	level int
	start int
}

type docxWriter struct {
	doc           Document
	body          strings.Builder
	relationships []docxRelationship
	nextRel       int
	media         map[string]*docxMedia
	mediaOrder    []*docxMedia
	hyperlinks    map[string]string
	orderedNums   []docxOrderedNumber // numId 2+index
	nextDrawing   int
}

func exportDOCX(destination string, doc Document, images map[string][]byte) error {
	w := &docxWriter{
		doc: doc, media: make(map[string]*docxMedia),
		hyperlinks: make(map[string]string),
	}
	w.addRelationship("http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles", "styles.xml", false)
	w.addRelationship("http://schemas.openxmlformats.org/officeDocument/2006/relationships/numbering", "numbering.xml", false)
	w.addRelationship("http://schemas.openxmlformats.org/officeDocument/2006/relationships/settings", "settings.xml", false)
	for _, block := range doc.Blocks {
		if block.Kind != domain.NoteBlockImage {
			continue
		}
		if _, done := w.media[block.Image]; done {
			continue
		}
		prepared, err := prepareImage(images[block.Image])
		if err != nil {
			return fmt.Errorf("准备 DOCX 图片 %s 失败：%w", block.Image, err)
		}
		media := &docxMedia{
			name:      fmt.Sprintf("image%d.%s", len(w.mediaOrder)+1, prepared.Extension),
			extension: prepared.Extension,
			data:      prepared.Data,
			width:     prepared.Width,
			height:    prepared.Height,
		}
		media.relID = w.addRelationship("http://schemas.openxmlformats.org/officeDocument/2006/relationships/image", "media/"+media.name, false)
		w.media[block.Image] = media
		w.mediaOrder = append(w.mediaOrder, media)
	}
	w.buildBody()
	document := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><w:body>` + w.body.String() + `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1134" w:right="1134" w:bottom="1134" w:left="1134" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr></w:body></w:document>`
	var zipBuffer bytes.Buffer
	archive := zip.NewWriter(&zipBuffer)
	files := []struct {
		name string
		data []byte
	}{
		{"[Content_Types].xml", []byte(docxContentTypes())},
		{"_rels/.rels", []byte(docxRootRels())},
		{"word/document.xml", []byte(document)},
		{"word/_rels/document.xml.rels", []byte(w.relationshipsXML())},
		{"word/styles.xml", []byte(docxStyles())},
		{"word/numbering.xml", []byte(w.numberingXML())},
		{"word/settings.xml", []byte(docxSettings())},
		{"docProps/core.xml", []byte(docxCore(w.doc))},
		{"docProps/app.xml", []byte(docxApp())},
	}
	for _, media := range w.mediaOrder {
		files = append(files, struct {
			name string
			data []byte
		}{"word/media/" + media.name, media.data})
	}
	for _, file := range files {
		entry, err := archive.Create(file.name)
		if err != nil {
			return fmt.Errorf("创建 DOCX 包失败：%w", err)
		}
		if _, err := entry.Write(file.data); err != nil {
			return fmt.Errorf("写入 DOCX 包失败：%w", err)
		}
	}
	if err := archive.Close(); err != nil {
		return fmt.Errorf("完成 DOCX 包失败：%w", err)
	}
	if err := os.WriteFile(destination, zipBuffer.Bytes(), 0o644); err != nil {
		return fmt.Errorf("写入 DOCX 失败：%w", err)
	}
	return nil
}

func (w *docxWriter) addRelationship(kind, target string, external bool) string {
	w.nextRel++
	id := fmt.Sprintf("rId%d", w.nextRel)
	w.relationships = append(w.relationships, docxRelationship{id: id, kind: kind, target: target, external: external})
	return id
}

func (w *docxWriter) relationshipsXML() string {
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for _, relation := range w.relationships {
		out.WriteString(`<Relationship Id="`)
		out.WriteString(relation.id)
		out.WriteString(`" Type="`)
		out.WriteString(relation.kind)
		out.WriteString(`" Target="`)
		out.WriteString(xmlEscape(relation.target))
		out.WriteString(`"`)
		if relation.external {
			out.WriteString(` TargetMode="External"`)
		}
		out.WriteString(`/>`)
	}
	out.WriteString(`</Relationships>`)
	return out.String()
}

func (w *docxWriter) hyperlink(target string) string {
	if target == "" {
		return ""
	}
	if id, ok := w.hyperlinks[target]; ok {
		return id
	}
	id := w.addRelationship("http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink", target, true)
	w.hyperlinks[target] = id
	return id
}

func (w *docxWriter) buildBody() {
	w.paragraph("Title", "", w.runs([]Run{{Text: w.doc.Title}}))
	for _, block := range w.doc.Blocks {
		switch block.Kind {
		case domain.NoteBlockHeading:
			style := fmt.Sprintf("Heading%d", block.Level)
			w.paragraph(style, "", w.runs(block.Runs))
		case domain.NoteBlockText:
			w.paragraph("", "", w.runs(block.Runs))
		case domain.NoteBlockBullet, domain.NoteBlockOrdered:
			numID := 1
			if block.Kind == domain.NoteBlockOrdered {
				numID = len(w.orderedNums) + 2
				number := block.Number
				if number < 1 {
					number = 1
				}
				// Each ordered item gets its own numbering instance with an
				// explicit start, so the numbers shown are exactly the numbers
				// the editor shows even when a bullet or a nested item resets
				// a run in the middle of a list.
				w.orderedNums = append(w.orderedNums, docxOrderedNumber{level: block.Depth, start: number})
			}
			extra := fmt.Sprintf(`<w:numPr><w:ilvl w:val="%d"/><w:numId w:val="%d"/></w:numPr>`, block.Depth, numID)
			w.paragraph("", extra, w.runs(block.Runs))
		case domain.NoteBlockCode:
			codeText := strings.ReplaceAll(block.Text, "\r\n", "\n")
			codeText = strings.ReplaceAll(codeText, "\r", "\n")
			codeText = strings.ReplaceAll(codeText, "\t", "    ")
			code := Run{Text: codeText}
			w.paragraph("CodeBlock", "", w.runs([]Run{code}))
		case domain.NoteBlockDivider:
			w.paragraph("", `<w:pBdr><w:bottom w:val="single" w:sz="6" w:space="1" w:color="D1D5DB"/></w:pBdr>`, "")
		case domain.NoteBlockImage:
			w.imageParagraph(block)
		}
	}
}

func (w *docxWriter) paragraph(style, extra, runs string) {
	w.body.WriteString("<w:p><w:pPr>")
	if style != "" {
		w.body.WriteString(`<w:pStyle w:val="` + style + `"/>`)
	}
	w.body.WriteString(extra)
	w.body.WriteString("</w:pPr>")
	w.body.WriteString(runs)
	w.body.WriteString("</w:p>")
}

func (w *docxWriter) runs(runs []Run) string {
	var out strings.Builder
	for _, run := range runs {
		if run.Text == "" {
			continue
		}
		if run.Link && run.Target != "" {
			out.WriteString(`<w:hyperlink r:id="`)
			out.WriteString(w.hyperlink(run.Target))
			out.WriteString(`" w:history="1">`)
			w.run(&out, run)
			out.WriteString(`</w:hyperlink>`)
			continue
		}
		w.run(&out, run)
	}
	return out.String()
}

func (w *docxWriter) run(out *strings.Builder, run Run) {
	out.WriteString("<w:r><w:rPr>")
	if run.Bold {
		out.WriteString("<w:b/>")
	}
	if run.Strike {
		out.WriteString("<w:strike/>")
	}
	if run.Link {
		out.WriteString(`<w:color w:val="0563C1"/><w:u w:val="single"/>`)
	}
	out.WriteString("</w:rPr>")
	parts := strings.Split(run.Text, "\n")
	for index, part := range parts {
		if index > 0 {
			out.WriteString("<w:br/>")
		}
		if part == "" {
			continue
		}
		out.WriteString(`<w:t xml:space="preserve">`)
		out.WriteString(xmlEscape(part))
		out.WriteString("</w:t>")
	}
	out.WriteString("</w:r>")
}

func (w *docxWriter) imageParagraph(block Block) {
	media, ok := w.media[block.Image]
	if !ok {
		return
	}
	scale := block.ImageScale
	if scale <= 0 {
		scale = domain.NoteImageDefaultScale
	}
	width := float64(docxContent) / docxTwipsPerI * docxEMUPerInch * scale
	contentHeight := float64(docxPageHeight-2*docxMargin) / docxTwipsPerI * docxEMUPerInch
	height := width
	if media.width > 0 && media.height > 0 {
		height = width * float64(media.height) / float64(media.width)
	} else if block.ImageWidth > 0 && block.ImageHeight > 0 {
		height = width * float64(block.ImageHeight) / float64(block.ImageWidth)
	}
	if height > contentHeight {
		width *= contentHeight / height
		height = contentHeight
	}
	cx := int(math.Round(width))
	cy := int(math.Round(height))
	w.nextDrawing++
	w.body.WriteString(`<w:p><w:pPr><w:spacing w:before="80" w:after="160"/></w:pPr><w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="`)
	w.body.WriteString(strconv.Itoa(cx))
	w.body.WriteString(`" cy="`)
	w.body.WriteString(strconv.Itoa(cy))
	w.body.WriteString(`"/><wp:docPr id="`)
	w.body.WriteString(strconv.Itoa(w.nextDrawing))
	w.body.WriteString(`" name="Picture `)
	w.body.WriteString(strconv.Itoa(w.nextDrawing))
	w.body.WriteString(`"/><wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic><pic:nvPicPr><pic:cNvPr id="`)
	w.body.WriteString(strconv.Itoa(w.nextDrawing))
	w.body.WriteString(`" name="`)
	w.body.WriteString(xmlEscape(media.name))
	w.body.WriteString(`"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip r:embed="`)
	w.body.WriteString(media.relID)
	w.body.WriteString(`"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill><pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="`)
	w.body.WriteString(strconv.Itoa(cx))
	w.body.WriteString(`" cy="`)
	w.body.WriteString(strconv.Itoa(cy))
	w.body.WriteString(`"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`)
}

func xmlEscape(value string) string {
	var out bytes.Buffer
	_ = xml.EscapeText(&out, []byte(value))
	return out.String()
}

func (w *docxWriter) numberingXML() string {
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">`)
	out.WriteString(`<w:abstractNum w:abstractNumId="0"><w:multiLevelType w:val="hybridMultilevel"/>`)
	for level := 0; level < 3; level++ {
		out.WriteString(fmt.Sprintf(`<w:lvl w:ilvl="%d"><w:start w:val="1"/><w:numFmt w:val="bullet"/><w:lvlText w:val="•"/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="%d" w:hanging="360"/></w:pPr><w:rPr><w:rFonts w:ascii="Microsoft YaHei" w:hAnsi="Microsoft YaHei" w:eastAsia="Microsoft YaHei"/></w:rPr></w:lvl>`, level, 720*(level+1)))
	}
	out.WriteString(`</w:abstractNum><w:abstractNum w:abstractNumId="1"><w:multiLevelType w:val="hybridMultilevel"/>`)
	for level := 0; level < 3; level++ {
		out.WriteString(fmt.Sprintf(`<w:lvl w:ilvl="%d"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%%%d."/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="%d" w:hanging="360"/></w:pPr></w:lvl>`, level, level+1, 720*(level+1)))
	}
	out.WriteString(`</w:abstractNum><w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>`)
	for index, number := range w.orderedNums {
		out.WriteString(fmt.Sprintf(`<w:num w:numId="%d"><w:abstractNumId w:val="1"/><w:lvlOverride w:ilvl="%d"><w:startOverride w:val="%d"/></w:lvlOverride></w:num>`, index+2, number.level, number.start))
	}
	out.WriteString(`</w:numbering>`)
	return out.String()
}

func docxContentTypes() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/><Default Extension="jpg" ContentType="image/jpeg"/><Default Extension="jpeg" ContentType="image/jpeg"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/><Override PartName="/word/numbering.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"/><Override PartName="/word/settings.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml"/><Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/><Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/></Types>`
}

func docxRootRels() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/><Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/></Relationships>`
}

func docxStyles() string {
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:eastAsia="Microsoft YaHei" w:cs="Calibri"/><w:sz w:val="21"/><w:szCs w:val="21"/><w:lang w:val="en-US" w:eastAsia="zh-CN"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:after="140" w:line="300" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>`)
	out.WriteString(`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>`)
	out.WriteString(`<w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:spacing w:before="0" w:after="240"/></w:pPr><w:rPr><w:b/><w:sz w:val="44"/><w:szCs w:val="44"/></w:rPr></w:style>`)
	for level := 1; level <= 5; level++ {
		size := []int{36, 32, 28, 24, 22}[level-1]
		before := []int{280, 220, 200, 160, 160}[level-1]
		after := []int{160, 140, 120, 120, 120}[level-1]
		out.WriteString(fmt.Sprintf(`<w:style w:type="paragraph" w:styleId="Heading%d"><w:name w:val="heading %d"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="%d" w:after="%d"/></w:pPr><w:rPr><w:b/><w:sz w:val="%d"/><w:szCs w:val="%d"/><w:color w:val="111827"/></w:rPr></w:style>`, level, level, before, after, size, size))
	}
	out.WriteString(`<w:style w:type="paragraph" w:styleId="CodeBlock"><w:name w:val="Code Block"/><w:basedOn w:val="Normal"/><w:qFormat/><w:pPr><w:shd w:val="clear" w:color="auto" w:fill="F3F4F6"/><w:spacing w:before="80" w:after="160" w:line="240" w:lineRule="auto"/></w:pPr><w:rPr><w:rFonts w:ascii="Consolas" w:hAnsi="Consolas" w:eastAsia="Microsoft YaHei" w:cs="Consolas"/><w:sz w:val="18"/><w:szCs w:val="18"/><w:color w:val="1F2937"/></w:rPr></w:style>`)
	out.WriteString(`</w:styles>`)
	return out.String()
}

func docxSettings() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:settings xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:zoom w:percent="100"/><w:defaultTabStop w:val="420"/><w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="15"/></w:compat></w:settings>`
}

func docxCore(doc Document) string {
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:dcmitype="http://purl.org/dc/dcmitype/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><dc:title>`)
	out.WriteString(xmlEscape(doc.Title))
	out.WriteString(`</dc:title><dc:creator>Transactions</dc:creator><cp:lastModifiedBy>Transactions</cp:lastModifiedBy>`)
	if doc.CreatedAt > 0 {
		out.WriteString(`<dcterms:created xsi:type="dcterms:W3CDTF">`)
		out.WriteString(time.Unix(doc.CreatedAt, 0).UTC().Format(time.RFC3339))
		out.WriteString(`</dcterms:created>`)
	}
	if doc.UpdatedAt > 0 {
		out.WriteString(`<dcterms:modified xsi:type="dcterms:W3CDTF">`)
		out.WriteString(time.Unix(doc.UpdatedAt, 0).UTC().Format(time.RFC3339))
		out.WriteString(`</dcterms:modified>`)
	}
	out.WriteString(`</cp:coreProperties>`)
	return out.String()
}

func docxApp() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties" xmlns:vt="http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes"><Application>Transactions</Application></Properties>`
}
