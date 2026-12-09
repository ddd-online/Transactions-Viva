package domain

import (
	"strings"
	"testing"
)

func TestNoteTitleAndDisplay(t *testing.T) {
	if got := NoteTitle("  周会记录  "); got != "周会记录" {
		t.Fatalf("NoteTitle = %q", got)
	}
	if got := NoteTitle("   "); got != "" {
		t.Fatalf("blank NoteTitle = %q", got)
	}
	long := NoteTitle(strings.Repeat("字", NoteTitleMaxRunes+10))
	if len([]rune(long)) != NoteTitleMaxRunes {
		t.Fatalf("long title has %d runes, want %d", len([]rune(long)), NoteTitleMaxRunes)
	}
	if NoteDisplayTitle("") != NoteDefaultTitle || NoteDisplayTitle("  ") != NoteDefaultTitle {
		t.Fatal("blank titles should show the default name")
	}
	if NoteDisplayTitle(" 周会 ") != "周会" {
		t.Fatal("display title should be trimmed")
	}
}

func TestNoteHeadingLevel(t *testing.T) {
	for given, want := range map[int]int{-2: 1, 0: 1, 1: 1, 3: 3, 5: 5, 9: 5} {
		if got := NoteHeadingLevel(given); got != want {
			t.Fatalf("NoteHeadingLevel(%d) = %d, want %d", given, got, want)
		}
	}
}

func TestNoteListDepth(t *testing.T) {
	for given, want := range map[int]int{-3: 0, 0: 0, 1: 1, 2: 2, 7: 2} {
		if got := NoteListDepth(given); got != want {
			t.Fatalf("NoteListDepth(%d) = %d, want %d", given, got, want)
		}
	}
}

// TestNoteListNumbers: an ordered item's number is its position in the run at
// its level. Prose, headings, rules and an unordered item at the same level end
// a run; code and pictures sit inside one without ending it; a new item restarts
// the numbering of everything nested under it.
func TestNoteListNumbers(t *testing.T) {
	list := func(kind string, depth int) NoteBlock { return NoteBlock{Kind: kind, Depth: depth} }
	ordered := func(depth int) NoteBlock { return list(NoteBlockOrdered, depth) }
	bullet := func(depth int) NoteBlock { return list(NoteBlockBullet, depth) }
	check := func(name string, blocks []NoteBlock, want []int) {
		t.Helper()
		got := NoteListNumbers(blocks)
		if len(got) != len(want) {
			t.Fatalf("%s: got %v, want %v", name, got, want)
		}
		for index := range want {
			if got[index] != want[index] {
				t.Fatalf("%s: got %v, want %v (block %d)", name, got, want, index)
			}
		}
	}
	check("run", []NoteBlock{ordered(0), ordered(0), ordered(0)}, []int{1, 2, 3})
	check("code and picture", []NoteBlock{
		ordered(0),
		{Kind: NoteBlockCode},
		{Kind: NoteBlockImage},
		ordered(0),
	}, []int{1, 0, 0, 2})
	check("prose breaks", []NoteBlock{ordered(0), {Kind: NoteBlockText}, ordered(0)}, []int{1, 0, 1})
	check("heading breaks", []NoteBlock{ordered(0), {Kind: NoteBlockHeading, Level: 2}, ordered(0)}, []int{1, 0, 1})
	check("rule breaks", []NoteBlock{ordered(0), {Kind: NoteBlockDivider}, ordered(0)}, []int{1, 0, 1})
	check("bullet at the same level breaks", []NoteBlock{ordered(0), bullet(0), ordered(0)}, []int{1, 0, 1})
	check("bullet below the run", []NoteBlock{ordered(0), bullet(1), ordered(1), ordered(0)}, []int{1, 0, 1, 2})
	check("children restart under a new parent", []NoteBlock{
		ordered(0), ordered(1), ordered(1), ordered(0), ordered(1),
	}, []int{1, 1, 2, 2, 1})
	check("deeper list after a bullet", []NoteBlock{
		ordered(0), ordered(1), bullet(1), ordered(1),
	}, []int{1, 1, 0, 1})
	check("bullets carry no numbers", []NoteBlock{bullet(0), bullet(0)}, []int{0, 0})
	check("depth is clamped", []NoteBlock{ordered(0), ordered(9), ordered(9)}, []int{1, 1, 2})
}

