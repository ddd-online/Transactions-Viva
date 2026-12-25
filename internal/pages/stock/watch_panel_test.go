package stock

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/components/layout"
	"transactions/internal/domain"
	"transactions/internal/pages/pagetest"
	"transactions/internal/stockquote"
)

// watchTestRepo answers the 观察 page's seam over memory: the list, the notes
// keyed by the stock, the account picture the 持仓中 mark reads, and the writes.
type watchTestRepo struct {
	watches   []domain.StockWatch
	groups    []domain.StockWatchGroup
	notes     map[string][]domain.StockWatchNote
	positions []domain.StockPosition
	trades    []domain.StockTrade
	failOn    string
}

func newWatchTestRepo() *watchTestRepo {
	return &watchTestRepo{notes: map[string][]domain.StockWatchNote{}}
}

// seed puts a watched stock on the list without going through the page.
func (r *watchTestRepo) seed(code, name, reason string, addedAt int64, refPrice *int64) {
	r.watches = append(r.watches, domain.StockWatch{
		ID: "w-" + code, AccountID: "acc", StockCode: code, StockName: name,
		Reason: reason, RefPriceMilli: refPrice, AddedAt: addedAt,
	})
}

func (r *watchTestRepo) StockWatches(context.Context, string) ([]domain.StockWatch, error) {
	if r.failOn == "list" {
		return nil, errors.New("读取失败")
	}
	out := make([]domain.StockWatch, len(r.watches))
	copy(out, r.watches)
	sort.SliceStable(out, func(i, j int) bool { return out[i].AddedAt > out[j].AddedAt })
	for index := range out {
		notes := r.notes[out[index].StockCode]
		out[index].NoteCount = len(notes)
		out[index].LastNoteDate = ""
		for _, note := range notes {
			if note.NoteDate > out[index].LastNoteDate {
				out[index].LastNoteDate = note.NoteDate
			}
		}
	}
	return out, nil
}

func (r *watchTestRepo) StockPositions(context.Context, string) ([]domain.StockPosition, error) {
	return append([]domain.StockPosition(nil), r.positions...), nil
}

func (r *watchTestRepo) StockTrades(context.Context, string) ([]domain.StockTrade, error) {
	return append([]domain.StockTrade(nil), r.trades...), nil
}

func (r *watchTestRepo) StockWatchNotes(_ context.Context, _ string, code string) ([]domain.StockWatchNote, error) {
	notes := append([]domain.StockWatchNote(nil), r.notes[code]...)
	sort.Slice(notes, func(i, j int) bool { return notes[i].NoteDate > notes[j].NoteDate })
	return notes, nil
}

func (r *watchTestRepo) AddStockWatch(_ context.Context, _ string, code, name, reason, groupName string, refPrice *int64) (domain.StockWatch, error) {
	for _, watch := range r.watches {
		if watch.StockCode == code {
			return domain.StockWatch{}, errors.New("这只股票已经在观察里")
		}
	}
	groupID := ""
	if groupName != "" {
		groupID = r.ensureGroup(groupName)
	}
	watch := domain.StockWatch{
		ID: "w-" + code, AccountID: "acc", StockCode: code, StockName: name,
		Reason: reason, GroupID: groupID, GroupName: groupName,
		RefPriceMilli: refPrice, AddedAt: time.Now().Unix(),
	}
	r.watches = append(r.watches, watch)
	return watch, nil
}

// SetStockWatchTags rewrites one row's tags, the way the store does.
func (r *watchTestRepo) SetStockWatchTags(_ context.Context, _, code string, tags []string) error {
	for index := range r.watches {
		if r.watches[index].StockCode == code {
			r.watches[index].Tags = append([]string(nil), tags...)
			return nil
		}
	}
	return errors.New("这只股票不在观察里")
}

// ensureGroup finds a group by name or makes it, the way the store does.
func (r *watchTestRepo) ensureGroup(name string) string {
	for _, group := range r.groups {
		if group.Name == name {
			return group.ID
		}
	}
	group := domain.StockWatchGroup{ID: "g-" + name, AccountID: "acc", Name: name, CreatedAt: time.Now().Unix()}
	r.groups = append(r.groups, group)
	return group.ID
}

func (r *watchTestRepo) StockWatchGroups(context.Context, string) ([]domain.StockWatchGroup, error) {
	return append([]domain.StockWatchGroup(nil), r.groups...), nil
}

func (r *watchTestRepo) MoveStockWatch(_ context.Context, _ string, code, groupID string) error {
	for index := range r.watches {
		if r.watches[index].StockCode == code {
			r.watches[index].GroupID = groupID
			r.watches[index].GroupName = ""
			for _, group := range r.groups {
				if group.ID == groupID {
					r.watches[index].GroupName = group.Name
				}
			}
			return nil
		}
	}
	return errors.New("这只股票不在观察里")
}

func (r *watchTestRepo) RenameStockWatchGroup(_ context.Context, _ string, groupID, name string) (domain.StockWatchGroup, error) {
	for index := range r.groups {
		if r.groups[index].ID != groupID {
			continue
		}
		r.groups[index].Name = name
		return r.groups[index], nil
	}
	return domain.StockWatchGroup{}, errors.New("分组不存在")
}

func (r *watchTestRepo) DeleteStockWatchGroup(_ context.Context, _ string, groupID string) error {
	for index := range r.groups {
		if r.groups[index].ID != groupID {
			continue
		}
		r.groups = append(r.groups[:index], r.groups[index+1:]...)
		for watch := range r.watches {
			if r.watches[watch].GroupID == groupID {
				r.watches[watch].GroupID, r.watches[watch].GroupName = "", ""
			}
		}
		return nil
	}
	return errors.New("分组不存在")
}

func (r *watchTestRepo) UpdateStockWatchReason(_ context.Context, _ string, code, reason string) error {
	for index := range r.watches {
		if r.watches[index].StockCode == code {
			r.watches[index].Reason = reason
			return nil
		}
	}
	return errors.New("这只股票不在观察里")
}

func (r *watchTestRepo) UpdateStockWatchGainStart(_ context.Context, _ string, code, date string, price int64) error {
	for index := range r.watches {
		if r.watches[index].StockCode == code {
			r.watches[index].GainStartDate = date
			r.watches[index].GainStartPriceMilli = &price
			return nil
		}
	}
	return errors.New("这只股票不在观察里")
}

func (r *watchTestRepo) RemoveStockWatch(_ context.Context, _ string, code string) error {
	for index := range r.watches {
		if r.watches[index].StockCode != code {
			continue
		}
		r.watches = append(r.watches[:index], r.watches[index+1:]...)
		delete(r.notes, code)
		return nil
	}
	return errors.New("这只股票不在观察里")
}

func (r *watchTestRepo) SaveStockWatchNote(_ context.Context, _ string, code, date, text string) (domain.StockWatchNote, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		for index, note := range r.notes[code] {
			if note.NoteDate == date {
				r.notes[code] = append(r.notes[code][:index], r.notes[code][index+1:]...)
				break
			}
		}
		return domain.StockWatchNote{}, nil
	}
	for index := range r.notes[code] {
		if r.notes[code][index].NoteDate == date {
			r.notes[code][index].Text = text
			return r.notes[code][index], nil
		}
	}
	note := domain.StockWatchNote{ID: fmt.Sprintf("n-%s-%s", code, date), AccountID: "acc", StockCode: code, NoteDate: date, Text: text}
	r.notes[code] = append(r.notes[code], note)
	return note, nil
}

