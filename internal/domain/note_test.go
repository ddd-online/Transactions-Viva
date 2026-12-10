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

// near compares two pixel measurements, which are products of a float scale.
func near(got, want float64) bool {
	return got > want-0.001 && got < want+0.001
}

func TestNoteImageSize(t *testing.T) {
	// The scale is a share of the column, so the picture takes that share of it.
	if width, height := NoteImageSize(2000, 1000, 1, 720); width != 720 || height != 360 {
		t.Fatalf("full column = %vx%v", width, height)
	}
	if width, height := NoteImageSize(400, 300, 0.5, 720); width != 360 || height != 270 {
		t.Fatalf("half column = %vx%v", width, height)
	}
	// The same block in a wider column draws wider: pictures follow the window.
	if width, height := NoteImageSize(400, 300, 0.5, 1440); width != 720 || height != 540 {
		t.Fatalf("half column at twice the width = %vx%v", width, height)
	}
	// The shape comes from the original pixels, whatever the scale.
	if width, height := NoteImageSize(400, 2000, 0.25, 720); width != 180 || height != 900 {
		t.Fatalf("tall picture = %vx%v", width, height)
	}
	if width, height := NoteImageSize(0, 300, 1, 720); width != 0 || height != 0 {
		t.Fatalf("unknown size = %vx%v", width, height)
	}
}

// TestNoteImageNaturalFraction: a picture arrives at its own pixels when it is narrower
// than the column and at the whole column when it is wider.
func TestNoteImageNaturalFraction(t *testing.T) {
	const column = 720
	if width, _ := NoteImageSize(400, 300, NoteImageNaturalFraction(400, column), column); !near(width, 400) {
		t.Fatalf("a narrow picture arrives %v wide, want its own 400", width)
	}
	if fraction := NoteImageNaturalFraction(2000, column); fraction != 1 {
		t.Fatalf("a wide picture arrives at %v, want the whole column", fraction)
	}
	if width, _ := NoteImageSize(2000, 1000, NoteImageNaturalFraction(2000, column), column); width != column {
		t.Fatalf("a wide picture arrives %v wide, want the column %v", width, column)
	}
	if fraction := NoteImageNaturalFraction(0, column); fraction != NoteImageDefaultScale {
		t.Fatalf("an unknown picture arrives at %v, want the default", fraction)
	}
}

// TestNoteImageScaleForHeight: the grip drags a height, and the block stores the share
// of the column that draws it.
func TestNoteImageScaleForHeight(t *testing.T) {
	const column = 720
	fraction := NoteImageScaleForHeight(400, 300, 270, column)
	if _, height := NoteImageSize(400, 300, fraction, column); !near(height, 270) {
		t.Fatalf("a drag to 270px high stores %v, which draws %v high", fraction, height)
	}
	// The stored fraction follows the column, so the picture keeps the same share of a
	// wider page instead of staying the height it was dragged to.
	if _, height := NoteImageSize(400, 300, fraction, 1440); !near(height, 540) {
		t.Fatalf("the same fraction at twice the width draws %v high, want 540", height)
	}
	if fraction := NoteImageScaleForHeight(0, 300, 270, column); fraction != NoteImageDefaultScale {
		t.Fatalf("an unknown picture = %v, want the default", fraction)
	}
}

func TestNoteImageScale(t *testing.T) {
	if NoteImageScale(0) != NoteImageDefaultScale {
		t.Fatal("zero scale should mean the whole column")
	}
	if NoteImageScale(NoteImageMinScale/2) != NoteImageMinScale {
		t.Fatal("tiny scale should be raised to the minimum")
	}
	if NoteImageScale(1.5) != NoteImageMaxScale || NoteImageScale(99) != NoteImageMaxScale {
		t.Fatal("a scale past the column should be lowered to it")
	}
	if NoteImageScale(0.5) != 0.5 {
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