// TestNoteWordCount: 字数 is the count a person writing 中文 expects — one per Han
// character, one per run of Latin letters or digits, and nothing for the spaces and
// punctuation between them.
func TestNoteWordCount(t *testing.T) {
	cases := map[string]int{
		"":              0,
		"   ":           0,
		"，。！":           0,
		"你好世界":          4,
		"hello world":   2,
		"hello，world":   2,
		"第1章":           3,
		"a1b2":          1,
		"中文 English 混排": 5,
		"中abc文":         3,
		"2026年11月27日":   6,
		"😐":             0,
		"好😐坏":           2,
		"一句话，两个词。":      6,
	}
	for text, want := range cases {
		if got := NoteWordCount(text); got != want {
			t.Fatalf("NoteWordCount(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestNoteImageSize(t *testing.T) {
	// A small image keeps its pixel size at scale 1.
	if width, height := NoteImageSize(400, 300, 1, 720); width != 400 || height != 300 {
		t.Fatalf("natural size = %vx%v", width, height)
	}
	// Scaling up stops at the content width.
	if width, height := NoteImageSize(400, 300, 2, 720); width != 720 || height != 540 {
		t.Fatalf("capped size = %vx%v", width, height)
	}
	// A wide image shrinks to the content width at scale 1.
	if width, height := NoteImageSize(2000, 1000, 1, 720); width != 720 || height != 360 {
		t.Fatalf("shrunk size = %vx%v", width, height)
	}
	// A tall image narrower than the content keeps its width.
	if width, height := NoteImageSize(400, 2000, 1, 720); width != 400 || height != 2000 {
		t.Fatalf("tall size = %vx%v", width, height)
	}
	if width, height := NoteImageSize(0, 300, 1, 720); width != 0 || height != 0 {
		t.Fatalf("unknown size = %vx%v", width, height)
	}
}

func TestNoteImageScale(t *testing.T) {
	if NoteImageScale(0) != NoteImageDefaultScale {
		t.Fatal("zero scale should mean natural size")
	}
	if NoteImageScale(NoteImageMinScale/2) != NoteImageMinScale {
		t.Fatal("tiny scale should be raised to the minimum")
	}
	if NoteImageScale(99) != NoteImageMaxScale {
		t.Fatal("huge scale should be lowered to the maximum")
	}
	if NoteImageScale(1.5) != 1.5 {
		t.Fatal("a normal scale should be kept")
	}
}

func TestNoteLanguageNormalization(t *testing.T) {
	for value, want := range map[string]string{
		" GO ": "go",
		"Json": "json",
		"yml":  "",
		"rust": "",
		"":     "",
	} {
		if got := NoteLanguage(value); got != want {
			t.Fatalf("NoteLanguage(%q) = %q, want %q", value, got, want)
		}
	}
	if !NoteLanguageFormattable(NoteLanguageGo) || !NoteLanguageFormattable(NoteLanguageJSON) {
		t.Fatal("Go and JSON should be formattable")
	}
	if NoteLanguageFormattable(NoteLanguageYAML) || NoteLanguageFormattable(NoteLanguageShell) {
		t.Fatal("YAML and Shell should not be formattable")
	}
}

// TestNoteLinks: a block's links are ordered, kept inside the text, trimmed of
// empty runs, laid over each other without contradicting, and joined when they
// touch with the same address.
func TestNoteLinks(t *testing.T) {
	text := "看这一段文字里的链接"
	// Byte offsets: 看 0-3, 这 3-6, 一 6-9, 段 9-12, 文 12-15, 字 15-18, 里 18-21,
	// 的 21-24, 链 24-27, 接 27-30.
	cases := []struct {
		name  string
		links []NoteLink
		want  []NoteLink
	}{
		{
			name:  "in order already",
			links: []NoteLink{{Start: 3, End: 12, Target: "https://a"}},
			want:  []NoteLink{{Start: 3, End: 12, Target: "https://a"}},
		},
		{
			name:  "sorted by position",
			links: []NoteLink{{Start: 18, End: 24, Target: "b"}, {Start: 0, End: 6, Target: "a"}},
			want:  []NoteLink{{Start: 0, End: 6, Target: "a"}, {Start: 18, End: 24, Target: "b"}},
		},
		{
			name:  "clamped to the text",
			links: []NoteLink{{Start: -4, End: 3, Target: "a"}, {Start: 27, End: 99, Target: "b"}},
			want:  []NoteLink{{Start: 0, End: 3, Target: "a"}, {Start: 27, End: 30, Target: "b"}},
		},
		{
			name:  "empty and blank runs dropped",
			links: []NoteLink{{Start: 6, End: 6, Target: "a"}, {Start: 30, End: 30, Target: "b"}},
			want:  nil,
		},
		{
			name:  "overlap keeps the earlier link",
			links: []NoteLink{{Start: 3, End: 15, Target: "a"}, {Start: 9, End: 21, Target: "b"}},
			want:  []NoteLink{{Start: 3, End: 15, Target: "a"}, {Start: 15, End: 21, Target: "b"}},
		},
		{
			name:  "overlap inside drops the later link",
			links: []NoteLink{{Start: 0, End: 21, Target: "a"}, {Start: 6, End: 12, Target: "b"}},
			want:  []NoteLink{{Start: 0, End: 21, Target: "a"}},
		},
		{
			name:  "touching links with one address join",
			links: []NoteLink{{Start: 3, End: 12, Target: "https://a"}, {Start: 12, End: 18, Target: " https://a "}},
			want:  []NoteLink{{Start: 3, End: 18, Target: "https://a"}},
		},
		{
			name:  "touching links with different addresses stay apart",
			links: []NoteLink{{Start: 3, End: 12, Target: "a"}, {Start: 12, End: 18, Target: "b"}},
			want:  []NoteLink{{Start: 3, End: 12, Target: "a"}, {Start: 12, End: 18, Target: "b"}},
		},
		{
			name:  "a range splitting a character is not a link",
			links: []NoteLink{{Start: 1, End: 4, Target: "a"}},
			want:  nil,
		},
		{
			name:  "a range starting mid-character moves to the boundary",
			links: []NoteLink{{Start: 1, End: 6, Target: "a"}},
			want:  []NoteLink{{Start: 3, End: 6, Target: "a"}},
		},
	}
	for _, test := range cases {
		got := NoteLinks(text, test.links)
		if len(got) != len(test.want) {
			t.Errorf("%s: %+v, want %+v", test.name, got, test.want)
			continue
		}
		for index := range got {
			if got[index] != test.want[index] {
				t.Errorf("%s: %+v, want %+v", test.name, got, test.want)
				break
			}
		}
	}
}

// TestNoteLinkAt: an offset names the link holding the character there, and a
// link's end belongs to the text after it.
func TestNoteLinkAt(t *testing.T) {
	links := []NoteLink{{Start: 3, End: 12, Target: "https://a"}}
	if link, ok := NoteLinkAt(links, 3); !ok || link.Target != "https://a" {
		t.Fatalf("start of the link = %+v, %v", link, ok)
	}
	if _, ok := NoteLinkAt(links, 2); ok {
		t.Fatal("the text before the link is not in it")
	}
	if _, ok := NoteLinkAt(links, 12); ok {
		t.Fatal("the link's end belongs to the text after it")
	}
	if _, ok := NoteLinkAt(links, 6); !ok {
		t.Fatal("the middle of the link is in it")
	}
}

// TestNoteLinkBetween: a selection that sits inside one link names that link; a
// selection that reaches past it names none.
func TestNoteLinkBetween(t *testing.T) {
	links := []NoteLink{{Start: 3, End: 12, Target: "https://a"}}
	if _, ok := NoteLinkBetween(links, 3, 12); !ok {
		t.Fatal("the whole link's selection should find it")
	}
	if _, ok := NoteLinkBetween(links, 6, 9); !ok {
		t.Fatal("a selection inside the link should find it")
	}
	if _, ok := NoteLinkBetween(links, 2, 9); ok {
		t.Fatal("a selection reaching before the link is not in it")
	}
	if _, ok := NoteLinkBetween(links, 6, 13); ok {
		t.Fatal("a selection reaching past the link is not in it")
	}
}

// TestNoteLinkOpenable: only http, https and mailto reach the browser; a link
// still carrying the words it was marked from opens nothing.
func TestNoteLinkOpenable(t *testing.T) {
	open := []string{"https://example.com", "http://example.com/a?b=1", "mailto:a@example.com"}
	for _, target := range open {
		if !NoteLinkOpenable(target) {
			t.Errorf("%q should open", target)
		}
	}
	closed := []string{"", "   ", "不明确的地方一定要及时问出来", "example.com", "file:///c:/a.txt", "javascript:alert(1)", "http://"}
	for _, target := range closed {
		if NoteLinkOpenable(target) {
			t.Errorf("%q should not open", target)
		}
	}
}

// TestNoteStrong: a block's bold runs are ordered, kept inside the text, trimmed
// of empty runs, and joined wherever they touch or overlap — bold is a switch, so
// two runs meeting are one run.
func TestNoteStrong(t *testing.T) {
	text := "粗体和普通文字"
	// Byte offsets: 粗 0-3, 体 3-6, 和 6-9, 普 9-12, 通 12-15, 文 15-18, 字 18-21.
	cases := []struct {
		name  string
		spans []NoteSpan
		want  []NoteSpan
	}{
		{
			name:  "one run kept",
			spans: []NoteSpan{{Start: 0, End: 6}},
			want:  []NoteSpan{{Start: 0, End: 6}},
		},
		{
			name:  "sorted by position",
			spans: []NoteSpan{{Start: 15, End: 21}, {Start: 0, End: 6}},
			want:  []NoteSpan{{Start: 0, End: 6}, {Start: 15, End: 21}},
		},
		{
			name:  "clamped to the text",
			spans: []NoteSpan{{Start: -6, End: 6}, {Start: 15, End: 99}},
			want:  []NoteSpan{{Start: 0, End: 6}, {Start: 15, End: 21}},
		},
		{
			name:  "empty runs dropped",
			spans: []NoteSpan{{Start: 6, End: 6}, {Start: 9, End: 9}},
			want:  nil,
		},
		{
			name:  "touching runs join",
			spans: []NoteSpan{{Start: 0, End: 6}, {Start: 6, End: 9}},
			want:  []NoteSpan{{Start: 0, End: 9}},
		},
		{
			name:  "overlapping runs join",
			spans: []NoteSpan{{Start: 0, End: 12}, {Start: 6, End: 18}},
			want:  []NoteSpan{{Start: 0, End: 18}},
		},
		{
			name:  "a run splitting a character has no bold",
			spans: []NoteSpan{{Start: 1, End: 4}},
			want:  nil,
		},
		{
			name:  "a run starting mid-character moves to the boundary",
			spans: []NoteSpan{{Start: 1, End: 6}},
			want:  []NoteSpan{{Start: 3, End: 6}},
		},
	}
	for _, test := range cases {
		got := NoteStrong(text, test.spans)
		if len(got) != len(test.want) {
			t.Errorf("%s: %+v, want %+v", test.name, got, test.want)
			continue
		}
		for index := range got {
			if got[index] != test.want[index] {
				t.Errorf("%s: %+v, want %+v", test.name, got, test.want)
				break
			}
		}
	}
	if got := NoteStrong("a b", []NoteSpan{{Start: 1, End: 2}}); got != nil {
		t.Errorf("a blank run by itself has no bold: %+v", got)
	}
}

// TestNoteStrongBetween: bold covers a selection whole or it does not; the
// selection's ends are the run's ends, and a gap in the middle is not covered.
func TestNoteStrongBetween(t *testing.T) {
	spans := []NoteSpan{{Start: 0, End: 9}, {Start: 12, End: 18}}
	if !NoteStrongBetween(spans, 0, 9) {
		t.Fatal("a run covers itself")
	}
	if !NoteStrongBetween(spans, 3, 6) {
		t.Fatal("a run covers a selection inside it")
	}
	if NoteStrongBetween(spans, 3, 15) {
		t.Fatal("a selection reaching into the gap is not covered")
	}
	if NoteStrongBetween(spans, 9, 12) {
		t.Fatal("the gap itself is not covered")
	}
	if NoteStrongBetween(spans, 0, 0) {
		t.Fatal("an empty selection is not bold")
	}
}
