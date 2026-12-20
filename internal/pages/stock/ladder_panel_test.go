package stock

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/domain"
	"transactions/internal/ladderdoc"
)

// ladderTestEntries is one rung's stocks: enough of them that a card cannot
// show all of them in the test window.
func ladderTestEntries(prefix string, count int) []domain.StockLimitEntry {
	items := make([]domain.StockLimitEntry, count)
	for index := range items {
		items[index] = domain.StockLimitEntry{
			StockCode: fmt.Sprintf("6000%02d", index),
			StockName: fmt.Sprintf("%s%02d", prefix, index),
		}
	}
	return items
}

// ladderTestDriver paints only the rungs: the market day is set directly, so no
// effect fetches anything and the card layout is the thing under test.
func ladderTestDriver(t *testing.T, rungs []domain.StockLimitRung, width, height int) *app.Driver {
	t.Helper()
	maxLevel := 0
	for _, rung := range rungs {
		maxLevel = max(maxLevel, rung.Level)
	}
	panel := &ladderPanel{}
	panel.ladder = domain.StockLimitLadder{
		Metrics: domain.StockLimitMetrics{MaxLevel: &maxLevel},
		Rungs:   rungs,
	}
	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Column().Fill().Children(func() { panel.rungs() })
	}, Theme: &theme})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: width, Height: height}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	return driver
}

func ladderTestLabelY(t *testing.T, driver *app.Driver, value string) (float32, bool) {
	t.Helper()
	for _, label := range driver.Snapshot().Labels {
		if label.Value == value {
			return label.Bounds.Y, true
		}
	}
	return 0, false
}

// TestLadderFirstFetchPaint: while the first fetch runs and there is nothing to
// show, the page paints a spinner and its sentence. A dev build checks every
// attribute a page declares, so the Spinner may take only what it supports: it
// paints its own colors.
func TestLadderFirstFetchPaint(t *testing.T) {
	panel := &ladderPanel{pending: true}
	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Column().Fill().Children(func() {
			panel.noticeState("正在抓取涨停池…")
		})
	}, Theme: &theme})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 960, Height: 620}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	found := false
	for _, label := range driver.Snapshot().Labels {
		if label.Value == "正在抓取涨停池…" {
			found = true
		}
	}
	if !found {
		t.Fatal("the first-fetch notice did not paint")
	}
}

// TestLadderBoardsKeepTheirFullNames: the 板块 row is a flow of Viva tags, each
// carrying its whole name and count. A name longer than the old 120px cap must
// be painted in full, and the flow wraps whole tags instead of clipping one.
func TestLadderBoardsKeepTheirFullNames(t *testing.T) {
	panel := &ladderPanel{}
	panel.ladder = domain.StockLimitLadder{
		Rungs: []domain.StockLimitRung{{Level: 1, Entries: []domain.StockLimitEntry{
			{Industry: "通用设备"},
			{Industry: "通用设备"},
			{Industry: "计算机设备与通信终端"},
		}}},
	}
	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{Theme: &theme, View: func() {
		ui.Column().Fill().Children(func() { panel.boards() })
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1200, Height: 200}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	for _, want := range []string{"通用设备 2", "计算机设备与通信终端 1"} {
		if !hasSnapshotText(driver, want) {
			t.Fatalf("the 板块 row did not paint the whole tag %q", want)
		}
	}
}

// TestLadderTagsCloseTheRowOnTheRight: a card's last line keeps the industry
// at the left and puts its tags flush with the right edge of the row.
func TestLadderTagsCloseTheRowOnTheRight(t *testing.T) {
	panel := &ladderPanel{}
	openPct := 10.03
	row := ladderdoc.Row{
		Name: "通化金马", Board: "化学制药", OneWord: true, OpenPct: &openPct,
	}
	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{Theme: &theme, View: func() {
		ui.Column().Fill().Children(func() { panel.rowTags(row) })
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 400, Height: 200}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	bounds := map[string]gfx.Rect{}
	for _, text := range driver.Snapshot().Texts {
		bounds[text.Value] = text.Bounds
	}
	board, boardOK := bounds["化学制药"]
	tag, tagOK := bounds["开 +10.03%"]
	if !boardOK || !tagOK {
		t.Fatalf("the row did not paint its board and tags: %v", bounds)
	}
	if board.X > 0.5 {
		t.Fatalf("the board starts at %.1f, want the left edge", board.X)
	}
	// The tag text sits 5px inside its background; the background itself must
	// end at the row's right edge.
	if right := tag.X + tag.Width + 5; right < 399 || right > 401 {
		t.Fatalf("the tag's right edge is %.1f, want 400", right)
	}
}

// TestLadderCardsFillTheirRowAndScrollTheirStocks: the rung cards share the
// window's height, and the stocks inside a card scroll while its own header and
// the card beside it stay put.
func TestLadderCardsFillTheirRowAndScrollTheirStocks(t *testing.T) {
	driver := ladderTestDriver(t, []domain.StockLimitRung{
		{Level: 1, Entries: ladderTestEntries("甲", 30)},
		{Level: 2, Entries: ladderTestEntries("乙", 30)},
	}, 1440, 900)

	header, ok := ladderTestLabelY(t, driver, "1")
	if !ok {
		t.Fatal("the first rung's header did not paint")
	}
	first, ok := ladderTestLabelY(t, driver, "甲00")
	if !ok {
		t.Fatal("the first rung's first stock did not paint")
	}
	moved, ok := ladderTestLabelY(t, driver, "甲05")
	if !ok {
		t.Fatal("a stock inside the first rung did not paint")
	}
	other, ok := ladderTestLabelY(t, driver, "乙00")
	if !ok {
		t.Fatal("the second rung's first stock did not paint")
	}

	if err := driver.Scroll(gfx.ScrollEvent{X: 100, Y: 500, DeltaY: 200}); err != nil {
		t.Fatal(err)
	}
	if first != other {
		t.Fatalf("the two cards' first stocks start at %.1f and %.1f; their headers differ in height", first, other)
	}
	if after, _ := ladderTestLabelY(t, driver, "1"); after != header {
		t.Fatalf("the rung header moved from %.1f to %.1f with its stocks", header, after)
	}
	if after, _ := ladderTestLabelY(t, driver, "乙00"); after != other {
		t.Fatalf("the card beside it scrolled too: %.1f to %.1f", other, after)
	}
	if after, ok := ladderTestLabelY(t, driver, "甲05"); !ok || after >= moved {
		t.Fatalf("the stock stayed at %.1f; the card did not scroll", moved)
	}
	if after, visible := ladderTestLabelY(t, driver, "甲00"); visible && after >= first {
		t.Fatalf("the first stock stayed at %.1f; the card did not scroll", first)
	}
}

// TestLadderRungsShareTheHeight: one column of two rungs puts the second card
// halfway down, not below the first card's whole stock list.
func TestLadderRungsShareTheHeight(t *testing.T) {
	driver := ladderTestDriver(t, []domain.StockLimitRung{
		{Level: 1, Entries: ladderTestEntries("甲", 30)},
		{Level: 2, Entries: ladderTestEntries("乙", 30)},
	}, 500, 800)

	one, ok := ladderTestLabelY(t, driver, "1")
	if !ok {
		t.Fatal("the first rung's header did not paint")
	}
	two, ok := ladderTestLabelY(t, driver, "2")
	if !ok {
		t.Fatal("the second rung's header did not paint")
	}
	if one > 100 {
		t.Fatalf("the first rung starts at %.1f, not at the top", one)
	}
	if two < 300 || two > 600 {
		t.Fatalf("the second rung starts at %.1f, not on the second half of the height", two)
	}
}

// TestLadderFooterReadsTheDocument pins that the page's four footer readings are
// the document's summary, not a second computation.
func TestLadderFooterReadsTheDocument(t *testing.T) {
	pct := func(v float64) *float64 { return &v }
	count := func(v int) *int { return &v }
	panel := &ladderPanel{have: true}
	panel.ladder = domain.StockLimitLadder{
		Status: domain.StockLimitOK,
		Metrics: domain.StockLimitMetrics{
			LimitCount: 45, PreviousCount: count(40), MaxLevel: count(5),
			PromotedCount: count(12), Rate: pct(30), BrokenCount: count(8),
		},
	}
	doc := ladderdoc.Build(panel.ladder)
	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: func() { panel.footer() }, Theme: &theme})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1200, Height: 200}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	labels := map[string]bool{}
	for _, label := range driver.Snapshot().Labels {
		labels[label.Value] = true
	}
	for _, want := range []string{
		doc.Summary.Limit, doc.Summary.Previous, doc.Summary.MaxLevel,
		doc.Summary.Rate, doc.Summary.Promoted, doc.Summary.Broken,
	} {
		if !labels[want] {
			t.Fatalf("the footer did not paint %q (labels: %v)", want, labels)
		}
	}
}