// MoveStockWatchNote re-dates one day's note, keeping the text it was moved
// with; a day that already has a note refuses, the way the store does.
func (r *watchTestRepo) MoveStockWatchNote(_ context.Context, _ string, code, from, to, text string) error {
	for index, note := range r.notes[code] {
		if note.NoteDate != from {
			continue
		}
		for _, other := range r.notes[code] {
			if other.NoteDate == to {
				return errors.New("那天已经有观察笔记了，换一天再改")
			}
		}
		r.notes[code][index].NoteDate = to
		r.notes[code][index].Text = strings.TrimSpace(text)
		return nil
	}
	return errors.New("这一天的观察笔记不存在")
}

func (r *watchTestRepo) DeleteStockWatchNote(_ context.Context, _ string, code, date string) error {
	for index, note := range r.notes[code] {
		if note.NoteDate == date {
			r.notes[code] = append(r.notes[code][:index], r.notes[code][index+1:]...)
			return nil
		}
	}
	return errors.New("这一天的观察笔记不存在")
}

// newWatchTestPanel builds the panel over a fake, with one account active and
// two watched stocks.
func newWatchTestPanel(t *testing.T, repo *watchTestRepo) *watchPanel {
	t.Helper()
	accounts := newAccountStore()
	accounts.reset([]domain.StockAccount{{ID: "acc", Name: "主账户"}})
	feed := newQuoteFeed(nil)
	p := newWatchPanel(accounts, feed)
	p.setRepository(repo)
	return p
}

// newWatchDriver opens the panel in a window of the content area's size.
func newWatchDriver(t *testing.T, p *watchPanel) *app.Driver {
	t.Helper()
	page := ui.NewPage(ui.PageConfig{View: p.View})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 749, Height: 580}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	return driver
}

func watchSnapshotTexts(driver *app.Driver) []string {
	snapshot := driver.Snapshot()
	values := make([]string, len(snapshot.Texts))
	for index, text := range snapshot.Texts {
		values[index] = text.Value
	}
	return values
}

func watchShows(driver *app.Driver, want string) bool {
	for _, value := range watchSnapshotTexts(driver) {
		if strings.Contains(value, want) {
			return true
		}
	}
	return false
}

func TestWatchListsTheAccountStocks(t *testing.T) {
	repo := newWatchTestRepo()
	ref := int64(1_720_300)
	repo.seed("600519", "贵州茅台", "等回踩五日线", time.Now().Add(-3*24*time.Hour).Unix(), &ref)
	repo.seed("000001", "平安银行", "", time.Now().Unix(), nil)
	repo.watches[0].Tags = []string{"等突破"}
	repo.notes["600519"] = []domain.StockWatchNote{{ID: "n1", StockCode: "600519", NoteDate: domain.Today(), Text: "今天缩量站上五日线"}}
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	// The card's last line is its 观察标签, not the age and note metadata it
	// used to carry.
	for _, want := range []string{"观察中", "2 只", "贵州茅台", "600519", "等突破", "观察笔记", "写今日"} {
		if !watchShows(driver, want) {
			t.Fatalf("the watch screen is missing %q: %v", want, watchSnapshotTexts(driver))
		}
	}
	// The newest stock is chosen on entry, and its notes are the ones shown.
	if p.selected != "000001" {
		t.Fatalf("selected = %q, want the newest stock", p.selected)
	}
	pagetest.Click(t, driver, "贵州茅台 600519")
	if p.selected != "600519" || !watchShows(driver, "今天缩量站上五日线") || !watchShows(driver, "等回踩五日线") {
		t.Fatalf("choosing a card did not show its reason and note: selected %q", p.selected)
	}
	if !watchShows(driver, "自起始") {
		t.Fatal("the header lost the since-start reading")
	}
}

// TestWatchHeaderShowsTheJoinedDate: the facts line names the local day the
// stock joined, year included (加入 2026-12-02), not how many days it has been
// on the list. A stock with no join time says so instead of guessing today.
func TestWatchHeaderShowsTheJoinedDate(t *testing.T) {
	repo := newWatchTestRepo()
	added := time.Date(2026, 12, 2, 10, 30, 0, 0, time.Local).Unix()
	repo.seed("600519", "贵州茅台", "", added, nil)
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	if !watchShows(driver, "加入 2026-12-02") {
		t.Fatalf("the header shows no joined date: %v", watchSnapshotTexts(driver))
	}
	if got := watchJoined(0); got != "加入时间未知" {
		t.Fatalf("watchJoined(0) = %q, want the unknown state", got)
	}
}

// TestWatchMarksAHeldStock: 观察与持仓互不排斥, so a watched stock the account
// still holds wears 持仓中 — on its card, and on the header while it is chosen.
func TestWatchMarksAHeldStock(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Add(-time.Hour).Unix(), nil)
	repo.seed("000001", "平安银行", "", time.Now().Unix(), nil)
	repo.positions = []domain.StockPosition{{StockCode: "600519", StockName: "贵州茅台", Quantity: 100}}
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	count := func() (seen int) {
		for _, text := range watchSnapshotTexts(driver) {
			if text == "持仓中" {
				seen++
			}
		}
		return seen
	}

	// The newest stock is chosen on entry, so only the held card marks itself.
	if got := count(); got != 1 {
		t.Fatalf("持仓中 paints %d times, want the held card's one", got)
	}
	pagetest.Click(t, driver, "贵州茅台 600519 持仓中")
	if got := count(); got != 2 {
		t.Fatalf("the chosen held stock marks %d times, want its card and header", got)
	}
}

// TestWatchHeldNameIsRedAndOpensItsPosition: a held stock's name is red, and a
// press on the name is the way to that stock's 持仓 detail — the rest of the
// card still chooses the watch.
func TestWatchHeldNameIsRedAndOpensItsPosition(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Unix(), nil)
	repo.positions = []domain.StockPosition{{StockCode: "600519", Quantity: 100}}
	p := newWatchTestPanel(t, repo)
	var opened string
	p.onOpenPosition = func(code string) { opened = code }

	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: p.View, Theme: &theme})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 749, Height: 580}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	red := false
	for _, text := range driver.Snapshot().Texts {
		if text.Value == "贵州茅台" && text.Style.Color == theme.Danger {
			red = true
		}
	}
	if !red {
		t.Fatalf("the held stock's name is not red: %v", watchSnapshotTexts(driver))
	}
	hit, ok := pagetest.FindHit(driver, func(hit gfx.Hit) bool {
		return hit.Label == "查看持仓 贵州茅台"
	})
	if !ok {
		t.Fatal("the held stock's name is not a control")
	}
	if err := driver.Move(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if driver.Snapshot().Hovered != hit.ID {
		t.Fatal("hovering the held name did not hover its control")
	}
	if driver.Snapshot().Cursor != app.CursorArrow {
		t.Fatalf("the held name asks for cursor %v, want the arrow", driver.Snapshot().Cursor)
	}
	wash := false
	for _, primitive := range driver.Snapshot().Primitives {
		if primitive.Kind == app.RectanglePrimitive && primitive.Color == theme.Hover &&
			primitive.Bounds == hit.Bounds {
			wash = true
			break
		}
	}
	if !wash {
		t.Fatal("hovering the held name painted no wash behind it")
	}
	pagetest.Click(t, driver, "查看持仓 贵州茅台")
	if opened != "600519" {
		t.Fatalf("the name opened %q, want the held stock's code", opened)
	}
}

