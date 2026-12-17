package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"transactions/internal/domain"
	"transactions/internal/repository"
)

// repeatRune builds a string of n copies of r, for the length limits.
func repeatRune(r rune, n int) string {
	runes := make([]rune, n)
	for index := range runes {
		runes[index] = r
	}
	return string(runes)
}

func TestStockWatchLifecycle(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	refPrice := int64(17_203)
	watch, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "等回踩五日线", "", &refPrice)
	if err != nil {
		t.Fatalf("add watch: %v", err)
	}
	if watch.AddedAt == 0 || watch.RefPriceMilli == nil || *watch.RefPriceMilli != refPrice {
		t.Fatalf("watch = %+v", watch)
	}
	if _, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "", "", nil); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate watch error = %v", err)
	}
	if _, err := workspace.AddStockWatch(ctx, account.ID, "60051", "贵州茅台", "", "", nil); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("bad code error = %v", err)
	}

	// A stock with no quote keeps no reference price; the window stays unknown.
	if _, err := workspace.AddStockWatch(ctx, account.ID, "000001", "平安银行", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := workspace.UpdateStockWatchReason(ctx, account.ID, "000001", "等年报"); err != nil {
		t.Fatal(err)
	}
	if err := workspace.UpdateStockWatchReason(ctx, account.ID, "000001", repeatRune('理', domain.StockWatchReasonMaxChars+1)); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("long reason error = %v", err)
	}
	if err := workspace.UpdateStockWatchReason(ctx, account.ID, "600000", "不在列表"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("reason for a stranger = %v", err)
	}

	watches, err := workspace.StockWatches(ctx, account.ID)
	if err != nil {
		t.Fatalf("watches: %v", err)
	}
	if len(watches) != 2 {
		t.Fatalf("watches = %+v", watches)
	}
	// Newest first: the second row was added after the first.
	if watches[0].StockCode != "000001" || watches[1].StockCode != "600519" {
		t.Fatalf("order = %s, %s", watches[0].StockCode, watches[1].StockCode)
	}
	if watches[1].RefPriceMilli == nil || *watches[1].RefPriceMilli != refPrice {
		t.Fatalf("ref price lost: %+v", watches[1])
	}
	if watches[0].RefPriceMilli != nil {
		t.Fatalf("a nil reference price became %v", *watches[0].RefPriceMilli)
	}
}

func TestStockWatchGainStart(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	if _, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "", "", nil); err != nil {
		t.Fatal(err)
	}
	watches, err := workspace.StockWatches(ctx, account.ID)
	if err != nil || len(watches) != 1 {
		t.Fatalf("watches = %+v, err = %v", watches, err)
	}
	if watches[0].GainStartDate != "" || watches[0].GainStartPriceMilli != nil {
		t.Fatalf("a new watch already has a gain start: %+v", watches[0])
	}
	if err := workspace.UpdateStockWatchGainStart(ctx, account.ID, "600519", "2025-01-05", 1_234_000); err != nil {
		t.Fatalf("set gain start: %v", err)
	}
	watches, err = workspace.StockWatches(ctx, account.ID)
	if err != nil || len(watches) != 1 {
		t.Fatalf("watches after write = %+v, err = %v", watches, err)
	}
	if watches[0].GainStartDate != "2025-01-05" || watches[0].GainStartPriceMilli == nil ||
		*watches[0].GainStartPriceMilli != 1_234_000 {
		t.Fatalf("gain start = %q %v", watches[0].GainStartDate, watches[0].GainStartPriceMilli)
	}
	for _, tc := range []struct {
		date  string
		price int64
		want  error
	}{
		{"2025-1-5", 1_234_000, repository.ErrInvalid},
		{"2999-01-01", 1_234_000, repository.ErrInvalid},
		{"2025-01-05", 0, repository.ErrInvalid},
		{"2025-01-05", 1_234_000, repository.ErrNotFound},
	} {
		code := "600519"
		if errors.Is(tc.want, repository.ErrNotFound) {
			code = "000001"
		}
		if err := workspace.UpdateStockWatchGainStart(ctx, account.ID, code, tc.date, tc.price); !errors.Is(err, tc.want) {
			t.Fatalf("gain start %s / %d error = %v, want %v", tc.date, tc.price, err, tc.want)
		}
	}
}

