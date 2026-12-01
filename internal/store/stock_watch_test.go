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
	watch, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "等回踩五日线", &refPrice)
	if err != nil {
		t.Fatalf("add watch: %v", err)
	}
	if watch.AddedAt == 0 || watch.RefPriceMilli == nil || *watch.RefPriceMilli != refPrice {
		t.Fatalf("watch = %+v", watch)
	}
	if _, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "", nil); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate watch error = %v", err)
	}
	if _, err := workspace.AddStockWatch(ctx, account.ID, "60051", "贵州茅台", "", nil); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("bad code error = %v", err)
	}

	// A stock with no quote keeps no reference price; the window stays unknown.
	if _, err := workspace.AddStockWatch(ctx, account.ID, "000001", "平安银行", "", nil); err != nil {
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

func TestStockWatchNotes(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	today := todayStockDate()
	if _, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "", nil); err != nil {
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

func TestRemoveStockWatchDropsItsNotes(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	today := todayStockDate()
	if _, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "等回踩", nil); err != nil {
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
	if _, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "等回踩", nil); err != nil {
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