func TestWatchAddsThroughTheDrawer(t *testing.T) {
	repo := newWatchTestRepo()
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.Click(t, driver, "添加观察")
	pagetest.Click(t, driver, "股票代码")
	driver.Type("600519")
	pagetest.Click(t, driver, "股票名称")
	driver.Type("贵州茅台")
	pagetest.Click(t, driver, "添加")
	if err := driver.Advance(50 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if len(repo.watches) != 1 || repo.watches[0].StockCode != "600519" || repo.watches[0].StockName != "贵州茅台" {
		t.Fatalf("watches = %+v", repo.watches)
	}
	if p.selected != "600519" {
		t.Fatalf("selected = %q, want the stock just added", p.selected)
	}
	// Adding selects the stock and leaves the screen on it, but does not push
	// today's note over it: the note opens when 写今日 asks for it.
	if p.note.open {
		t.Fatalf("the note dialog opened on add: %v on %q", p.note.open, p.noteDate)
	}
	pagetest.Click(t, driver, "写今日")
	if !p.note.open || p.noteDate != domain.Today() {
		t.Fatalf("写今日 did not open today's note: %v on %q", p.note.open, p.noteDate)
	}
	pagetest.Click(t, driver, "观察笔记")
	driver.Type("缩量回踩，等站回十日线")
	pagetest.Click(t, driver, "保存")
	if err := driver.Advance(50 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if len(repo.notes["600519"]) != 1 || repo.notes["600519"][0].Text != "缩量回踩，等站回十日线" {
		t.Fatalf("notes = %+v", repo.notes["600519"])
	}
	if p.note.open {
		t.Fatal("the dialog stayed open after saving")
	}
}

// TestWatchFillsTheCodeFromTheName: the dialog's two fields fill each other. A
// name typed by hand resolves to its code, so the stock can be added without
// knowing the code, and the name stays exactly as typed.
func TestWatchFillsTheCodeFromTheName(t *testing.T) {
	repo := newWatchTestRepo()
	accounts := newAccountStore()
	accounts.reset([]domain.StockAccount{{ID: "acc", Name: "主账户"}})
	feed := newQuoteFeed(watchTestQuotes{
		quotes:  map[string]domain.StockQuote{"600519": {LatestPrice: 1_720_300, PrevClose: 1_700_000}},
		names:   map[string]string{"600519": "贵州茅台"},
		matches: map[string][]stockquote.Match{"茅台": {{Code: "600519", Name: "贵州茅台"}}},
	})
	p := newWatchPanel(accounts, feed)
	p.setRepository(repo)
	driver := newWatchDriver(t, p)

	pagetest.Click(t, driver, "添加观察")
	pagetest.Click(t, driver, "股票名称")
	driver.Type("茅台")
	pagetest.Wait(t, driver, "the name to resolve to its code", func() bool {
		return p.addPair.code == "600519"
	})
	if p.addPair.code != "600519" {
		t.Fatalf("code = %q, want the one the name resolved to", p.addPair.code)
	}
	if p.addPair.name != "茅台" {
		t.Fatalf("name = %q, want it left alone", p.addPair.name)
	}
	pagetest.Click(t, driver, "添加")
	pagetest.Advance(t, driver, 50*time.Millisecond)
	if len(repo.watches) != 1 || repo.watches[0].StockCode != "600519" || repo.watches[0].StockName != "茅台" {
		t.Fatalf("watches = %+v", repo.watches)
	}
}

// TestWatchKeepsTheCodeTypedByHand: a code someone wrote is theirs; the name
// fills a code only while the field is empty or still holds what a name found.
func TestWatchKeepsTheCodeTypedByHand(t *testing.T) {
	repo := newWatchTestRepo()
	accounts := newAccountStore()
	accounts.reset([]domain.StockAccount{{ID: "acc", Name: "主账户"}})
	feed := newQuoteFeed(watchTestQuotes{
		names:   map[string]string{"600000": "浦发银行"},
		matches: map[string][]stockquote.Match{"茅台": {{Code: "600519", Name: "贵州茅台"}}},
	})
	p := newWatchPanel(accounts, feed)
	p.setRepository(repo)
	driver := newWatchDriver(t, p)

	pagetest.Click(t, driver, "添加观察")
	pagetest.Click(t, driver, "股票代码")
	driver.Type("600000")
	pagetest.Advance(t, driver, 50*time.Millisecond)
	pagetest.Click(t, driver, "股票名称")
	driver.Type("茅台")
	pagetest.Advance(t, driver, 50*time.Millisecond)
	if p.addPair.code != "600000" {
		t.Fatalf("code = %q, want the one typed by hand", p.addPair.code)
	}
}

// TestWatchAddDialogStacksTheCodeAndName: 添加观察 asks for the code and the name
// as two rows, each field under its own label, and explains nothing above them.
func TestWatchAddDialogStacksTheCodeAndName(t *testing.T) {
	p := newWatchTestPanel(t, newWatchTestRepo())
	driver := newWatchDriver(t, p)
	pagetest.Click(t, driver, "添加观察")

	code := positionsTestBounds(t, driver, "股票代码")
	name := positionsTestBounds(t, driver, "股票名称")
	if name.Y < code.Y+code.Height {
		t.Fatalf("股票名称 is at %v, not below 股票代码 at %v", name, code)
	}
	if name.X != code.X || name.Width != code.Width {
		t.Fatalf("股票代码 %v and 股票名称 %v are not one column", code, name)
	}
	if watchShows(driver, "放进观察的股票不用先买") {
		t.Fatal("the dialog still explains itself above the fields")
	}
}

// TestWatchNoteDateKeepsItsColumn: a note row's date is a fixed column. A long
// note ellipsizes; it must not borrow from the date, whose last digit then
// clips into a mark that reads as a stray character beside the day.
func TestWatchNoteDateKeepsItsColumn(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Unix(), nil)
	repo.notes["600519"] = []domain.StockWatchNote{{
		NoteDate: "2026-12-03",
		Text:     strings.Repeat("缩量回踩，等站回十日线。", 20),
	}}
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	width, found := float32(0), false
	for _, text := range driver.Snapshot().Texts {
		if text.Value == "2026-12-03" {
			width, found = text.Bounds.Width, true
		}
	}
	if !found {
		t.Fatal("the note row did not paint its date")
	}
	if width != watchNoteDateWidth {
		t.Fatalf("date column = %.2f, want %.2f", width, watchNoteDateWidth)
	}
}

// TestWatchTagsAreTypedInTheDetail: the detail's 观察标签 field is where names
// are entered — Enter adds one, its × removes it, and the card shows the same
// set.
func TestWatchTagsAreTypedInTheDetail(t *testing.T) {
	repo := newWatchTestRepo()
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.Click(t, driver, "添加观察")
	pagetest.Click(t, driver, "股票代码")
	driver.Type("600519")
	pagetest.Click(t, driver, "股票名称")
	driver.Type("贵州茅台")
	pagetest.Click(t, driver, "添加")
	if err := driver.Advance(50 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if len(repo.watches) != 1 || len(repo.watches[0].Tags) != 0 {
		t.Fatalf("a new watch already has tags: %+v", repo.watches)
	}

	pagetest.Click(t, driver, "观察标签")
	driver.Type("高标")
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := repo.watches[0].Tags; len(got) != 1 || got[0] != "高标" {
		t.Fatalf("tags after typing one = %v", got)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !watchShows(driver, "高标") {
		t.Fatal("the card does not paint the tag")
	}

	driver.Type("中军")
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := repo.watches[0].Tags; len(got) != 2 || got[1] != "中军" {
		t.Fatalf("tags after typing two = %v", got)
	}

	pagetest.Click(t, driver, "删除标签 高标")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := repo.watches[0].Tags; len(got) != 1 || got[0] != "中军" {
		t.Fatalf("tags after removing one = %v", got)
	}
}

// TestWatchTagRefusalSaysWhy: a name the field refuses gets the rule that
// refused it under the field — too long, already on the stock, or the list is
// full — and editing the name takes the sentence away.
func TestWatchTagRefusalSaysWhy(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Unix(), nil)
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.Click(t, driver, "观察标签")
	driver.Type("一二三四五六七八九")
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !watchShows(driver, "单个观察标签最多 8 个字") {
		t.Fatalf("no reason for the refused name: %v", watchSnapshotTexts(driver))
	}

	// Replacing the long name with a short one takes the sentence away and the
	// tag goes in.
	if err := driver.SelectText(0, 9); err != nil {
		t.Fatal(err)
	}
	driver.Type("高标")
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if watchShows(driver, "单个观察标签最多 8 个字") {
		t.Fatal("the refusal sentence stayed after the name was edited")
	}
	if got := repo.watches[0].Tags; len(got) != 1 || got[0] != "高标" {
		t.Fatalf("tags = %v", got)
	}

	// A name already on the stock has its own sentence.
	driver.Type("高标")
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !watchShows(driver, "这个标签已经在这只股票上了") {
		t.Fatalf("no duplicate sentence: %v", watchSnapshotTexts(driver))
	}

	// So does a full list.
	if err := driver.SelectText(0, 2); err != nil {
		t.Fatal(err)
	}
	driver.Type("新标签")
	full := make([]string, 0, domain.StockWatchTagLimit)
	for index := 0; index < domain.StockWatchTagLimit; index++ {
		full = append(full, fmt.Sprintf("标签%d", index))
	}
	repo.watches[0].Tags = full
	p.Reload()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if watchShows(driver, "这个标签已经在这只股票上了") {
		t.Fatal("the duplicate sentence stayed after the name was edited")
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !watchShows(driver, "最多 20 个观察标签") {
		t.Fatalf("no sentence for a full list: %v", watchSnapshotTexts(driver))
	}
}

// TestWatchRailAlignsItsRightEdges: the group's count and the cards' codes end on
// the same line, the one the 16 px header inset draws.
func TestWatchRailAlignsItsRightEdges(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Unix(), nil)
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	var groupRight, codeRight float32
	for _, text := range driver.Snapshot().Texts {
		switch {
		case text.Value == "1 只" && text.Bounds.X > 200:
			groupRight = text.Bounds.X + text.Bounds.Width
		case text.Value == "600519" && text.Bounds.X < 300:
			codeRight = text.Bounds.X + text.Bounds.Width
		}
	}
	if groupRight == 0 || codeRight == 0 {
		t.Fatalf("group count %v or card code %v is not painted", groupRight, codeRight)
	}
	if diff := groupRight - codeRight; diff < -0.5 || diff > 0.5 {
		t.Fatalf("the group count ends at %.1f and the card code at %.1f", groupRight, codeRight)
	}
}

func TestWatchEmptyStateInvitesTheFirstAdd(t *testing.T) {
	repo := newWatchTestRepo()
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)
	for _, want := range []string{"还没有观察的股票", "在持仓、已清仓或明细里右键一只股票", "添加观察"} {
		if !watchShows(driver, want) {
			t.Fatalf("the empty state is missing %q", want)
		}
	}
}

func TestWatchFitsTheMinimumWindow(t *testing.T) {
	repo := newWatchTestRepo()
	ref := int64(1_720_300)
	repo.seed("600519", "贵州茅台", "等回踩五日线，站上就走", time.Now().Unix(), &ref)
	repo.watches[0].Tags = []string{"等突破", "低吸", "长线观察"}
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)
	snapshot := driver.Snapshot()
	for _, text := range snapshot.Texts {
		if text.Bounds.X < -0.5 || text.Bounds.X+text.Bounds.Width > float32(snapshot.Width)+0.5 {
			t.Fatalf("%q is painted at %v, outside the %v frame", text.Value, text.Bounds, snapshot.Width)
		}
	}
	// The rail keeps its 280 px and gives the detail the rest of the frame.
	for _, hit := range snapshot.Hits {
		if hit.Label != "贵州茅台 600519" {
			continue
		}
		if hit.Bounds.X < 0 || hit.Bounds.Width > layout.RailWidth {
			t.Fatalf("the card is %v wide, wider than the rail's %.0f", hit.Bounds.Width, layout.RailWidth)
		}
		return
	}
	t.Fatal("the card registered no hit")
}