func TestStockWatchNotes(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	today := todayStockDate()
	if _, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "", "", nil); err != nil {
		t.Fatal(err)
	}
	note, err := workspace.SaveStockWatchNote(ctx, account.ID, "600519", today, "今天缩量")
	if err != nil {
		t.Fatalf("save note: %v", err)
	}
	if note.NoteDate != today || note.Text != "今天缩量" {
		t.Fatalf("note = %+v", note)
	}
	if _, err := workspace.SaveStockWatchNote(ctx, account.ID, "600519", today, "改成放量"); err != nil {
		t.Fatalf("rewrite note: %v", err)
	}
	notes, err := workspace.StockWatchNotes(ctx, account.ID, "600519")
	if err != nil || len(notes) != 1 || notes[0].Text != "改成放量" {
		t.Fatalf("notes = %+v err=%v", notes, err)
	}
	if _, err := workspace.SaveStockWatchNote(ctx, account.ID, "600519", "2999-01-01", "未来"); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("future note error = %v", err)
	}
	if _, err := workspace.SaveStockWatchNote(ctx, account.ID, "600519", "2020-01-01", "加入之前"); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("note before joining = %v", err)
	}
	if _, err := workspace.SaveStockWatchNote(ctx, account.ID, "000001", today, "不在列表"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("note for a stranger = %v", err)
	}
	if _, err := workspace.SaveStockWatchNote(ctx, account.ID, "600519", today, repeatRune('字', domain.StockWatchNoteMaxChars+1)); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("long note error = %v", err)
	}
	watches, _ := workspace.StockWatches(ctx, account.ID)
	if len(watches) != 1 || watches[0].NoteCount != 1 || watches[0].LastNoteDate != today {
		t.Fatalf("watch aggregates = %+v", watches)
	}

	// Saving an empty text clears the day; the explicit delete is a separate door.
	if _, err := workspace.SaveStockWatchNote(ctx, account.ID, "600519", today, "  "); err != nil {
		t.Fatalf("empty save: %v", err)
	}
	if notes, _ := workspace.StockWatchNotes(ctx, account.ID, "600519"); len(notes) != 0 {
		t.Fatalf("notes after empty save = %+v", notes)
	}
	if err := workspace.DeleteStockWatchNote(ctx, account.ID, "600519", today); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("delete a missing note = %v", err)
	}
}

