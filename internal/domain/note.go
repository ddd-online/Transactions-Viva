package domain

import (
	"net/url"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 笔记：工作空间里的一棵树。文件夹可以装文件夹和笔记，笔记永远是叶子；
// 根级只放文件夹。一篇笔记有一个标题和一串从上到下的块：标题块（h1-h5）、
// 文本块、图片块、分隔线块。标题不是块：它存在节点行上，树里也用它当名字。
//
// 块的顺序由 sort_order 决定，0 在最上面。图片的尺寸如实存下来：原图宽高、
// 用户拖出来的缩放比例；显示宽度以正文宽度为上限，超过时按比例缩到正文宽。

// NoteKind 是一个树节点的两种形态。
const (
	NoteKindFolder = "folder"
	NoteKindNote   = "note"
)

// NoteBlockKind 是一种块的形态。
const (
	NoteBlockText    = "text"
	NoteBlockHeading = "heading"
	NoteBlockImage   = "image"
	// NoteBlockDivider 是一条通栏的横线。它不装文字：行还留着（块和行一一
	// 对应），但正文不长字，光标也从不落在它上面。
	NoteBlockDivider = "divider"
	// NoteBlockCode 是一段可以跨多行的代码，保留原始换行与空白。
	NoteBlockCode = "code"
	// NoteBlockBullet 是一行无序列表项：一项就是一个块，圆点标记不存进文字。
	NoteBlockBullet = "bullet"
	// NoteBlockOrdered 是一行有序列表项：一项就是一个块，编号按顺序现算，不存进
	// 文字。
	NoteBlockOrdered = "ordered"
)

// NoteLanguage 是代码块声明的语言；它决定语法高亮与是否可格式化。
const (
	NoteLanguagePlain = ""
	NoteLanguageGo    = "go"
	NoteLanguageJSON  = "json"
	NoteLanguageYAML  = "yaml"
	NoteLanguageShell = "shell"
)

const (
	// NoteHeadingMinLevel 和 NoteHeadingMaxLevel 是标题块允许的级别。
	NoteHeadingMinLevel = 1
	NoteHeadingMaxLevel = 5
	// NoteListMinDepth 和 NoteListMaxDepth 是列表块允许的缩进层级：0 贴正文，
	// 最深两级缩进，也就是三级列表。
	NoteListMinDepth = 0
	NoteListMaxDepth = 2
	// NoteTitleMaxRunes 是标题与文件夹名保留的码点数；更长的截断，避免树被
	// 一篇标题撑破。
	NoteTitleMaxRunes = 200
	// NoteDefaultTitle 是空标题在树与正文顶部的显示文字。
	NoteDefaultTitle = "未命名笔记"
	// NoteImageDefaultScale 是图片刚插入时的显示比例：原始像素大小。
	NoteImageDefaultScale = 1
	// NoteImageMinScale 防止一次拖拽把图片缩成看不见的一条。
	NoteImageMinScale = 0.05
	// NoteImageMaxScale 是拖拽能放大到的上限；再宽也会被正文宽度截住。
	NoteImageMaxScale = 4
)

// NoteNode 是笔记树的一个节点。ParentID 为空表示根级，根级只允许文件夹。
type NoteNode struct {
	ID        string
	ParentID  string
	Kind      string // folder / note
	Title     string
	SortOrder int
	Expanded  bool // 文件夹的折叠状态；笔记恒为 false
	CreatedAt int64
	UpdatedAt int64
}

// NoteBlock 是一篇笔记里的一个块。标题块的 Level 是 1..5，文本块为 0；
// 列表块的 Depth 是 0..2，其它块为 0；图片块用 ImagePath（相对工作空间的
// data/assets）、原图宽高和缩放比例。
type NoteBlock struct {
	ID     string
	NoteID string
	Kind   string // text / heading / image / divider / code / bullet / ordered
	Level  int    // 标题块 1..5；其它为 0
	Depth  int    // 列表块 0..2；其它为 0
	Text   string // 标题、文本与列表块的文字
	// Links 是这段文字上的链接，只出现在正文、标题与列表块上；代码块、图片与
	// 分隔线没有链接。区间以 Text 的字节计，按位置排好。
	Links []NoteLink
	// Strong 是这段文字上加粗的区间，和 Links 出现在同样的块上，同样以 Text 的
	// 字节计、按位置排好。点上去就是这一段粗体，没有反向区间。
	Strong      []NoteSpan
	ImagePath   string
	ImageWidth  int     // 原图像素宽
	ImageHeight int     // 原图像素高
	ImageScale  float64 // 显示比例，1 = 原始大小
	// Language 是代码块的语言；其它块的 Language 始终为空。
	Language  string
	SortOrder int
	CreatedAt int64
	UpdatedAt int64
}

// 标记种类是行内格式的字面量，存进块的 marks 列。加一种格式只加一个常量与它的
// 语义，不必动 schema；读到不认识的种类当作没有这个标记（旧版本读新库时的写法）。
const (
	// MarkBold 是加粗：一种开关标记，同一段文字上可以叠别的开关标记。
	MarkBold = "bold"
	// MarkLink 是文本链接：一种地址标记，带一个地址。
	MarkLink = "link"
)

// markKind is what one kind of mark is: how its ranges behave when they meet.
type markKind struct {
	// address marks a kind that carries an address: two of them never share
	// text, and a new one takes the range it covers.
	address bool
}

// markKinds is every kind the program knows. A kind that is not here is dropped by
// NoteMarks rather than painted as something it is not.
var markKinds = map[string]markKind{
	MarkBold: {},
	MarkLink: {address: true},
}

// NoteMark 是块文字上的一个行内格式：种类加上字节区间 [Start, End)（End 不含）。
// 只有地址标记（链接）填 Target，它原样保存——可能还不是网址（只标记了文字、地址
// 还没填），所以这里不校验，打开时才看它是不是 http/https/mailto。
type NoteMark struct {
	Kind   string `json:"kind"`
	Start  int    `json:"start"`
	End    int    `json:"end"`
	Target string `json:"target,omitempty"`
}

// NoteMarks 把一块文字上的标记整理成能存的样子。这是全程序唯一的归一化入口：
// 不认识的种类、空区间与只有空白的区间丢掉，端点退到字符边界、夹到文字长度，然后
// 按位置排好；相遇时按两条规则合流——开关标记（加粗）相交或相邻就并成一段，因为
// 它们是开关，两段贴着就是一段；地址标记（链接）同一段文字上只留一条，后一条被
// 前一条压住时从它的末尾开始，已经没有剩余就整条丢掉，紧挨着且地址相同的合成一条。
func NoteMarks(text string, marks []NoteMark) []NoteMark {
	if len(marks) == 0 {
		return nil
	}
	cleaned := make([]NoteMark, 0, len(marks))
	for _, mark := range marks {
		kind, known := markKinds[mark.Kind]
		if !known {
			continue
		}
		mark.Start = clampRuneStart(text, mark.Start)
		mark.End = clampRuneEnd(text, mark.End)
		if mark.End <= mark.Start || strings.TrimSpace(text[mark.Start:mark.End]) == "" {
			continue
		}
		if !kind.address {
			mark.Target = ""
		}
		cleaned = append(cleaned, mark)
	}
	sort.SliceStable(cleaned, func(left, right int) bool {
		if cleaned[left].Start != cleaned[right].Start {
			return cleaned[left].Start < cleaned[right].Start
		}
		return cleaned[left].End < cleaned[right].End
	})
	kept := cleaned[:0]
	last := make(map[string]int, len(markKinds))
	for _, mark := range cleaned {
		if index, seen := last[mark.Kind]; seen {
			previous := &kept[index]
			if markKinds[mark.Kind].address {
				if mark.Start < previous.End {
					mark.Start = previous.End
					if mark.End <= mark.Start {
						continue
					}
				}
				if mark.Start == previous.End && strings.TrimSpace(previous.Target) == strings.TrimSpace(mark.Target) {
					previous.End = mark.End
					continue
				}
			} else if mark.Start <= previous.End {
				previous.End = max(previous.End, mark.End)
				continue
			}
		}
		last[mark.Kind] = len(kept)
		kept = append(kept, mark)
	}
	if len(kept) == 0 {
		return nil
	}
	return kept
}

// NoteMarkAt 给出 offset 处那个字符所属的一种标记：返回它在 marks 里的下标与内容。
// offset 等于一段标记的 End 时，那个位置属于它后面的文字。
func NoteMarkAt(marks []NoteMark, kind string, offset int) (int, NoteMark, bool) {
	for index, mark := range marks {
		if mark.Kind == kind && mark.Start <= offset && offset < mark.End {
			return index, mark, true
		}
	}
	return 0, NoteMark{}, false
}

// NoteMarkBetween 给出一段选区整个落在里面的那种标记：选中的正是这段标记上的文字
// （可以是它的一截）。跨出标记的选区不算。
func NoteMarkBetween(marks []NoteMark, kind string, start, end int) (int, NoteMark, bool) {
	for index, mark := range marks {
		if mark.Kind == kind && mark.Start <= start && end <= mark.End {
			return index, mark, true
		}
	}
	return 0, NoteMark{}, false
}

// NoteMarkCovered 报告 [start, end) 是否整段被一种标记盖住：整段都盖住时按钮是
// 按下态，再按一次就是取消。
func NoteMarkCovered(marks []NoteMark, kind string, start, end int) bool {
	_, _, ok := NoteMarkBetween(marks, kind, start, end)
	return ok
}

// ToggleNoteMark 把一种开关标记在区间上按一下：整段都有就去掉，否则补满整段。
// 地址标记不是开关，传进来什么也不变。
func ToggleNoteMark(text string, marks []NoteMark, kind string, start, end int) []NoteMark {
	settings, known := markKinds[kind]
	if !known || settings.address {
		return marks
	}
	start = clampRuneStart(text, start)
	end = clampRuneEnd(text, end)
	if end <= start || strings.TrimSpace(text[start:end]) == "" {
		return marks
	}
	if !NoteMarkCovered(marks, kind, start, end) {
		next := append([]NoteMark(nil), marks...)
		return NoteMarks(text, append(next, NoteMark{Kind: kind, Start: start, End: end}))
	}
	// Covered whole: cut the range out of this kind's runs and leave the rest.
	next := make([]NoteMark, 0, len(marks)+1)
	for _, mark := range marks {
		if mark.Kind != kind || mark.End <= start || end <= mark.Start {
			next = append(next, mark)
			continue
		}
		if mark.Start < start {
			next = append(next, NoteMark{Kind: kind, Start: mark.Start, End: start})
		}
		if end < mark.End {
			next = append(next, NoteMark{Kind: kind, Start: end, End: mark.End})
		}
	}
	return NoteMarks(text, next)
}

// SetNoteMark 用一条新标记盖住它的区间：同种类压在它上面的旧标记整段让位（链接换
// 地址就是重新标一次），其它种类的标记不受影响。
func SetNoteMark(text string, marks []NoteMark, mark NoteMark) []NoteMark {
	if _, known := markKinds[mark.Kind]; !known {
		return marks
	}
	kept := make([]NoteMark, 0, len(marks)+1)
	for _, current := range marks {
		if current.Kind == mark.Kind && current.Start < mark.End && mark.Start < current.End {
			continue
		}
		kept = append(kept, current)
	}
	return NoteMarks(text, append(kept, mark))
}

// RemoveNoteMark 去掉下标处的那条标记（其余标记不动）。
func RemoveNoteMark(marks []NoteMark, index int) []NoteMark {
	if index < 0 || index >= len(marks) {
		return marks
	}
	kept := make([]NoteMark, 0, len(marks)-1)
	kept = append(kept, marks[:index]...)
	return append(kept, marks[index+1:]...)
}

// NoteLink 是块里的一段文字链接：Start 与 End 是块文字的字节区间（End 不含），
// 这段区间就是锚文本。Target 是链接地址，原样保存——它可能还不是网址（只标记了
// 文字、地址还没填），所以这里不校验它，打开时才看它是不是 http/https/mailto。
type NoteLink struct {
	Start  int
	End    int
	Target string
}

// NoteLinks 把一段文字上的链接整理成能存的样子：区间按位置排好、夹到文字长度，
// 空区间与只有空白的区间丢掉；端点落在字符中间时退到字符边界。两段相交时保留
// 前面那段，后一段从它的末尾开始，存下来的数据不会自相矛盾；相邻且地址相同的
// 两段合成一段，所以一处文字上不会并排着两条一样的链接。
func NoteLinks(text string, links []NoteLink) []NoteLink {
	if len(links) == 0 {
		return nil
	}
	normalized := make([]NoteLink, 0, len(links))
	for _, link := range links {
		link.Start = clampRuneStart(text, link.Start)
		link.End = clampRuneEnd(text, link.End)
		if link.End <= link.Start || strings.TrimSpace(text[link.Start:link.End]) == "" {
			continue
		}
		normalized = append(normalized, link)
	}
	sort.SliceStable(normalized, func(left, right int) bool {
		if normalized[left].Start != normalized[right].Start {
			return normalized[left].Start < normalized[right].Start
		}
		return normalized[left].End < normalized[right].End
	})
	kept := normalized[:0]
	for _, link := range normalized {
		if len(kept) > 0 {
			last := &kept[len(kept)-1]
			if link.Start < last.End {
				link.Start = last.End
				if link.End <= link.Start {
					continue
				}
			}
			if link.Start == last.End && strings.TrimSpace(last.Target) == strings.TrimSpace(link.Target) {
				last.End = link.End
				continue
			}
		}
		kept = append(kept, link)
	}
	if len(kept) == 0 {
		return nil
	}
	return kept
}

// NoteLinkAt 给出 offset 处那个字符所属的链接；offset 等于一段链接的 End 时，
// 那个位置属于链接后面的文字。
func NoteLinkAt(links []NoteLink, offset int) (NoteLink, bool) {
	for _, link := range links {
		if link.Start <= offset && offset < link.End {
			return link, true
		}
	}
	return NoteLink{}, false
}

// NoteLinkBetween 给出一段选区整个落在里面的那条链接：选中的正是这条链接上的
// 文字（可以是它的一截），编辑链接时用它判断「选区在链接里」。跨出链接的选区
// 不算。
func NoteLinkBetween(links []NoteLink, start, end int) (NoteLink, bool) {
	for _, link := range links {
		if link.Start <= start && end <= link.End {
			return link, true
		}
	}
	return NoteLink{}, false
}

// NoteSpan 是块里的一段行内格式——现在是加粗：Start 与 End 是块文字的字节区间，
// End 不含。区间本身就代表「这一段是粗的」，没有“不加粗”的反向区间：取消加粗就是
// 把覆盖它的区间去掉或切开。
type NoteSpan struct {
	Start int
	End   int
}

// NoteStrong 把一段文字上的加粗区间整理成能存的样子：夹到文字长度、端点退到字符
// 边界，空区间与只有空白的区间丢掉；相交或紧挨着的两段合成一段，因为加粗是开关，
// 两段贴着就是一段，存下来的数据里不会有一串分片。
func NoteStrong(text string, spans []NoteSpan) []NoteSpan {
	if len(spans) == 0 {
		return nil
	}
	normalized := make([]NoteSpan, 0, len(spans))
	for _, span := range spans {
		span.Start = clampRuneStart(text, span.Start)
		span.End = clampRuneEnd(text, span.End)
		if span.End <= span.Start || strings.TrimSpace(text[span.Start:span.End]) == "" {
			continue
		}
		normalized = append(normalized, span)
	}
	sort.SliceStable(normalized, func(left, right int) bool {
		if normalized[left].Start != normalized[right].Start {
			return normalized[left].Start < normalized[right].Start
		}
		return normalized[left].End < normalized[right].End
	})
	kept := normalized[:0]
	for _, span := range normalized {
		if len(kept) > 0 {
			last := &kept[len(kept)-1]
			if span.Start <= last.End {
				last.End = max(last.End, span.End)
				continue
			}
		}
		kept = append(kept, span)
	}
	if len(kept) == 0 {
		return nil
	}
	return kept
}

// NoteStrongBetween 报告 [start, end) 是否整段都被加粗区间盖住。整段都盖住时按钮
// 是按下态，再按一次就是取消加粗；只要还有一截没盖住，按下去就先盖满。
func NoteStrongBetween(spans []NoteSpan, start, end int) bool {
	if end <= start {
		return false
	}
	for _, span := range spans {
		if span.Start <= start && end <= span.End {
			return true
		}
	}
	return false
}

// clampRuneStart moves offset forward to a character boundary of text.
func clampRuneStart(text string, offset int) int {
	offset = max(0, min(offset, len(text)))
	for offset < len(text) && !utf8.RuneStart(text[offset]) {
		offset++
	}
	return offset
}

// clampRuneEnd moves offset back to a character boundary of text.
func clampRuneEnd(text string, offset int) int {
	offset = max(0, min(offset, len(text)))
	for offset > 0 && offset < len(text) && !utf8.RuneStart(text[offset]) {
		offset--
	}
	return offset
}

// Note 是一篇笔记连同它的块，块按 SortOrder 从小到大。
type Note struct {
	Node   NoteNode
	Blocks []NoteBlock
}

// NoteDeleted 是一次删除带走的笔记与图片。NoteIDs 是被删掉的笔记节点，
// ImagePaths 是它们引用的图片（相对 data/assets），由调用方清理文件。
type NoteDeleted struct {
	NoteIDs    []string
	ImagePaths []string
}

// NoteTitle 把用户输入整理成存储用的标题：去空白、按码点截断。空标题保留空串，
// 显示时交给 NoteDisplayTitle 换成默认名。
func NoteTitle(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return ""
	}
	runes := []rune(title)
	if len(runes) > NoteTitleMaxRunes {
		runes = runes[:NoteTitleMaxRunes]
	}
	return string(runes)
}

