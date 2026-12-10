package domain

import "testing"

func marks(list ...NoteMark) []NoteMark { return list }

func sameMarks(got, want []NoteMark) bool {
	if len(got) != len(want) {
		return false
	}
	for index := range got {
		if got[index] != want[index] {
			return false
		}
	}
	return true
}

// TestNoteMarks: a block's marks are ordered, kept inside the text, stripped of
// empty runs, and merged by the rule of their kind — a switch kind gains whatever
// meets it, an address kind gives way to the run before it. A kind the program does
// not know is dropped rather than stored or painted as something it is not.
func TestNoteMarks(t *testing.T) {
	text := "看这一段文字里的链接"
	// Byte offsets: 看 0-3, 这 3-6, 一 6-9, 段 9-12, 文 12-15, 字 15-18,
	// 里 18-21, 的 21-24, 链 24-27, 接 27-30.
	cases := []struct {
		name  string
		marks []NoteMark
		want  []NoteMark
	}{
		{
			name:  "one run kept",
			marks: marks(NoteMark{Kind: MarkBold, Start: 3, End: 12}),
			want:  marks(NoteMark{Kind: MarkBold, Start: 3, End: 12}),
		},
		{
			name:  "sorted by position",
			marks: marks(NoteMark{Kind: MarkBold, Start: 18, End: 24}, NoteMark{Kind: MarkBold, Start: 0, End: 6}),
			want:  marks(NoteMark{Kind: MarkBold, Start: 0, End: 6}, NoteMark{Kind: MarkBold, Start: 18, End: 24}),
		},
		{
			name:  "clamped to the text",
			marks: marks(NoteMark{Kind: MarkBold, Start: -4, End: 3}, NoteMark{Kind: MarkBold, Start: 27, End: 99}),
			want:  marks(NoteMark{Kind: MarkBold, Start: 0, End: 3}, NoteMark{Kind: MarkBold, Start: 27, End: 30}),
		},
		{
			name:  "empty and blank runs dropped",
			marks: marks(NoteMark{Kind: MarkBold, Start: 6, End: 6}, NoteMark{Kind: MarkBold, Start: 30, End: 30}),
			want:  nil,
		},
		{
			name:  "a run splitting a character has no bold",
			marks: marks(NoteMark{Kind: MarkBold, Start: 1, End: 4}),
			want:  nil,
		},
		{
			name:  "a run starting mid-character moves to the boundary",
			marks: marks(NoteMark{Kind: MarkBold, Start: 1, End: 6}),
			want:  marks(NoteMark{Kind: MarkBold, Start: 3, End: 6}),
		},
		{
			name:  "touching bold runs join",
			marks: marks(NoteMark{Kind: MarkBold, Start: 0, End: 6}, NoteMark{Kind: MarkBold, Start: 6, End: 9}),
			want:  marks(NoteMark{Kind: MarkBold, Start: 0, End: 9}),
		},
		{
			name:  "overlapping bold runs join",
			marks: marks(NoteMark{Kind: MarkBold, Start: 0, End: 12}, NoteMark{Kind: MarkBold, Start: 6, End: 18}),
			want:  marks(NoteMark{Kind: MarkBold, Start: 0, End: 18}),
		},
		{
			name: "an overlapping link gives way to the earlier one",
			marks: marks(NoteMark{Kind: MarkLink, Start: 3, End: 15, Target: "a"},
				NoteMark{Kind: MarkLink, Start: 9, End: 21, Target: "b"}),
			want: marks(NoteMark{Kind: MarkLink, Start: 3, End: 15, Target: "a"},
				NoteMark{Kind: MarkLink, Start: 15, End: 21, Target: "b"}),
		},
		{
			name: "a link inside another one is dropped",
			marks: marks(NoteMark{Kind: MarkLink, Start: 0, End: 21, Target: "a"},
				NoteMark{Kind: MarkLink, Start: 6, End: 12, Target: "b"}),
			want: marks(NoteMark{Kind: MarkLink, Start: 0, End: 21, Target: "a"}),
		},
		{
			name: "touching links with one address join",
			marks: marks(NoteMark{Kind: MarkLink, Start: 3, End: 12, Target: "https://a"},
				NoteMark{Kind: MarkLink, Start: 12, End: 18, Target: " https://a "}),
			want: marks(NoteMark{Kind: MarkLink, Start: 3, End: 18, Target: "https://a"}),
		},
		{
			name: "touching links with different addresses stay apart",
			marks: marks(NoteMark{Kind: MarkLink, Start: 3, End: 12, Target: "a"},
				NoteMark{Kind: MarkLink, Start: 12, End: 18, Target: "b"}),
			want: marks(NoteMark{Kind: MarkLink, Start: 3, End: 12, Target: "a"},
				NoteMark{Kind: MarkLink, Start: 12, End: 18, Target: "b"}),
		},
		{
			name: "a kind the program does not know is dropped",
			marks: marks(NoteMark{Kind: "italic", Start: 0, End: 9},
				NoteMark{Kind: MarkBold, Start: 0, End: 3}),
			want: marks(NoteMark{Kind: MarkBold, Start: 0, End: 3}),
		},
		{
			name:  "a switch kind never keeps an address",
			marks: marks(NoteMark{Kind: MarkBold, Start: 0, End: 3, Target: "https://a"}),
			want:  marks(NoteMark{Kind: MarkBold, Start: 0, End: 3}),
		},
	}
	for _, test := range cases {
		got := NoteMarks(text, test.marks)
		if !sameMarks(got, test.want) {
			t.Errorf("%s: %+v, want %+v", test.name, got, test.want)
		}
	}
	if got := NoteMarks("a b", marks(NoteMark{Kind: MarkBold, Start: 1, End: 2})); got != nil {
		t.Errorf("a blank run by itself has no bold: %+v", got)
	}
}