// TestStockWatchNoteChangesItsDay: a written note moves to another day inside
// the window it could have been written in, keeping, or taking, its text; the
// old day comes out empty. A day another note already owns refuses like a second
// note on that day would, and so do the same day, a day before the stock joined
// and a day that is still ahead.
func TestStockWatchNoteChangesItsDay(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	if _, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "", "", nil); err != nil {
		t.Fatal(err)
	}
	// The stock joined four days ago, so the days either side of today are all
	// days a note could have been written on.
	if _, err := workspace.db.ExecContext(ctx,
		"UPDATE stock_watch SET added_at = ? WHERE account_id = ? AND stock_code = ?",
		time.Now().AddDate(0, 0, -4).Unix(), account.ID, "600519"); err != nil {
		t.Fatal(err)
	}
	today := todayStockDate()
	yesterday := time.Now().AddDate(0, 0, -1).Format(domain.DiaryDateLayout)
	if _, err := workspace.SaveStockWatchNote(ctx, account.ID, "600519", today, "今天的判断"); err != nil {
		t.Fatal(err)
	}
	if err := workspace.MoveStockWatchNote(ctx, account.ID, "600519", today, yesterday, "今天缩量"); err != nil {
		t.Fatalf("move note: %v", err)
	}
	notes, err := workspace.StockWatchNotes(ctx, account.ID, "600519")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0].NoteDate != yesterday || notes[0].Text != "今天缩量" {
		t.Fatalf("notes after the move = %+v", notes)
	}

	// Two notes on the same stock: the later one may not land on the earlier one.
	if _, err := workspace.SaveStockWatchNote(ctx, account.ID, "600519", today, "又写了一条"); err != nil {
		t.Fatal(err)
	}
	if err := workspace.MoveStockWatchNote(ctx, account.ID, "600519", today, yesterday, "又写了一条"); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("move onto a written day = %v", err)
	}
	if err := workspace.MoveStockWatchNote(ctx, account.ID, "600519", today, today, "又写了一条"); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("move onto its own day = %v", err)
	}
	if err := workspace.MoveStockWatchNote(ctx, account.ID, "600519", today, time.Now().AddDate(0, 0, -6).Format(domain.DiaryDateLayout), "又写了一条"); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("move before joining = %v", err)
	}
	if err := workspace.MoveStockWatchNote(ctx, account.ID, "600519", today, time.Now().AddDate(0, 0, 2).Format(domain.DiaryDateLayout), "又写了一条"); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("move into the future = %v", err)
	}
	if err := workspace.MoveStockWatchNote(ctx, account.ID, "600519", yesterday, today, repeatRune('字', domain.StockWatchNoteMaxChars+1)); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("long move = %v", err)
	}
	if err := workspace.MoveStockWatchNote(ctx, account.ID, "600519", yesterday, today, "  "); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("empty move = %v", err)
	}
	if err := workspace.MoveStockWatchNote(ctx, account.ID, "600519", "2020-01-01", today, "一条笔记"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("moving a missing day = %v", err)
	}
	if err := workspace.MoveStockWatchNote(ctx, account.ID, "000001", today, yesterday, "一条笔记"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("moving a stranger's note = %v", err)
	}
	// A refused move leaves both days as they were.
	notes, _ = workspace.StockWatchNotes(ctx, account.ID, "600519")
	if len(notes) != 2 {
		t.Fatalf("the refused moves changed the notes = %+v", notes)
	}
}

func TestRemoveStockWatchDropsItsNotes(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	today := todayStockDate()
	if _, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "等回踩", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.SaveStockWatchNote(ctx, account.ID, "600519", today, "一条笔记"); err != nil {
		t.Fatal(err)
	}
	if err := workspace.RemoveStockWatch(ctx, account.ID, "600519"); err != nil {
		t.Fatalf("remove watch: %v", err)
	}
	if watches, _ := workspace.StockWatches(ctx, account.ID); len(watches) != 0 {
		t.Fatalf("watches after remove = %+v", watches)
	}
	if notes, _ := workspace.StockWatchNotes(ctx, account.ID, "600519"); len(notes) != 0 {
		t.Fatalf("notes survived the removal: %+v", notes)
	}
	if err := workspace.RemoveStockWatch(ctx, account.ID, "600519"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("second removal = %v", err)
	}
}