// TestLadderExportReportsInAToast: the outcome of 以网页打开 is announced in the
// section's toast stack, success and failure with the kinds the rest of the app
// uses, instead of a caption under the toolbar that sits there until the next
// load. The path stays visible as the toast's description.
func TestLadderExportReportsInAToast(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		path   string
		title  string
		detail string
		kind   ui.ToastKind
	}{
		{name: "success", path: `C:\Temp\ladder.html`, title: "已以网页打开", detail: `C:\Temp\ladder.html`, kind: ui.ToastSuccess},
		{name: "failure", err: errors.New("浏览器打不开"), title: "以网页打开失败：浏览器打不开", kind: ui.ToastError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			panel := newLadderPanel(nil)
			panel.have = true
			panel.toaster = &ui.Toaster{}
			panel.date = todayYMD()
			panel.ladder = domain.StockLimitLadder{Status: domain.StockLimitOK, Date: panel.date}
			panel.setExporter(func(domain.StockLimitLadder) (string, error) { return tc.path, tc.err })

			theme := ui.LightTheme()
			page := ui.NewPage(ui.PageConfig{Theme: &theme, View: func() {
				panel.ensureOpen()
				ui.Toasts(panel.toaster)
			}})
			driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 960, Height: 620}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(driver.Close)

			panel.openPage()
			for i := 0; i < 100 && panel.openKey != nil; i++ {
				if err := driver.Paint(); err != nil {
					t.Fatal(err)
				}
				if err := driver.Advance(10 * time.Millisecond); err != nil {
					t.Fatal(err)
				}
			}
			if panel.openKey != nil {
				t.Fatal("the browser export did not settle")
			}
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}

			toasts := panel.toaster.GetToasts()
			if len(toasts) != 1 {
				t.Fatalf("toasts = %d, want one for the export", len(toasts))
			}
			if got := toasts[0].Kind; got != tc.kind {
				t.Fatalf("toast kind = %v, want %v", got, tc.kind)
			}
			if !hasSnapshotText(driver, tc.title) {
				t.Fatalf("the toast did not paint %q (texts: %v)", tc.title, snapshotTexts(driver))
			}
			if tc.detail != "" && !hasSnapshotText(driver, tc.detail) {
				t.Fatalf("the toast did not paint the path %q (texts: %v)", tc.detail, snapshotTexts(driver))
			}
		})
	}
}