// watchTestQuotes answers the quote source: one price per code, the names, and
// the ranked matches of a typed name.
type watchTestQuotes struct {
	quotes  map[string]domain.StockQuote
	names   map[string]string
	matches map[string][]stockquote.Match
	closes  map[string]stockquote.DayClose
}

func (q watchTestQuotes) Quotes(_ context.Context, codes []string) (map[string]domain.StockQuote, error) {
	out := map[string]domain.StockQuote{}
	for _, code := range codes {
		if quote, ok := q.quotes[code]; ok {
			out[code] = quote
		}
	}
	return out, nil
}

func (q watchTestQuotes) Search(_ context.Context, name string) ([]stockquote.Match, error) {
	return q.matches[name], nil
}

func (q watchTestQuotes) Name(_ context.Context, code string) (string, error) {
	return q.names[code], nil
}

func (q watchTestQuotes) CloseOn(_ context.Context, code, date string) (stockquote.DayClose, bool) {
	close, ok := q.closes[code+"|"+date]
	return close, ok
}

// TestWatchRecordsThePriceItWasAddedAt: the price the stock traded at when it
// joined is what the default 自起始 reading measures from, so the dialog asks
// the source for it while the person is still filling the form.
func TestWatchRecordsThePriceItWasAddedAt(t *testing.T) {
	repo := newWatchTestRepo()
	accounts := newAccountStore()
	accounts.reset([]domain.StockAccount{{ID: "acc", Name: "主账户"}})
	feed := newQuoteFeed(watchTestQuotes{
		quotes: map[string]domain.StockQuote{"600519": {LatestPrice: 1_720_300, PrevClose: 1_700_000}},
		names:  map[string]string{"600519": "贵州茅台"},
	})
	p := newWatchPanel(accounts, feed)
	p.setRepository(repo)
	driver := newWatchDriver(t, p)

	p.openAdd()
	p.addPair.code = "600519"
	pagetest.Wait(t, driver, "the reference price", func() bool {
		return p.addQuoteDone == "600519" && p.addQuoteRef != nil
	})
	if p.addQuoteDone != "600519" || p.addQuoteRef == nil || *p.addQuoteRef != 1_720_300 {
		t.Fatalf("reference price = %v (done %q)", p.addQuoteRef, p.addQuoteDone)
	}
	p.submitAdd()
	if len(repo.watches) != 1 || repo.watches[0].RefPriceMilli == nil || *repo.watches[0].RefPriceMilli != 1_720_300 {
		t.Fatalf("watches = %+v", repo.watches)
	}
}