// TestNoteMarksKeepsKindsApart: the two kinds are one list but two rules — a bold
// run may sit inside a link, a link never sits inside another link, and an unknown
// kind is dropped rather than painted as something it is not.
func TestNoteMarksKeepsKindsApart(t *testing.T) {
	text := "看这一段文字里的链接"
	all := NoteMarks(text, []NoteMark{
		{Kind: MarkLink, Start: 3, End: 12, Target: "https://a"},
		{Kind: MarkBold, Start: 0, End: 9},
		{Kind: MarkLink, Start: 6, End: 21, Target: "https://b"},
		{Kind: "italic", Start: 0, End: 21},
	})
	if len(all) != 3 {
		t.Fatalf("marks = %+v, want bold, link and the trimmed second link", all)
	}
	if index, mark, ok := NoteMarkAt(all, MarkLink, 3); !ok || index != 1 || mark.Target != "https://a" {
		t.Fatalf("the link at 3 = %+v (%d), %v", mark, index, ok)
	}
	if _, mark, ok := NoteMarkAt(all, MarkLink, 12); !ok || mark.Target != "https://b" {
		t.Fatalf("12 is where the trimmed second link starts, got %+v, %v", mark, ok)
	}
	if _, mark, ok := NoteMarkAt(all, MarkLink, 21); ok {
		t.Fatalf("a link's end belongs to the text after it, got %+v", mark)
	}
	if index, mark, ok := NoteMarkBetween(all, MarkBold, 3, 6); !ok || index != 0 || mark.End != 9 {
		t.Fatalf("bold between 3..6 = %+v (%d), %v", mark, index, ok)
	}
	if !NoteMarkCovered(all, MarkBold, 0, 9) {
		t.Fatal("bold covers its own range")
	}
	if NoteMarkCovered(all, MarkBold, 6, 12) {
		t.Fatal("bold stops at 9")
	}
	if NoteMarkCovered(all, MarkBold, 0, 0) {
		t.Fatal("an empty selection is not covered")
	}
}

