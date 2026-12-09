package domain

import (
	"testing"
)

// linksAsMarks and strongAsMarks take the old split representation to the unified
// one, as the swap will.
func linksAsMarks(links []NoteLink) []NoteMark {
	marks := make([]NoteMark, 0, len(links))
	for _, link := range links {
		marks = append(marks, NoteMark{Kind: MarkLink, Start: link.Start, End: link.End, Target: link.Target})
	}
	return marks
}

func strongAsMarks(spans []NoteSpan) []NoteMark {
	marks := make([]NoteMark, 0, len(spans))
	for _, span := range spans {
		marks = append(marks, NoteMark{Kind: MarkBold, Start: span.Start, End: span.End})
	}
	return marks
}

// TestNoteMarksAgreesWithTheOldRules is the swap guard: the unified normalization
// has to reproduce, for one kind at a time, exactly what the link and bold rules
// did — this test goes away with the two old functions.
func TestNoteMarksAgreesWithTheOldRules(t *testing.T) {
	text := "看这一段文字里的链接，加粗也要认"
	cases := []struct {
		name  string
		links [][]NoteLink
		spans [][]NoteSpan
	}{
		{name: "empty"},
		{name: "one", links: [][]NoteLink{{{Start: 3, End: 12, Target: "https://a"}}},
			spans: [][]NoteSpan{{{Start: 0, End: 6}}}},
		{name: "out of order", links: [][]NoteLink{{
			{Start: 18, End: 24, Target: "b"}, {Start: 0, End: 6, Target: "a"}}},
			spans: [][]NoteSpan{{{Start: 15, End: 21}, {Start: 0, End: 6}}}},
		{name: "clamped", links: [][]NoteLink{{{Start: -4, End: 3, Target: "a"}, {Start: 27, End: 99, Target: "b"}}},
			spans: [][]NoteSpan{{{Start: -6, End: 6}, {Start: 15, End: 99}}}},
		{name: "blank dropped", links: [][]NoteLink{{{Start: 6, End: 6, Target: "a"}}},
			spans: [][]NoteSpan{{{Start: 9, End: 9}}}},
		{name: "overlap", links: [][]NoteLink{{{Start: 3, End: 15, Target: "a"}, {Start: 9, End: 21, Target: "b"}}},
			spans: [][]NoteSpan{{{Start: 0, End: 12}, {Start: 6, End: 18}}}},
		{name: "contained", links: [][]NoteLink{{{Start: 0, End: 21, Target: "a"}, {Start: 6, End: 12, Target: "b"}}},
			spans: [][]NoteSpan{{{Start: 0, End: 9}, {Start: 3, End: 6}}}},
		{name: "touching same address", links: [][]NoteLink{{
			{Start: 3, End: 12, Target: "https://a"}, {Start: 12, End: 18, Target: " https://a "}}},
			spans: [][]NoteSpan{{{Start: 0, End: 6}, {Start: 6, End: 9}}}},
		{name: "touching other address", links: [][]NoteLink{{
			{Start: 3, End: 12, Target: "a"}, {Start: 12, End: 18, Target: "b"}}}},
		{name: "mid character", links: [][]NoteLink{{{Start: 1, End: 6, Target: "a"}}},
			spans: [][]NoteSpan{{{Start: 1, End: 4}}}},
	}
	for _, test := range cases {
		for _, links := range test.links {
			want := NoteLinks(text, links)
			got := filterKind(NoteMarks(text, linksAsMarks(links)), MarkLink)
			if len(got) != len(want) {
				t.Errorf("%s: links = %+v, want %+v", test.name, got, want)
				continue
			}
			for index := range got {
				if got[index].Kind != MarkLink || got[index].Start != want[index].Start ||
					got[index].End != want[index].End || got[index].Target != want[index].Target {
					t.Errorf("%s: link %d = %+v, want %+v", test.name, index, got[index], want[index])
				}
			}
		}
		for _, spans := range test.spans {
			want := NoteStrong(text, spans)
			got := filterKind(NoteMarks(text, strongAsMarks(spans)), MarkBold)
			if len(got) != len(want) {
				t.Errorf("%s: bold = %+v, want %+v", test.name, got, want)
				continue
			}
			for index := range got {
				if got[index].Kind != MarkBold || got[index].Start != want[index].Start || got[index].End != want[index].End {
					t.Errorf("%s: bold %d = %+v, want %+v", test.name, index, got[index], want[index])
				}
			}
		}
	}
}

// filterKind keeps one kind's marks, for comparing against the old rules.
func filterKind(marks []NoteMark, kind string) []NoteMark {
	kept := make([]NoteMark, 0, len(marks))
	for _, mark := range marks {
		if mark.Kind == kind {
			kept = append(kept, mark)
		}
	}
	return kept
}