// TestWatchGainStartUsesTheChosenDateClose: a card's percentage is read from
// the chosen start day's close, not from the price it joined at, and the detail
// names that day.
func TestWatchGainStartUsesTheChosenDateClose(t *testing.T) {
	repo := newWatchTestRepo()
	ref := int64(1_000_000)
	start := int64(1_100_000)
	repo.seed("600519", "贵州茅台", "", time.Now().Add(-4*24*time.Hour).Unix(), &ref)
	repo.watches[0].GainStartDate, repo.watches[0].GainStartPriceMilli = "2026-12-01", &start
	p := newWatchTestPanel(t, repo)
	p.feed.quotes = map[string]domain.StockQuote{
		"600519": {LatestPrice: 1_210_000, PrevClose: 1_210_000},
	}
	driver := newWatchDriver(t, p)

	if !watchShows(driver, "自起始") || !watchShows(driver, "起始 2026-12-01") {
		t.Fatalf("the screen does not name the gain start: %v", watchSnapshotTexts(driver))
	}
	if !watchShows(driver, "+10.00%") {
		t.Fatalf("the gain is not read from the start close: %v", watchSnapshotTexts(driver))
	}
	if watchShows(driver, "+21.00%") {
		t.Fatal("the gain still reads from the joined price")
	}
	if !pagetest.HasControl(driver, "改起始日") {
		t.Fatal("the detail has no way to change the gain start")
	}
}

// TestWatchSetsGainStartFromTheCardMenu: the card menu opens the start-day
// dialog, the chosen day's close is read before 保存 is allowed, and the new
// anchor is saved and shown on the card.
func TestWatchSetsGainStartFromTheCardMenu(t *testing.T) {
	repo := newWatchTestRepo()
	ref := int64(1_000_000)
	repo.seed("600519", "贵州茅台", "", time.Now().Unix(), &ref)
	accounts := newAccountStore()
	accounts.reset([]domain.StockAccount{{ID: "acc", Name: "主账户"}})
	today := time.Now()
	want := today.AddDate(0, 0, -2).Format(domain.DiaryDateLayout)
	feed := newQuoteFeed(watchTestQuotes{
		quotes: map[string]domain.StockQuote{
			"600519": {LatestPrice: 1_200_000, PrevClose: 1_100_000},
		},
		names: map[string]string{"600519": "贵州茅台"},
		closes: map[string]stockquote.DayClose{
			"600519|" + want: {Date: want, PriceMilli: 1_100_000},
		},
	})
	p := newWatchPanel(accounts, feed)
	p.setRepository(repo)
	driver := newWatchDriver(t, p)
	p.feed.quotes = map[string]domain.StockQuote{
		"600519": {LatestPrice: 1_200_000, PrevClose: 1_100_000},
	}

	pagetest.RightClickText(t, driver, "贵州茅台")
	pagetest.Click(t, driver, "设置涨幅起始日期")
	if !p.gainStart.open || p.gainDate != watchAddedDate(repo.watches[0].AddedAt) {
		t.Fatalf("the start-day dialog did not open on the joined day: open %v date %q", p.gainStart.open, p.gainDate)
	}
	picked := pickWatchDay(t, driver, p.gainDate, 2)
	if picked != want {
		t.Fatalf("picked = %q, want %q", picked, want)
	}
	pagetest.Wait(t, driver, "the chosen day's close", func() bool {
		return p.gainReady() && p.gainPrice != nil
	})
	if !p.gainReady() || p.gainPrice == nil || *p.gainPrice != 1_100_000 {
		t.Fatalf("the chosen day's close was not read: ready %v price %v", p.gainReady(), p.gainPrice)
	}
	pagetest.Click(t, driver, "保存")
	driver.Paint()
	if p.gainStart.open {
		t.Fatal("保存 left the dialog open")
	}
	if repo.watches[0].GainStartDate != want || repo.watches[0].GainStartPriceMilli == nil ||
		*repo.watches[0].GainStartPriceMilli != 1_100_000 {
		t.Fatalf("saved start = %q %v", repo.watches[0].GainStartDate, repo.watches[0].GainStartPriceMilli)
	}
	if !watchShows(driver, "起始 "+want) || !watchShows(driver, "+9.09%") {
		t.Fatalf("the screen did not re-anchor: %v", watchSnapshotTexts(driver))
	}
}

// TestWatchDoesNotLendAPriceToAnotherCode: the fetched price belongs to the code
// it was fetched for; typing a second code before its own answer arrives must
// not write the first code's price.
func TestWatchDoesNotLendAPriceToAnotherCode(t *testing.T) {
	repo := newWatchTestRepo()
	accounts := newAccountStore()
	accounts.reset([]domain.StockAccount{{ID: "acc", Name: "主账户"}})
	feed := newQuoteFeed(watchTestQuotes{
		quotes: map[string]domain.StockQuote{"600519": {LatestPrice: 1_720_300}},
		names:  map[string]string{"600519": "贵州茅台"},
	})
	p := newWatchPanel(accounts, feed)
	p.setRepository(repo)
	driver := newWatchDriver(t, p)

	p.openAdd()
	p.addPair.code = "600519"
	driver.Paint()
	pagetest.Advance(t, driver, 50*time.Millisecond)
	if p.addQuoteRef == nil {
		t.Fatal("the first code's price was not fetched")
	}
	p.addPair.code = "000001"
	p.addPair.name = "平安银行"
	p.submitAdd()
	if len(repo.watches) != 1 {
		t.Fatalf("watches = %+v", repo.watches)
	}
	if repo.watches[0].RefPriceMilli != nil {
		t.Fatalf("the second code borrowed the first code's price %v", *repo.watches[0].RefPriceMilli)
	}
}

// TestWatchRemovingSelectsTheNextOne: the list is newest first, so the stock
// below the removed one is the next older watch; removing the last one falls
// back to the one above.
func TestWatchRemovingSelectsTheNextOne(t *testing.T) {
	repo := newWatchTestRepo()
	now := time.Now()
	repo.seed("600519", "贵州茅台", "", now.Add(-1*time.Hour).Unix(), nil)
	repo.seed("300750", "宁德时代", "", now.Add(-2*time.Hour).Unix(), nil)
	repo.seed("000001", "平安银行", "", now.Add(-3*time.Hour).Unix(), nil)
	p := newWatchTestPanel(t, repo)
	if p.selected != "600519" {
		t.Fatalf("selected = %q, want the newest", p.selected)
	}

	// Choosing the middle card and removing it still lands on the next one down,
	// not on the newest.
	p.selectWatch("300750")
	p.removeCode, p.removeCount = "300750", 0
	p.confirmRemove()
	if p.selected != "000001" {
		t.Fatalf("after removing the middle, selected = %q, want the next one", p.selected)
	}
	p.removeCode, p.removeCount = "600519", 0
	p.confirmRemove()
	if p.selected != "000001" {
		t.Fatalf("after removing the first, selected = %q", p.selected)
	}
	p.removeCode, p.removeCount = "000001", 0
	p.confirmRemove()
	if p.selected != "" || len(p.watches) != 0 {
		t.Fatalf("after removing everything, selected = %q, watches %d", p.selected, len(p.watches))
	}
}

