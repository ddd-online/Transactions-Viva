// Package notedoc turns one note into the one document model every export
// format reads: Markdown, PDF and DOCX differ in how they write that model, not
// in how they read the note's blocks, marks or list numbers.
package notedoc

import (
	"sort"

	"transactions/internal/domain"
)

// Document is a note ready to export. Title is the display title (an empty
// note title becomes 未命名笔记), Blocks are in document order, and the
// timestamps are the note node's own creation and update times for formats
// that carry document properties.
type Document struct {
	Title     string
	Blocks    []Block
	CreatedAt int64
	UpdatedAt int64
}

// Block is one exported note block with its presentation already normalized:
// heading levels and list depths are clamped, ordered items carry the number
// derived by domain.NoteListNumbers, image scales are clamped, and every text
// block's marks are split into styled runs.
type Block struct {
	Kind        string
	Level       int
	Depth       int
	Number      int
	Language    string
	Text        string
	Runs        []Run
	Image       string
	ImageWidth  int
	ImageHeight int
	ImageScale  float64
}

// Run is a stretch of text with one combination of inline marks. Link says a
// link mark covered the stretch; Target may be empty because a note can mark
// a link before filling in its address.
type Run struct {
	Text   string
	Bold   bool
	Strike bool
	Link   bool
	Target string
}

// Build is the one reading of a note's blocks for all three export formats.
func Build(note domain.Note) Document {
	doc := Document{
		Title:     domain.NoteDisplayTitle(note.Node.Title),
		CreatedAt: note.Node.CreatedAt,
		UpdatedAt: note.Node.UpdatedAt,
	}
	numbers := domain.NoteListNumbers(note.Blocks)
	for index, raw := range note.Blocks {
		block := Block{
			Kind:        raw.Kind,
			Level:       raw.Level,
			Depth:       raw.Depth,
			Number:      numbers[index],
			Language:    raw.Language,
			Text:        raw.Text,
			Image:       raw.ImagePath,
			ImageWidth:  raw.ImageWidth,
			ImageHeight: raw.ImageHeight,
			ImageScale:  domain.NoteImageScale(raw.ImageScale),
		}
		switch raw.Kind {
		case domain.NoteBlockHeading:
			block.Level = domain.NoteHeadingLevel(raw.Level)
			block.Runs = buildRuns(raw.Text, raw.Marks)
		case domain.NoteBlockText, domain.NoteBlockBullet, domain.NoteBlockOrdered:
			block.Runs = buildRuns(raw.Text, raw.Marks)
			if raw.Kind != domain.NoteBlockText {
				block.Depth = domain.NoteListDepth(raw.Depth)
			}
		case domain.NoteBlockCode:
			block.Language = domain.NoteLanguage(raw.Language)
		case domain.NoteBlockImage, domain.NoteBlockDivider:
		default:
			// A block kind this version does not know is still user text; keep
			// its words as a paragraph instead of dropping the note's content.
			block.Kind = domain.NoteBlockText
			block.Runs = buildRuns(raw.Text, raw.Marks)
		}
		doc.Blocks = append(doc.Blocks, block)
	}
	return doc
}

// buildRuns splits a text block at every mark boundary. Normalization happens
// here through the same domain entry point the store and editor use, so a
// hand-edited or older workspace cannot make an export disagree with the
// editor about what is bold, struck or linked.
func buildRuns(text string, marks []domain.NoteMark) []Run {
	if text == "" {
		return nil
	}
	marks = domain.NoteMarks(text, marks)
	if len(marks) == 0 {
		return []Run{{Text: text}}
	}
	bounds := make([]int, 0, 2+2*len(marks))
	bounds = append(bounds, 0, len(text))
	for _, mark := range marks {
		bounds = append(bounds, mark.Start, mark.End)
	}
	sort.Ints(bounds)
	unique := bounds[:0]
	for _, at := range bounds {
		if len(unique) == 0 || unique[len(unique)-1] != at {
			unique = append(unique, at)
		}
	}
	runs := make([]Run, 0, len(unique)-1)
	for index := 0; index+1 < len(unique); index++ {
		start, end := unique[index], unique[index+1]
		if start == end {
			continue
		}
		run := Run{Text: text[start:end]}
		for _, mark := range marks {
			if mark.Start > start || mark.End < end {
				continue
			}
			switch mark.Kind {
			case domain.MarkBold:
				run.Bold = true
			case domain.MarkStrike:
				run.Strike = true
			case domain.MarkLink:
				run.Link = true
				run.Target = mark.Target
			}
		}
		if len(runs) > 0 && sameRun(runs[len(runs)-1], run) {
			runs[len(runs)-1].Text += run.Text
			continue
		}
		runs = append(runs, run)
	}
	return runs
}

func sameRun(a, b Run) bool {
	return a.Bold == b.Bold && a.Strike == b.Strike && a.Link == b.Link && a.Target == b.Target
}

// IsList reports whether a block is a list item.
func IsList(kind string) bool {
	return kind == domain.NoteBlockBullet || kind == domain.NoteBlockOrdered
}