// TestNoteMarksKeepsKindsApart: the two kinds are one list but two rules — a bold
// run may sit inside a link, a link never sits inside another link, and an unknown
// kind is dropped rather than painted as something it is not.
func TestNoteMarksKeepsKindsApart(t *testing.T) {
	text := "看这一段文字里的链接"
	marks := NoteMarks(text, []NoteMark{
		{Kind: MarkLink, Start: 3, End: 12, Target: "https://a"},
		{Kind: MarkBold, Start: 0, End: 9},
		{Kind: MarkLink, Start: 6, End: 21, Target: "https://b"},
		{Kind: "italic", Start: 0, End: 21},
	})
	if len(marks) != 3 {
		t.Fatalf("marks = %+v, want bold, link and the trimmed second link", marks)
	}
	if index, mark, ok := NoteMarkAt(marks, MarkLink, 3); !ok || index != 1 || mark.Target != "https://a" {
		t.Fatalf("the link at 3 = %+v (%d), %v", mark, index, ok)
	}
	if _, mark, ok := NoteMarkAt(marks, MarkLink, 12); !ok || mark.Target != "https://b" {
		t.Fatalf("12 is where the trimmed second link starts, got %+v, %v", mark, ok)
	}
	if _, mark, ok := NoteMarkAt(marks, MarkLink, 21); ok {
		t.Fatalf("a link's end belongs to the text after it, got %+v", mark)
	}
	if _, _, ok := NoteMarkAt(marks, "italic", 3); ok {
		t.Fatal("an unknown kind should be dropped")
	}
	if index, mark, ok := NoteMarkBetween(marks, MarkBold, 3, 6); !ok || index != 0 || mark.End != 9 {
		t.Fatalf("bold between 3..6 = %+v (%d), %v", mark, index, ok)
	}
	if !NoteMarkCovered(marks, MarkBold, 0, 9) {
		t.Fatal("bold covers its own range")
	}
	if NoteMarkCovered(marks, MarkBold, 6, 12) {
		t.Fatal("bold stops at 9")
	}
}

// TestToggleNoteMark: a switch kind gains the selection whole, loses it whole, and
// cutting a middle leaves the two ends behind; another kind on the same words is
// untouched, and a switch kind's address is never kept.
func TestToggleNoteMark(t *testing.T) {
	text := "看这一段文字里的链接"
	marks := []NoteMark{{Kind: MarkLink, Start: 3, End: 12, Target: "https://a"}}

	bold := ToggleNoteMark(text, marks, MarkBold, 3, 9)
	if len(bold) != 2 {
		t.Fatalf("after bolding = %+v", bold)
	}
	if _, mark, ok := NoteMarkAt(bold, MarkBold, 6); !ok || mark.End != 9 {
		t.Fatalf("the bold run = %+v, %v", mark, ok)
	}
	if _, mark, ok := NoteMarkAt(bold, MarkLink, 6); !ok || mark.Target != "https://a" {
		t.Fatalf("the link under the bold run = %+v, %v", mark, ok)
	}

	// The same press again takes it off.
	plain := ToggleNoteMark(text, bold, MarkBold, 3, 9)
	if len(plain) != 1 || plain[0].Kind != MarkLink {
		t.Fatalf("after the second press = %+v", plain)
	}

	// A longer run, then cut its middle: the ends survive as two runs.
	runs := ToggleNoteMark(text, marks, MarkBold, 0, 21)
	cut := ToggleNoteMark(text, runs, MarkBold, 9, 12)
	bolds := filterKind(cut, MarkBold)
	if len(bolds) != 2 || bolds[0].Start != 0 || bolds[0].End != 9 || bolds[1].Start != 12 || bolds[1].End != 21 {
		t.Fatalf("after cutting the middle = %+v", bolds)
	}

	// A link is not a switch: toggling it changes nothing.
	if got := ToggleNoteMark(text, marks, MarkLink, 0, 3); len(got) != 1 || got[0] != marks[0] {
		t.Fatalf("toggling a link = %+v", got)
	}
	// A switch kind never carries an address.
	if got := ToggleNoteMark(text, nil, MarkBold, 0, 3); got[0].Target != "" {
		t.Fatalf("a bold run kept an address: %+v", got)
	}
}

// TestSetNoteMark: a new mark takes the range it covers from its own kind only —
// the link it runs into gives up its text whole, the bold under both stays.
func TestSetNoteMark(t *testing.T) {
	text := "看这一段文字里的链接"
	marks := []NoteMark{
		{Kind: MarkLink, Start: 3, End: 12, Target: "https://a"},
		{Kind: MarkBold, Start: 0, End: 21},
	}
	next := SetNoteMark(text, marks, NoteMark{Kind: MarkLink, Start: 9, End: 15, Target: "https://b"})
	links := filterKind(next, MarkLink)
	if len(links) != 1 || links[0].Start != 9 || links[0].End != 15 || links[0].Target != "https://b" {
		t.Fatalf("links after re-marking = %+v", links)
	}
	if bolds := filterKind(next, MarkBold); len(bolds) != 1 || bolds[0].End != 21 {
		t.Fatalf("the bold run should be untouched: %+v", bolds)
	}

	// A picture or a rule has no words to hold a mark: an unknown kind is ignored.
	if got := SetNoteMark(text, marks, NoteMark{Kind: "underline", Start: 0, End: 3}); len(got) != 2 {
		t.Fatalf("an unknown kind was set: %+v", got)
	}
}

// TestRemoveNoteMark: one mark goes by its index and the rest stay where they are.
func TestRemoveNoteMark(t *testing.T) {
	marks := []NoteMark{
		{Kind: MarkBold, Start: 0, End: 3},
		{Kind: MarkLink, Start: 3, End: 12, Target: "https://a"},
		{Kind: MarkBold, Start: 12, End: 21},
	}
	next := RemoveNoteMark(marks, 1)
	if len(next) != 2 || next[0].Kind != MarkBold || next[1].Start != 12 {
		t.Fatalf("after removing the link = %+v", next)
	}
	if got := RemoveNoteMark(marks, 9); len(got) != 3 {
		t.Fatalf("an out-of-range index changed something: %+v", got)
	}
}