// TestWatchBackfillsAPastDayWhileTodayIsWritten: 写今日 is today's note, but the
// dialog's date field still reaches a day before it — otherwise a day nobody
// wrote could never be filled in once today exists.
func TestWatchBackfillsAPastDayWhileTodayIsWritten(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Add(-4*24*time.Hour).Unix(), nil)
	repo.notes["600519"] = []domain.StockWatchNote{
		{ID: "n1", StockCode: "600519", NoteDate: domain.Today(), Text: "今天的判断"},
	}
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.Click(t, driver, "写今日")
	if !p.note.open || p.noteText != "今天的判断" {
		t.Fatalf("写今日 did not open today's note: %q", p.noteText)
	}
	// The date field is there even though today is written: it lists the days
	// the stock has been watched, so a missed day can be filled in.
	today := time.Now()
	backfill := today.AddDate(0, 0, -1)
	want := backfill.Format(domain.DiaryDateLayout)
	// The trigger carries the date it shows; the panel opens on that month.
	pagetest.Click(t, driver, p.noteDate)
	if backfill.Month() != today.Month() || backfill.Year() != today.Year() {
		pagetest.Click(t, driver, "上个月")
	}
	pagetest.Click(t, driver, fmt.Sprintf("%d 年 %d 月 %d 日", backfill.Year(), int(backfill.Month()), backfill.Day()))
	if p.noteDate != want {
		t.Fatalf("picked day = %q, want %q", p.noteDate, want)
	}
	if p.noteText != "" {
		t.Fatalf("a day with no note opened with %q", p.noteText)
	}
	pagetest.Click(t, driver, "观察笔记")
	driver.Type("补记：那天缩量收十字")
	pagetest.Click(t, driver, "保存")
	if len(repo.notes["600519"]) != 2 {
		t.Fatalf("notes = %+v", repo.notes["600519"])
	}
	var saved bool
	for _, note := range repo.notes["600519"] {
		if note.NoteDate == want && strings.Contains(note.Text, "补记") {
			saved = true
		}
	}
	if !saved {
		t.Fatalf("the backfilled day did not save: %+v", repo.notes["600519"])
	}
}

// pickWatchDay opens a picker's month grid and presses the day daysAgo days
// before today, returning the local date it picked.
func pickWatchDay(t *testing.T, driver *app.Driver, trigger string, daysAgo int) string {
	t.Helper()
	today := time.Now()
	want := today.AddDate(0, 0, -daysAgo)
	pagetest.Click(t, driver, trigger)
	if want.Month() != today.Month() || want.Year() != today.Year() {
		pagetest.Click(t, driver, "上个月")
	}
	pagetest.Click(t, driver, fmt.Sprintf("%d 年 %d 月 %d 日", want.Year(), int(want.Month()), want.Day()))
	return want.Format(domain.DiaryDateLayout)
}

// TestWatchRedatesAWrittenNote: a note written on the wrong day moves to another
// day instead of being retyped. 改日期 is a field in the editor's footer, so the
// pick is the move: the panel closes on the day that was pressed, the note lands
// there with its text, the day it came from is left empty, and no second window
// asks to confirm a day already chosen.
func TestWatchRedatesAWrittenNote(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Add(-4*24*time.Hour).Unix(), nil)
	repo.notes["600519"] = []domain.StockWatchNote{
		{ID: "n1", StockCode: "600519", NoteDate: domain.Today(), Text: "今天的判断"},
	}
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.Click(t, driver, "写今日")
	if !p.note.open || p.noteText != "今天的判断" {
		t.Fatalf("写今日 did not open today's note: %q", p.noteText)
	}
	want := pickWatchDay(t, driver, "改日期", 1)
	if p.note.open || p.movePick.Open {
		t.Fatalf("the move left the editor open: note %v panel %v", p.note.open, p.movePick.Open)
	}
	if p.note.error != "" {
		t.Fatalf("the move failed: %q", p.note.error)
	}
	notes := repo.notes["600519"]
	if len(notes) != 1 || notes[0].NoteDate != want || notes[0].Text != "今天的判断" {
		t.Fatalf("notes after the move = %+v", notes)
	}
	if !watchShows(driver, want) || watchShows(driver, domain.Today()) {
		t.Fatalf("the list does not show the new day: %v", watchSnapshotTexts(driver))
	}
}

// TestWatchRedateKeepsTheTextBeingTyped: the move carries what the editor holds,
// so a rewrite made just before the day changes is not thrown away with the
// panel that closed.
func TestWatchRedateKeepsTheTextBeingTyped(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Add(-4*24*time.Hour).Unix(), nil)
	repo.notes["600519"] = []domain.StockWatchNote{
		{ID: "n1", StockCode: "600519", NoteDate: domain.Today(), Text: "今天的判断"},
	}
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.Click(t, driver, "写今日")
	pagetest.Click(t, driver, "观察笔记")
	driver.Type("，补一句尾盘拉升")
	if !strings.Contains(p.noteText, "补一句尾盘拉升") {
		t.Fatalf("typing after 写今日 landed nowhere: %q", p.noteText)
	}
	want := pickWatchDay(t, driver, "改日期", 2)
	notes := repo.notes["600519"]
	if len(notes) != 1 || notes[0].NoteDate != want {
		t.Fatalf("notes after the move = %+v", notes)
	}
	if !strings.Contains(notes[0].Text, "补一句尾盘拉升") {
		t.Fatalf("the typed sentence did not travel with the note: %q", notes[0].Text)
	}
}

// TestWatchRedateRefusesADayThatIsWritten: one note per day, so a move onto a
// written day is refused in the editor instead of folding two entries into one.
func TestWatchRedateRefusesADayThatIsWritten(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Add(-4*24*time.Hour).Unix(), nil)
	repo.notes["600519"] = []domain.StockWatchNote{
		{ID: "n1", StockCode: "600519", NoteDate: domain.Today(), Text: "今天的判断"},
		{ID: "n2", StockCode: "600519", NoteDate: time.Now().AddDate(0, 0, -1).Format(domain.DiaryDateLayout), Text: "昨天的判断"},
	}
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.Click(t, driver, "写今日")
	pickWatchDay(t, driver, "改日期", 1)
	if !p.note.open || p.note.error == "" || !watchShows(driver, "那天已经有观察笔记了") {
		t.Fatalf("moving onto a written day was accepted: open %v error %q", p.note.open, p.note.error)
	}
	if len(repo.notes["600519"]) != 2 {
		t.Fatalf("the notes changed anyway: %+v", repo.notes["600519"])
	}
}