// NoteDisplayTitle 是标题为空时树与正文顶部显示的名字。
func NoteDisplayTitle(title string) string {
	if strings.TrimSpace(title) == "" {
		return NoteDefaultTitle
	}
	return strings.TrimSpace(title)
}

// NoteHeadingLevel 把级别收进 1..5；0 或越界时按 1 处理，以便一块标题块永远
// 有可画的字号。
// NoteLanguage 把存储里的语言收进首版支持的四档；未知值按纯文本处理。
func NoteLanguage(language string) string {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case NoteLanguageGo, NoteLanguageJSON, NoteLanguageYAML, NoteLanguageShell:
		return strings.ToLower(strings.TrimSpace(language))
	}
	return NoteLanguagePlain
}

// NoteLanguageFormattable 报告一种代码块语言是否有格式化能力。
func NoteLanguageFormattable(language string) bool {
	language = NoteLanguage(language)
	return language == NoteLanguageGo || language == NoteLanguageJSON
}

func NoteHeadingLevel(level int) int {
	if level < NoteHeadingMinLevel {
		return NoteHeadingMinLevel
	}
	if level > NoteHeadingMaxLevel {
		return NoteHeadingMaxLevel
	}
	return level
}

// NoteListDepth 把缩进层级收进 0..2；越界时夹到两端。
func NoteListDepth(depth int) int {
	if depth < NoteListMinDepth {
		return NoteListMinDepth
	}
	if depth > NoteListMaxDepth {
		return NoteListMaxDepth
	}
	return depth
}