func TestStockWatchFollowsTheAccount(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	if _, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "等回踩", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := workspace.SetStockWatchTags(ctx, account.ID, "600519", []string{"等突破"}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.SaveStockWatchNote(ctx, account.ID, "600519", todayStockDate(), "笔记"); err != nil {
		t.Fatal(err)
	}
	archived, err := workspace.ArchiveStockAccount(ctx, account.ID, "归档账户")
	if err != nil {
		t.Fatalf("archive: %v", err)
	}
	if watches, _ := workspace.StockWatches(ctx, archived.ID); len(watches) != 1 {
		t.Fatalf("archived watches = %+v", watches)
	} else if tags := watches[0].Tags; len(tags) != 1 || tags[0] != "等突破" {
		t.Fatalf("archived watch tags = %v", tags)
	}
	if notes, _ := workspace.StockWatchNotes(ctx, archived.ID, "600519"); len(notes) != 1 {
		t.Fatalf("archived notes = %+v", notes)
	}
	if err := workspace.ResetStockAccount(ctx, archived.ID); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if watches, _ := workspace.StockWatches(ctx, archived.ID); len(watches) != 0 {
		t.Fatalf("watches survived the reset: %+v", watches)
	}
}

func TestStockWatchNoteDateAllowed(t *testing.T) {
	today := time.Now().Format(domain.DiaryDateLayout)
	if !domain.StockWatchNoteDateAllowed("2026-11-28", today, today) {
		t.Fatal("today should be allowed")
	}
	if domain.StockWatchNoteDateAllowed("2026-11-28", "2026-11-27", today) {
		t.Fatal("a day before joining is not allowed")
	}
	if domain.StockWatchNoteDateAllowed("2026-11-28", "2999-01-01", today) {
		t.Fatal("a future day is not allowed")
	}
	if domain.StockWatchNoteDateAllowed("2026-11-28", "2026-13-01", today) {
		t.Fatal("a malformed day is not allowed")
	}
}

func TestStockWatchGroups(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)

	// Naming a group while adding a stock creates it, the way 待办's themes are
	// made by naming them.
	watch, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "", "白酒", nil)
	if err != nil {
		t.Fatalf("add with a group: %v", err)
	}
	if watch.GroupID == "" || watch.GroupName != "白酒" {
		t.Fatalf("watch group = %q (%q)", watch.GroupID, watch.GroupName)
	}
	if _, err := workspace.AddStockWatch(ctx, account.ID, "000858", "五粮液", "", "白酒", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.AddStockWatch(ctx, account.ID, "000001", "平安银行", "", "", nil); err != nil {
		t.Fatal(err)
	}
	groups, err := workspace.StockWatchGroups(ctx, account.ID)
	if err != nil || len(groups) != 1 || groups[0].Name != "白酒" {
		t.Fatalf("groups = %+v err=%v", groups, err)
	}
	watches, _ := workspace.StockWatches(ctx, account.ID)
	if len(watches) != 3 {
		t.Fatalf("watches = %+v", watches)
	}
	for _, watch := range watches {
		switch watch.StockCode {
		case "600519", "000858":
			if watch.GroupName != "白酒" {
				t.Fatalf("%s group = %q", watch.StockCode, watch.GroupName)
			}
		case "000001":
			if watch.GroupID != "" || watch.GroupName != "" {
				t.Fatalf("a stock without a group reads %q (%q)", watch.GroupName, watch.GroupID)
			}
		}
	}

	// A move to another group and back to the default one.
	if err := workspace.MoveStockWatch(ctx, account.ID, "600519", ""); err != nil {
		t.Fatalf("move to default: %v", err)
	}
	groups, _ = workspace.StockWatchGroups(ctx, account.ID)
	if err := workspace.MoveStockWatch(ctx, account.ID, "600519", groups[0].ID); err != nil {
		t.Fatalf("move back: %v", err)
	}
	if err := workspace.MoveStockWatch(ctx, account.ID, "600519", "nope"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("move to an unknown group = %v", err)
	}

	// Rename, including the duplicate-name refusal.
	if _, err := workspace.RenameStockWatchGroup(ctx, account.ID, groups[0].ID, "酒"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if _, err := workspace.AddStockWatch(ctx, account.ID, "601318", "中国平安", "", "银行", nil); err != nil {
		t.Fatal(err)
	}
	groups, _ = workspace.StockWatchGroups(ctx, account.ID)
	if _, err := workspace.RenameStockWatchGroup(ctx, account.ID, groups[0].ID, "银行"); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate rename = %v", err)
	}

	// Deleting a group returns its stocks to the default one, and leaves the
	// other groups alone.
	deleted := groups[0].ID
	if err := workspace.DeleteStockWatchGroup(ctx, account.ID, deleted); err != nil {
		t.Fatalf("delete group: %v", err)
	}
	watches, _ = workspace.StockWatches(ctx, account.ID)
	for _, watch := range watches {
		if watch.GroupID == deleted {
			t.Fatalf("%s stayed in the deleted group", watch.StockCode)
		}
	}
	if groups, _ = workspace.StockWatchGroups(ctx, account.ID); len(groups) != 1 || groups[0].Name != "银行" {
		t.Fatalf("groups after delete = %+v", groups)
	}
	if err := workspace.DeleteStockWatchGroup(ctx, account.ID, deleted); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("second delete = %v", err)
	}
}
