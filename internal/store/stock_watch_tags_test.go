package store

import (
	"context"
	"errors"
	"testing"

	"transactions/internal/domain"
	"transactions/internal/repository"
)

// TestSetStockWatchTags: the names are free text typed in the watch detail, so
// there is no account-wide set to check them against — the limits are the only
// rule.
func TestSetStockWatchTags(t *testing.T) {
	workspace := testWorkspace(t)
	ctx := context.Background()
	account := stockTestAccount(t, workspace)
	if _, err := workspace.AddStockWatch(ctx, account.ID, "600519", "贵州茅台", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := workspace.SetStockWatchTags(ctx, account.ID, "600519", []string{" 等突破 ", "低吸"}); err != nil {
		t.Fatalf("set tags: %v", err)
	}
	watches, err := workspace.StockWatches(ctx, account.ID)
	if err != nil || len(watches) != 1 {
		t.Fatalf("watches = %+v, err=%v", watches, err)
	}
	if got := watches[0].Tags; len(got) != 2 || got[0] != "等突破" || got[1] != "低吸" {
		t.Fatalf("stored tags = %v", got)
	}

	// The set may be emptied: a stock can carry no tags at all.
	if err := workspace.SetStockWatchTags(ctx, account.ID, "600519", nil); err != nil {
		t.Fatalf("empty the set: %v", err)
	}
	if watches, _ := workspace.StockWatches(ctx, account.ID); len(watches[0].Tags) != 0 {
		t.Fatalf("tags after clearing = %v", watches[0].Tags)
	}

	for _, invalid := range [][]string{
		{"分析", "分析"},
		{repeatRune('长', domain.StockWatchTagMaxChars+1)},
		distinctTags(domain.StockWatchTagLimit + 1),
	} {
		if err := workspace.SetStockWatchTags(ctx, account.ID, "600519", invalid); !errors.Is(err, repository.ErrInvalid) {
			t.Fatalf("set %v error = %v, want invalid", invalid, err)
		}
	}
	if err := workspace.SetStockWatchTags(ctx, account.ID, "000001", nil); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("unwatched stock error = %v, want not found", err)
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