// TestToggleNoteMark: a switch kind gains the selection whole, loses it whole, and
// cutting a middle leaves the two ends behind; another kind on the same words is
// untouched, and a switch kind's address is never kept.
func TestToggleNoteMark(t *testing.T) {
	text := "看这一段文字里的链接"
	links := []NoteMark{{Kind: MarkLink, Start: 3, End: 12, Target: "https://a"}}

	bold := ToggleNoteMark(text, links, MarkBold, 3, 9)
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
	runs := ToggleNoteMark(text, links, MarkBold, 0, 21)
	cut := ToggleNoteMark(text, runs, MarkBold, 9, 12)
	var bolds []NoteMark
	for _, mark := range cut {
		if mark.Kind == MarkBold {
			bolds = append(bolds, mark)
		}
	}
	if len(bolds) != 2 || bolds[0].Start != 0 || bolds[0].End != 9 || bolds[1].Start != 12 || bolds[1].End != 21 {
		t.Fatalf("after cutting the middle = %+v", bolds)
	}

	// A link is not a switch: toggling it changes nothing.
	if got := ToggleNoteMark(text, links, MarkLink, 0, 3); !sameMarks(got, links) {
		t.Fatalf("toggling a link = %+v", got)
	}
	if got := ToggleNoteMark(text, nil, MarkBold, 0, 3); len(got) != 1 || got[0].Target != "" {
		t.Fatalf("a bold run kept an address: %+v", got)
	}
	// A blank selection has nothing to mark.
	if got := ToggleNoteMark("a b", nil, MarkBold, 1, 2); got != nil {
		t.Fatalf("a blank selection was marked: %+v", got)
	}
}

// TestSetNoteMark: a new mark takes the range it covers from its own kind only —
// the link it runs into gives up its text whole, the bold under both stays.
func TestSetNoteMark(t *testing.T) {
	text := "看这一段文字里的链接"
	all := []NoteMark{
		{Kind: MarkLink, Start: 3, End: 12, Target: "https://a"},
		{Kind: MarkBold, Start: 0, End: 21},
	}
	next := SetNoteMark(text, all, NoteMark{Kind: MarkLink, Start: 9, End: 15, Target: "https://b"})
	var links []NoteMark
	for _, mark := range next {
		if mark.Kind == MarkLink {
			links = append(links, mark)
		}
	}
	if len(links) != 1 || links[0].Start != 9 || links[0].End != 15 || links[0].Target != "https://b" {
		t.Fatalf("links after re-marking = %+v", links)
	}
	for _, mark := range next {
		if mark.Kind == MarkBold && mark.End != 21 {
			t.Fatalf("the bold run should be untouched: %+v", mark)
		}
	}

	// A kind the program does not know is not set.
	if got := SetNoteMark(text, all, NoteMark{Kind: "underline", Start: 0, End: 3}); !sameMarks(got, all) {
		t.Fatalf("an unknown kind was set: %+v", got)
	}
}

// TestRemoveNoteMark: one mark goes by its index and the rest stay where they are.
func TestRemoveNoteMark(t *testing.T) {
	all := []NoteMark{
		{Kind: MarkBold, Start: 0, End: 3},
		{Kind: MarkLink, Start: 3, End: 12, Target: "https://a"},
		{Kind: MarkBold, Start: 12, End: 21},
	}
	next := RemoveNoteMark(all, 1)
	if len(next) != 2 || next[0].Kind != MarkBold || next[1].Start != 12 {
		t.Fatalf("after removing the link = %+v", next)
	}
	if got := RemoveNoteMark(all, 9); !sameMarks(got, all) {
		t.Fatalf("an out-of-range index changed something: %+v", got)
	}
}

// TestNoteStrikeMarks: 删除线 is a switch kind like 加粗 — touching runs join, it sits
// beside another switch kind on the same words, and it toggles off whole while the
// other kind stays.
func TestNoteStrikeMarks(t *testing.T) {
	const text = "看这一段文字"
	runs := NoteMarks(text, []NoteMark{
		{Kind: MarkStrike, Start: 0, End: 6},
		{Kind: MarkStrike, Start: 6, End: 9},
	})
	if !sameMarks(runs, []NoteMark{{Kind: MarkStrike, Start: 0, End: 9}}) {
		t.Fatalf("touching strike runs = %+v, want one run", runs)
	}

	both := ToggleNoteMark(text, runs, MarkBold, 3, 9)
	if !sameMarks(both, []NoteMark{
		{Kind: MarkStrike, Start: 0, End: 9},
		{Kind: MarkBold, Start: 3, End: 9},
	}) {
		t.Fatalf("bold over a strike = %+v", both)
	}

	off := ToggleNoteMark(text, both, MarkStrike, 0, 9)
	if !sameMarks(off, []NoteMark{{Kind: MarkBold, Start: 3, End: 9}}) {
		t.Fatalf("strike off = %+v, want the bold run alone", off)
	}
}