// NoteListNumbers 给出每个有序列表块在画面上显示的编号（其它块为 0）。编号只
// 由位置决定，不落库：正文、标题、分隔线，以及同一层里的一个无序项，都会结束
// 这一段编号；代码块与图片只是插在中间，不打断编号。某个层级出现一个新项时，
// 更深的编号一并清零，所以每个父项下的子项都从 1 重排。
func NoteListNumbers(blocks []NoteBlock) []int {
	numbers := make([]int, len(blocks))
	var counter [NoteListMaxDepth + 1]int
	for index, block := range blocks {
		switch block.Kind {
		case NoteBlockBullet, NoteBlockOrdered:
			depth := NoteListDepth(block.Depth)
			if block.Kind == NoteBlockBullet {
				// An unordered item is a new item in its own list: an ordered
				// run at the same level starts over after it.
				counter[depth] = 0
			} else {
				counter[depth]++
				numbers[index] = counter[depth]
			}
			for deeper := depth + 1; deeper <= NoteListMaxDepth; deeper++ {
				counter[deeper] = 0
			}
		case NoteBlockText, NoteBlockHeading, NoteBlockDivider:
			counter = [NoteListMaxDepth + 1]int{}
		}
	}
	return numbers
}

// NoteWordCount 数一段笔记正文里的字：一个汉字（以及假名、谚文）算一个字，一串
// 连续的字母或数字算一个词，空格、标点与符号都不算。页脚的「字数」用它，和把空格
// 标点都数进去的「字符数」是两个数。
func NoteWordCount(text string) int {
	words := 0
	inWord := false
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			inWord = false
		case noteCJK(r):
			words++
			inWord = false
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if !inWord {
				words++
				inWord = true
			}
		default:
			// 标点与符号分开两个词，自己不算一个字。
			inWord = false
		}
	}
	return words
}