// TestWatchRemovingABackgroundCardKeepsTheChosenOne: the successor rule is for
// the card on screen; removing another one must not move the detail pane.
func TestWatchRemovingABackgroundCardKeepsTheChosenOne(t *testing.T) {
	repo := newWatchTestRepo()
	now := time.Now()
	repo.seed("600519", "贵州茅台", "", now.Add(-1*time.Hour).Unix(), nil)
	repo.seed("300750", "宁德时代", "", now.Add(-2*time.Hour).Unix(), nil)
	repo.seed("000001", "平安银行", "", now.Add(-3*time.Hour).Unix(), nil)
	p := newWatchTestPanel(t, repo)

	p.removeCode, p.removeCount = "300750", 0
	p.confirmRemove()
	if p.selected != "600519" {
		t.Fatalf("selected = %q, removing a background card moved the pane", p.selected)
	}
}

// TestWatchUnnamedStockShowsItsCodeOnce: a watch with no name yet is its code,
// and the header still copies it.
func TestWatchUnnamedStockShowsItsCodeOnce(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "", "", time.Now().Unix(), nil)
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	texts := watchSnapshotTexts(driver)
	code := 0
	for _, text := range texts {
		if text == "600519" {
			code++
		}
	}
	if code != 2 { // the card and the header, once each
		t.Fatalf("the code paints %d times, want twice: %v", code, texts)
	}
	if _, ok := snapshotHit(driver, "复制股票代码 600519"); !ok {
		t.Fatal("the unnamed header lost its copy target")
	}
	if _, ok := snapshotHit(driver, "600519 600519"); ok {
		t.Fatal("the card's accessible name repeats the code")
	}
}

// TestWatchLongNameAtTheMinimumWindow: a long name and a long reason stay inside
// the 749 px content area instead of pushing the header's numbers out. The held
// badge rides in the same two rows, so it is under the same squeeze.
func TestWatchLongNameAtTheMinimumWindow(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台酒股份有限公司特别长的股票名称二十八画", "等回踩五日线不破，缩量就试一手，放量突破再加", time.Now().Unix(), nil)
	repo.positions = []domain.StockPosition{{StockCode: "600519", Quantity: 100}}
	p := newWatchTestPanel(t, repo)
	// The failure this guards is the long name plus the header's numbers: with
	// no quote there are no numbers to squeeze against.
	p.feed.quotes = map[string]domain.StockQuote{
		"600519": {LatestPrice: 1_720_300, PrevClose: 1_700_000},
	}
	driver := newWatchDriver(t, p)
	if !watchShows(driver, "1720.30") || !watchShows(driver, "+1.19%") {
		t.Fatal("the header painted no price for the long name to squeeze")
	}
	if !watchShows(driver, "持仓中") {
		t.Fatal("the held badge did not paint")
	}
	snapshot := driver.Snapshot()
	for _, text := range snapshot.Texts {
		if text.Bounds.X < -0.5 || text.Bounds.X+text.Bounds.Width > float32(snapshot.Width)+0.5 {
			t.Fatalf("%q is painted at %v, outside the %v frame", text.Value, text.Bounds, snapshot.Width)
		}
	}
}

// TestWatchNoteDialogTakesTheKeyboard: 写今日 is about writing, so typing right
// after it lands in the note instead of doing nothing on the date field.
func TestWatchNoteDialogTakesTheKeyboard(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Unix(), nil)
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.Click(t, driver, "写今日")
	driver.Type("缩量回踩")
	if p.noteText != "缩量回踩" {
		t.Fatalf("typing after 写今日 went to %q", p.noteText)
	}
}

// TestWatchCardKeepsThreeLines pins the card's shape: a card that grows a fourth
// line fits one fewer stock in the rail, which was a real regression once.
func TestWatchCardKeepsThreeLines(t *testing.T) {
	repo := newWatchTestRepo()
	ref := int64(1_720_300)
	repo.seed("600519", "贵州茅台", "等回踩", time.Now().Unix(), &ref)
	p := newWatchTestPanel(t, repo)
	p.feed.quotes = map[string]domain.StockQuote{
		"600519": {LatestPrice: 1_724_500, PrevClose: 1_700_800},
	}
	driver := newWatchDriver(t, p)
	hit, ok := snapshotHit(driver, "贵州茅台 600519")
	if !ok {
		t.Fatal("the card registered no hit")
	}
	// Three 14 px rows, the 12 px padding above and below, and the 4 px gaps
	// between rows land just under 100; the four-line card was 108.
	if hit.Bounds.Height > 100 {
		t.Fatalf("the card is %.0f px tall, want the three-line card (about 91)", hit.Bounds.Height)
	}
}

// TestWatchCardTagsStayOnOneLine: a card's tags stay on the third line. Tags
// that do not fit are dropped from the end and an ellipsis says there are more,
// instead of wrapping and growing the card.
func TestWatchCardTagsStayOnOneLine(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Unix(), nil)
	tags := make([]string, domain.StockWatchTagLimit)
	for index := range tags {
		tags[index] = fmt.Sprintf("标签%d", index)
	}
	repo.watches[0].Tags = tags
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	card, ok := snapshotHit(driver, "贵州茅台 600519")
	if !ok {
		t.Fatal("the card registered no hit")
	}
	if card.Bounds.Height > 100 {
		t.Fatalf("the card grew to %.0f px for its tags; want the three-line card", card.Bounds.Height)
	}
	inCard := cardTexts(driver, card.Bounds)
	if !inCard["标签0"] {
		t.Fatalf("the card painted no tag: %v", inCard)
	}
	if inCard["标签10"] {
		t.Fatalf("a tag past the line was painted on the card: %v", inCard)
	}
	if !inCard["…"] {
		t.Fatalf("the cut tag line has no ellipsis: %v", inCard)
	}

	repo.watches[0].Tags = []string{"等突破", "低吸"}
	p.Reload()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	card, ok = snapshotHit(driver, "贵州茅台 600519")
	if !ok {
		t.Fatal("the card disappeared after its tags fit")
	}
	inCard = cardTexts(driver, card.Bounds)
	if inCard["…"] {
		t.Fatalf("tags that all fit still got an ellipsis: %v", inCard)
	}
	for _, want := range []string{"等突破", "低吸"} {
		if !inCard[want] {
			t.Fatalf("the fitting tag %q was not painted: %v", want, inCard)
		}
	}
}

func cardTexts(driver *app.Driver, bounds gfx.Rect) map[string]bool {
	texts := map[string]bool{}
	for _, text := range driver.Snapshot().Texts {
		b := text.Bounds
		if b.X >= bounds.X && b.Y >= bounds.Y &&
			b.X+b.Width <= bounds.X+bounds.Width && b.Y+b.Height <= bounds.Y+bounds.Height {
			texts[text.Value] = true
		}
	}
	return texts
}

func TestWatchTagsFittedCounts(t *testing.T) {
	cases := []struct {
		name     string
		widths   []float32
		width    float32
		ellipsis float32
		shown    int
		cut      bool
	}{
		{name: "all fit", widths: []float32{40, 40}, width: 100, ellipsis: 10, shown: 2, cut: false},
		{name: "cut at the line", widths: []float32{40, 40, 40}, width: 100, ellipsis: 10, shown: 1, cut: true},
		{name: "no tag fits beside the ellipsis", widths: []float32{120, 40}, width: 100, ellipsis: 10, shown: 0, cut: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shown, cut := watchTagsFitted(tc.widths, tc.width, tc.ellipsis)
			if shown != tc.shown || cut != tc.cut {
				t.Fatalf("watchTagsFitted = %d, %v; want %d, %v", shown, cut, tc.shown, tc.cut)
			}
		})
	}
}

