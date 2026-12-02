package store

import (
	"context"
	"errors"
	"testing"

	"transactions/internal/domain"
	"transactions/internal/repository"
)

// TestStockWatchTagsStartEmptyAndSave: 观察标签 has no default set, takes the
// same limits as 交易标签, and can be emptied again.
func TestStockWatchTagsStartEmptyAndSave(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)

	tags, err := workspace.StockWatchTags(ctx, account.ID)
	if err != nil {
		t.Fatalf("read tags: %v", err)
	}
	if len(tags) != 0 {
		t.Fatalf("a fresh account has watch tags %v, want none", tags)
	}

	saved, err := workspace.SaveStockWatchTags(ctx, account.ID, []string{" 等突破 ", "低吸"})
	if err != nil {
		t.Fatalf("save tags: %v", err)
	}
	if len(saved) != 2 || saved[0] != "等突破" || saved[1] != "低吸" {
		t.Fatalf("saved = %v", saved)
	}
	tags, err = workspace.StockWatchTags(ctx, account.ID)
	if err != nil || len(tags) != 2 || tags[0] != "等突破" || tags[1] != "低吸" {
		t.Fatalf("read back = %v, err=%v", tags, err)
	}

	// The set may be emptied: unlike 交易标签 there is no name to keep.
	if _, err := workspace.SaveStockWatchTags(ctx, account.ID, nil); err != nil {
		t.Fatalf("empty the set: %v", err)
	}
	if tags, _ := workspace.StockWatchTags(ctx, account.ID); len(tags) != 0 {
		t.Fatalf("tags after emptying = %v", tags)
	}

	for _, invalid := range [][]string{
		{"分析", "分析"},
		{repeatRune('长', domain.StockWatchTagMaxChars+1)},
	} {
		if _, err := workspace.SaveStockWatchTags(ctx, account.ID, invalid); !errors.Is(err, repository.ErrInvalid) {
			t.Fatalf("save %v error = %v, want invalid", invalid, err)
		}
	}
	tooMany := distinctTags(domain.StockWatchTagLimit + 1)
	if _, err := workspace.SaveStockWatchTags(ctx, account.ID, tooMany); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("save %d tags error = %v, want invalid", len(tooMany), err)
	}
}

// distinctTags builds n different one-character tag names.
func distinctTags(n int) []string {
	tags := make([]string, 0, n)
	for index := 0; index < n; index++ {
		tags = append(tags, string(rune('一'+index)))
	}
	return tags
}

// TestAddStockWatchStoresItsTags: the add dialog's chosen tags land on the row,
// and only names the account has set are accepted.
func TestAddStockWatchStoresItsTags(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	if _, err := workspace.SaveStockWatchTags(ctx, account.ID, []string{"等突破", "低吸"}); err != nil {
		t.Fatal(err)
	}

	if _, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "", "", nil, []string{"等突破", "低吸"}); err != nil {
		t.Fatalf("add with tags: %v", err)
	}
	watches, err := workspace.StockWatches(ctx, account.ID)
	if err != nil || len(watches) != 1 {
		t.Fatalf("watches = %+v, err=%v", watches, err)
	}
	if got := watches[0].Tags; len(got) != 2 || got[0] != "等突破" || got[1] != "低吸" {
		t.Fatalf("stored tags = %v", got)
	}

	// A name the account never named is refused, and the stock is not added.
	if _, err := workspace.AddStockWatch(ctx, account.ID, "000001", "平安银行", "", "", nil, []string{"不在设置里"}); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("unknown tag error = %v, want invalid", err)
	}
	if watches, _ := workspace.StockWatches(ctx, account.ID); len(watches) != 1 {
		t.Fatalf("a refused add left %d watches", len(watches))
	}
}

// TestSetStockWatchTags: one row's tags are rewritten, a tag the account does
// not name is refused, and removing a name takes it off the rows carrying it.
func TestSetStockWatchTags(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	if _, err := workspace.SaveStockWatchTags(ctx, account.ID, []string{"等突破", "低吸"}); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "", "", nil, []string{"等突破"}); err != nil {
		t.Fatal(err)
	}
	if err := workspace.SetStockWatchTags(ctx, account.ID, "600519", []string{"等突破", "低吸"}); err != nil {
		t.Fatalf("set tags: %v", err)
	}
	if watches, _ := workspace.StockWatches(ctx, account.ID); len(watches[0].Tags) != 2 {
		t.Fatalf("tags after set = %v", watches[0].Tags)
	}
	if err := workspace.SetStockWatchTags(ctx, account.ID, "600519", []string{"不在设置里"}); !errors.Is(err, repository.ErrInvalid) {
		t.Fatalf("unknown tag error = %v, want invalid", err)
	}
	if err := workspace.SetStockWatchTags(ctx, account.ID, "000001", nil); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("unwatched stock error = %v, want not found", err)
	}

	// Deleting 低吸 from the account's set takes it off the stock too.
	if _, err := workspace.SaveStockWatchTags(ctx, account.ID, []string{"等突破"}); err != nil {
		t.Fatal(err)
	}
	watches, _ := workspace.StockWatches(ctx, account.ID)
	if got := watches[0].Tags; len(got) != 1 || got[0] != "等突破" {
		t.Fatalf("tags after the catalog dropped 低吸 = %v", got)
	}
}
