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

	"transactions/internal/components/layout"
	"transactions/internal/domain"
	"transactions/internal/pages/pagetest"
)

// watchTestRepo answers the 观察 page's seven methods over memory: the list, the
// notes keyed by the stock, and the writes.
type watchTestRepo struct {
	watches   []domain.StockWatch
	groups    []domain.StockWatchGroup
	watchTags []string
	notes     map[string][]domain.StockWatchNote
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

func (r *watchTestRepo) StockWatchNotes(_ context.Context, _ string, code string) ([]domain.StockWatchNote, error) {
	notes := append([]domain.StockWatchNote(nil), r.notes[code]...)
	sort.Slice(notes, func(i, j int) bool { return notes[i].NoteDate > notes[j].NoteDate })
	return notes, nil
}

func (r *watchTestRepo) AddStockWatch(_ context.Context, _ string, code, name, reason, groupName string, refPrice *int64, tags []string) (domain.StockWatch, error) {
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
		Reason: reason, Tags: append([]string(nil), tags...), GroupID: groupID,
		GroupName: groupName, RefPriceMilli: refPrice, AddedAt: time.Now().Unix(),
	}
	r.watches = append(r.watches, watch)
	return watch, nil
}

// StockWatchTags is the account's 观察标签 set; a test seeds it with tags.
func (r *watchTestRepo) StockWatchTags(context.Context, string) ([]string, error) {
	return append([]string(nil), r.watchTags...), nil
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

// newWatchDriver opens the panel in a window of the content area's size. The
// shell hands the section the keys the page did not take, so the dialog tag
// fields get theirs — Escape closes their popup.
func newWatchDriver(t *testing.T, p *watchPanel) *app.Driver {
	t.Helper()
	page := ui.NewPage(ui.PageConfig{View: p.View})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{
		Width: 749, Height: 580,
		OnKey: p.Key,
		TextInput: func(ctx app.TextInputContext) *app.TextInput {
			if editor := p.TagsEditor(ctx.ID); editor != nil {
				return &app.TextInput{Editor: editor}
			}
			return nil
		},
	}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	return driver
}

// clickLast presses the middle of the last control named label: a menu item and
// the button behind it may share a name, and the menu is the later one.
func clickLast(t *testing.T, driver *app.Driver, want string) {
	t.Helper()
	var found bool
	var bounds gfx.Rect
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == want && !hit.IsLabel {
			bounds, found = hit.Bounds, true
		}
	}
	if !found {
		t.Fatalf("no control named %q on screen", want)
	}
	if err := driver.Click(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
		t.Fatal(err)
	}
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
	if !watchShows(driver, "自加入") {
		t.Fatal("the header lost the since-joining reading")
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
	if p.noteOpen {
		t.Fatalf("the note dialog opened on add: %v on %q", p.noteOpen, p.noteDate)
	}
	pagetest.Click(t, driver, "写今日")
	if !p.noteOpen || p.noteDate != domain.Today() {
		t.Fatalf("写今日 did not open today's note: %v on %q", p.noteOpen, p.noteDate)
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
	if p.noteOpen {
		t.Fatal("the dialog stayed open after saving")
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

// TestWatchAddsTagsAndEditsThem: the add dialog offers the account's 观察标签
// below 分组, and the detail pane edits the chosen stock's set.
func TestWatchAddsTagsAndEditsThem(t *testing.T) {
	repo := newWatchTestRepo()
	repo.watchTags = []string{"等突破", "低吸"}
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.Click(t, driver, "添加观察")
	pagetest.Click(t, driver, "股票代码")
	driver.Type("600519")
	pagetest.Click(t, driver, "股票名称")
	driver.Type("贵州茅台")
	pagetest.Click(t, driver, "观察标签")
	pagetest.Click(t, driver, "等突破")
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	pagetest.Click(t, driver, "添加")
	if err := driver.Advance(50 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if len(repo.watches) != 1 || len(repo.watches[0].Tags) != 1 || repo.watches[0].Tags[0] != "等突破" {
		t.Fatalf("watch tags = %+v", repo.watches)
	}
	if !watchShows(driver, "等突破") {
		t.Fatal("the detail does not paint the chosen tag")
	}

	pagetest.Click(t, driver, "编辑标签")
	pagetest.Click(t, driver, "观察标签")
	pagetest.Click(t, driver, "低吸")
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	pagetest.Click(t, driver, "保存")
	if err := driver.Advance(50 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if got := repo.watches[0].Tags; len(got) != 2 || got[0] != "等突破" || got[1] != "低吸" {
		t.Fatalf("tags after the edit = %v", got)
	}
	if !watchShows(driver, "低吸") {
		t.Fatal("the added tag is not painted")
	}
}

// TestWatchTagFieldsAskForNamesFirst: with no 观察标签 named in 股票设置 the
// field cannot choose anything, and says where the names come from.
func TestWatchTagFieldsAskForNamesFirst(t *testing.T) {
	p := newWatchTestPanel(t, newWatchTestRepo())
	driver := newWatchDriver(t, p)
	pagetest.Click(t, driver, "添加观察")
	if !watchShows(driver, "先在股票设置里添加观察标签") {
		t.Fatal("the empty tag field does not say where tags are named")
	}
}

// TestWatchCardsKeepOneHeight: the 观察标签 line is reserved even on a stock with
// no tags, so the rail reads as a grid rather than cards of two heights.
func TestWatchCardsKeepOneHeight(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("002815", "崇达技术", "", time.Now().Unix(), nil)
	repo.watches[0].Tags = []string{"高标"}
	repo.seed("603030", "全筑股份", "", time.Now().Unix(), nil)
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	var tagged, plain gfx.Rect
	for _, hit := range driver.Snapshot().Hits {
		switch hit.Label {
		case "崇达技术 002815":
			tagged = hit.Bounds
		case "全筑股份 603030":
			plain = hit.Bounds
		}
	}
	if tagged.Height == 0 || plain.Height == 0 {
		t.Fatalf("cards not painted: tagged %v, plain %v", tagged, plain)
	}
	if tagged.Height != plain.Height {
		t.Fatalf("the tagged card is %v high and the untagged one %v", tagged.Height, plain.Height)
	}
}

func TestWatchRejectsADuplicateAdd(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Unix(), nil)
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)
	p.openAdd()
	p.addCode, p.addName = "600519", "贵州茅台"
	p.submitAdd()
	if !p.addOpen || !strings.Contains(p.addError, "已经在观察里") {
		t.Fatalf("duplicate add = open %v, error %q", p.addOpen, p.addError)
	}
	driver.Paint()
	if !watchShows(driver, "已经在观察里") {
		t.Fatal("the dialog did not say why the add failed")
	}
}

func TestWatchRemovesTheStockAndItsNotes(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Add(-2*time.Hour).Unix(), nil)
	repo.notes["600519"] = []domain.StockWatchNote{{ID: "n1", StockCode: "600519", NoteDate: domain.Today(), Text: "一条笔记"}}
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.RightClickText(t, driver, "贵州茅台")
	pagetest.Click(t, driver, "移除观察")
	if !watchShows(driver, "它的 1 条观察笔记也会一起删除") {
		t.Fatal("the confirm modal did not say the notes go too")
	}
	pagetest.Click(t, driver, "移除")
	if err := driver.Advance(50 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if len(repo.watches) != 0 || len(repo.notes["600519"]) != 0 {
		t.Fatalf("watches = %+v, notes = %+v", repo.watches, repo.notes["600519"])
	}
	if p.selected != "" || !watchShows(driver, "还没有观察的股票") {
		t.Fatalf("the empty state did not come back: selected %q", p.selected)
	}
}

func TestWatchWritesTodayThroughTheCardMenu(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "等回踩", time.Now().Unix(), nil)
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.RightClickText(t, driver, "贵州茅台")
	clickLast(t, driver, "写今日")
	if !p.noteOpen || p.noteDate != domain.Today() {
		t.Fatalf("note dialog = %v on %q", p.noteOpen, p.noteDate)
	}
	// The dialog carries its title, the date and the note; it explains nothing
	// above them.
	if watchShows(driver, "一天一条") {
		t.Fatal("观察笔记 still explains itself above the fields")
	}
	p.noteText = "今天放量了"
	p.saveNote()
	if len(repo.notes["600519"]) != 1 {
		t.Fatalf("notes = %+v", repo.notes["600519"])
	}
	// Saving an empty text clears the day, as 每日复盘 does.
	p.openNote(domain.Today())
	p.noteText = ""
	p.saveNote()
	if len(repo.notes["600519"]) != 0 {
		t.Fatalf("an empty save left %+v", repo.notes["600519"])
	}
}

func TestWatchEditsTheReason(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Unix(), nil)
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	pagetest.Click(t, driver, "编辑理由")
	// The dialog carries its title and the field; it explains nothing above
	// them.
	if watchShows(driver, "一句话说明为什么盯它") {
		t.Fatal("编辑关注理由 still explains itself above the field")
	}
	pagetest.Click(t, driver, "关注理由")
	driver.Type("等年报和分红方案")
	pagetest.Click(t, driver, "保存")
	if repo.watches[0].Reason != "等年报和分红方案" {
		t.Fatalf("reason = %q", repo.watches[0].Reason)
	}
	driver.Paint()
	if !watchShows(driver, "等年报和分红方案") {
		t.Fatal("the new reason is not painted")
	}
	// Its action sits on the same line as the sentence it edits, not on the
	// facts line above it.
	var reasonRect, buttonRect gfx.Rect
	for _, text := range driver.Snapshot().Texts {
		if text.Value == "等年报和分红方案" {
			reasonRect = text.Bounds
		}
	}
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "编辑理由" && !hit.IsLabel {
			buttonRect = hit.Bounds
		}
	}
	if reasonRect.Height == 0 || buttonRect.Height == 0 {
		t.Fatalf("reason %v or its button %v is not painted", reasonRect, buttonRect)
	}
	center := reasonRect.Y + reasonRect.Height/2
	if center < buttonRect.Y || center > buttonRect.Y+buttonRect.Height {
		t.Fatalf("the reason is at %v but 编辑理由 at %v, a different line", reasonRect, buttonRect)
	}
}

// TestWatchDetailTagButtonWaitsForNames: with no 观察标签 named in 股票设置 the
// detail's 编辑标签 is disabled — it would open a dialog that could only be
// cancelled — and it says where the names come from.
func TestWatchDetailTagButtonWaitsForNames(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台", "", time.Now().Unix(), nil)
	p := newWatchTestPanel(t, repo)
	driver := newWatchDriver(t, p)

	find := func() (found, disabled bool) {
		for _, hit := range driver.Snapshot().Hits {
			if hit.Label == "编辑标签" && !hit.IsLabel {
				return true, hit.Disabled
			}
		}
		return false, false
	}
	found, disabled := find()
	if !found {
		t.Fatal("the detail has no 编辑标签")
	}
	if !disabled {
		t.Fatal("编辑标签 is enabled with no names to choose from")
	}

	// Naming one in the settings gives the button something to offer.
	repo.watchTags = []string{"高标"}
	p.Reload()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if _, disabled := find(); disabled {
		t.Fatal("编辑标签 stayed disabled after a tag was named")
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

// watchTestQuotes answers the quote source: one price per code and the names.
type watchTestQuotes struct {
	quotes map[string]domain.StockQuote
	names  map[string]string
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

func (q watchTestQuotes) Name(_ context.Context, code string) (string, error) {
	return q.names[code], nil
}

// TestWatchRecordsThePriceItWasAddedAt: the price the stock traded at when it
// joined is what 自加入 measures from, so the dialog asks the source for it while
// the person is still filling the form.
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
	p.addCode = "600519"
	driver.Paint()
	pagetest.Advance(t, driver, 50*time.Millisecond)
	if p.addQuoteDone != "600519" || p.addQuoteRef == nil || *p.addQuoteRef != 1_720_300 {
		t.Fatalf("reference price = %v (done %q)", p.addQuoteRef, p.addQuoteDone)
	}
	p.submitAdd()
	if len(repo.watches) != 1 || repo.watches[0].RefPriceMilli == nil || *repo.watches[0].RefPriceMilli != 1_720_300 {
		t.Fatalf("watches = %+v", repo.watches)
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
	p.addCode = "600519"
	driver.Paint()
	pagetest.Advance(t, driver, 50*time.Millisecond)
	if p.addQuoteRef == nil {
		t.Fatal("the first code's price was not fetched")
	}
	p.addCode = "000001"
	p.addName = "平安银行"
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
	if !p.noteOpen || p.noteText != "今天的判断" {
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
// the 749 px content area instead of pushing the header's numbers out.
func TestWatchLongNameAtTheMinimumWindow(t *testing.T) {
	repo := newWatchTestRepo()
	repo.seed("600519", "贵州茅台酒股份有限公司特别长的股票名称二十八画", "等回踩五日线不破，缩量就试一手，放量突破再加", time.Now().Unix(), nil)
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
	p.addCode, p.addName, p.addGroup = "600519", "贵州茅台", "白酒"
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