// seedGroup puts a custom group on the fake and returns its id.
func (r *watchTestRepo) seedGroup(name string) string {
	return r.ensureGroup(name)
}

// TestWatchRailGroupsTheList: the rail starts with the default group and then
// the account's own groups, each header carrying how many stocks it holds.
func TestWatchRailGroupsTheList(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("000001", "平安银行", "", time.Now().Add(-1*time.Hour).Unix(), nil)
	liquor := repo.seedGroup("白酒")
	repo.seed("600519", "贵州茅台", "", time.Now().Add(-2*time.Hour).Unix(), nil)
	repo.watches[1].GroupID, repo.watches[1].GroupName = liquor, "白酒"
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	for _, want := range []string{"默认分组", "白酒"} {
		if !watchShows(driver, want) {
			t.Fatalf("the rail is missing %q: %v", want, watchSnapshotTexts(driver))
		}
	}
	// Each header is a control that offers to fold its group.
	for _, want := range []string{"收起分组 默认分组", "收起分组 白酒"} {
		if _, ok := snapshotHit(driver, want); !ok {
			t.Fatalf("the rail has no header %q", want)
		}
	}
	if !watchShows(driver, "贵州茅台") || !watchShows(driver, "平安银行") {
		t.Fatal("both stocks should be on screen")
	}
}

// TestWatchCollapsesAGroup: a press on the header folds the group and says the
// press would unfold it; the cards leave the rail while it is folded.
func TestWatchCollapsesAGroup(t *testing.T) {
	repo := newWatchTestRepo()
	group := repo.seedGroup("白酒")
	repo.seed("600519", "贵州茅台", "", time.Now().Unix(), nil)
	repo.watches[0].GroupID, repo.watches[0].GroupName = group, "白酒"
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.Click(t, driver, "收起分组 白酒")
	driver.Paint()
	if p.collapsed[group] != true {
		t.Fatal("the header did not fold the group")
	}
	// The name stays in the detail header; the card is what leaves the rail.
	if _, ok := snapshotHit(driver, "贵州茅台 600519"); ok {
		t.Fatal("a folded group still paints its cards")
	}
	if _, ok := snapshotHit(driver, "展开分组 白酒"); !ok {
		t.Fatal("the folded header does not offer to unfold")
	}
	pagetest.Click(t, driver, "展开分组 白酒")
	driver.Paint()
	if p.collapsed[group] {
		t.Fatal("the header did not unfold the group")
	}
	if _, ok := snapshotHit(driver, "贵州茅台 600519"); !ok {
		t.Fatal("the unfolded group did not paint its card")
	}
}

// TestWatchMovesAStockThroughTheCardMenu: 移到分组 lists the default group and
// the custom ones, and the press moves the stock.
func TestWatchMovesAStockThroughTheCardMenu(t *testing.T) {
	repo := newWatchTestRepo()
	liquor := repo.seedGroup("白酒")
	repo.seed("600519", "贵州茅台", "", time.Now().Unix(), nil)
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.RightClickText(t, driver, "贵州茅台")
	pagetest.Click(t, driver, "移到分组")
	pagetest.Click(t, driver, "白酒")
	if repo.watches[0].GroupID != liquor {
		t.Fatalf("group = %q, want %q", repo.watches[0].GroupID, liquor)
	}
	driver.Paint()
	if !watchShows(driver, "白酒") || p.selected != "600519" {
		t.Fatal("the moved stock left the screen")
	}
}

// TestWatchRenamesAndDeletesAGroup: the header's menu renames the group and
// deletes it, and its stocks fall back to the default group.
func TestWatchRenamesAndDeletesAGroup(t *testing.T) {
	repo := newWatchTestRepo()
	liquor := repo.seedGroup("白酒")
	repo.seed("600519", "贵州茅台", "", time.Now().Unix(), nil)
	repo.watches[0].GroupID, repo.watches[0].GroupName = liquor, "白酒"
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.RightClickText(t, driver, "白酒")
	pagetest.Click(t, driver, "重命名分组")
	p.groupDraft = "酒类"
	pagetest.Click(t, driver, "保存")
	driver.Paint()
	if repo.groups[0].Name != "酒类" || !watchShows(driver, "酒类") {
		t.Fatalf("rename = %+v", repo.groups[0])
	}

	pagetest.RightClickText(t, driver, "酒类")
	pagetest.Click(t, driver, "删除分组")
	if !watchShows(driver, "组里的 1 只股票会回到默认分组") {
		t.Fatal("the confirm did not say where the stocks go")
	}
	pagetest.Click(t, driver, "删除")
	driver.Paint()
	if len(repo.groups) != 0 || repo.watches[0].GroupID != "" {
		t.Fatalf("groups = %+v, watch group = %q", repo.groups, repo.watches[0].GroupID)
	}
}

// TestWatchAddsIntoANamedGroup: the add dialog's group field takes a name the
// list does not have yet, and the new group is made with the stock.
func TestWatchAddsIntoANamedGroup(t *testing.T) {
	repo := newWatchTestRepo()
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	p.openAdd()
	p.addPair.code, p.addPair.name, p.addGroup = "600519", "贵州茅台", "白酒"
	p.submitAdd()
	if len(repo.groups) != 1 || repo.groups[0].Name != "白酒" {
		t.Fatalf("groups = %+v", repo.groups)
	}
	if repo.watches[0].GroupID != repo.groups[0].ID {
		t.Fatalf("watch group = %q", repo.watches[0].GroupID)
	}
	driver.Paint()
	if !watchShows(driver, "白酒") {
		t.Fatal("the new group did not reach the rail")
	}
}

// TestWatchEscapeSettlesTheDayPanels: Escape closes the editor from outside its own
// buttons, so it is not closeNote that runs — the panels still have to settle, or the
// next visit opens with a date panel already down.
func TestWatchEscapeSettlesTheDayPanels(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Add(-4*24*time.Hour).Unix(), nil)
	repo.notes["600519"] = []domain.StockWatchNote{
		{ID: "n1", StockCode: "600519", NoteDate: domain.Today(), Text: "今天的判断"},
	}
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.Click(t, driver, "写今日")
	pagetest.Click(t, driver, "改日期")
	if !p.movePick.Open {
		t.Fatal("改日期 should open the panel")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if p.note.open {
		t.Fatal("Escape should close the editor")
	}
	if p.movePick.Open {
		t.Fatal("Escape left the picker open: the next 写今日 would show it unasked")
	}
	pagetest.Click(t, driver, "写今日")
	if p.movePick.Open {
		t.Fatal("the next visit opened with the 改日期 panel down")
	}
	// The editor's own 日期 field behaves the same way; its trigger carries the day
	// it shows.
	pagetest.Click(t, driver, p.noteDate)
	if !p.notePick.Open {
		t.Fatal("日期 should open the panel")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	pagetest.Click(t, driver, "写今日")
	if p.notePick.Open {
		t.Fatal("the next visit opened with the 日期 panel down")
	}
}