// noteCJK 判断一个字符是不是来自不空格分词的文字，那种文字一个字就是一个词。
func noteCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Bopomofo)
}

// NoteImageScale 把拖拽比例收进可显示的范围；0 或负数当作默认比例。
func NoteImageScale(scale float64) float64 {
	if scale <= 0 {
		return NoteImageDefaultScale
	}
	if scale < NoteImageMinScale {
		return NoteImageMinScale
	}
	if scale > NoteImageMaxScale {
		return NoteImageMaxScale
	}
	return scale
}

// NoteImageSize 是图片在正文里的显示尺寸：原图乘缩放比例，宽度超过正文宽度
// （maxWidth）时按比例缩到正文宽。原图宽高未知（0）时返回 0，调用方先解码。
func NoteImageSize(width, height int, scale, maxWidth float64) (float64, float64) {
	if width <= 0 || height <= 0 || maxWidth <= 0 {
		return 0, 0
	}
	scale = NoteImageScale(scale)
	w := float64(width) * scale
	h := float64(height) * scale
	if w > maxWidth {
		h *= maxWidth / w
		w = maxWidth
	}
	return w, h
}

// NoteLinkOpenable reports whether a link's address is one the program hands to
// the browser: http, https or mailto. Anything else — an address still left as
// the sentence the link was marked from, a file path, a bare word — is kept as
// written and opens nothing.
func NoteLinkOpenable(target string) bool {
	parsed, err := url.Parse(strings.TrimSpace(target))
	if err != nil {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		return parsed.Host != ""
	case "mailto":
		return parsed.Opaque != "" || parsed.Path != ""
	}
	return false
}
