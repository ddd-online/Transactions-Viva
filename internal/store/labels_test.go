package store

import (
	"context"
	"testing"
	"time"

	"transactions/internal/domain"
)

// TestLabelCountsUseRealIdentity: a category is (name, type) and a tag is
// (name, category, type). Same-named categories across types and same-named
// tags across categories each get their own count. This is the deliberate
// visible fix of the 标签 page.
func TestLabelCountsUseRealIdentity(t *testing.T) {
	workspace := testWorkspace(t)
	ledger := testLedger(t, workspace)
	ctx := context.Background()

	for _, category := range []struct{ name, kind string }{
		{"同名分类", "expense"},
		{"同名分类", "income"},
		{"另一分类", "expense"},
	} {
		if err := workspace.CreateCategory(ctx, ledger.ID, category.name, category.kind); err != nil {
			t.Fatalf("CreateCategory(%s/%s): %v", category.name, category.kind, err)
		}
	}
	for _, key := range []string{"同名分类:expense", "同名分类:income", "另一分类:expense"} {
		if err := workspace.CreateTag(ctx, ledger.ID, "同名标签", key); err != nil {
			t.Fatalf("CreateTag(%s): %v", key, err)
		}
	}

	at := day(2026, time.November, 20, 12, 0, 0)
	records := []struct{ id, kind, category string }{
		{"expense-same", "expense", "同名分类"},
		{"income-same", "income", "同名分类"},
		{"expense-other", "expense", "另一分类"},
	}
	for _, record := range records {
		if _, err := workspace.CreateRecord(ctx, domain.TransactionRecord{
			TransactionID: record.id, LedgerID: ledger.ID, AmountCents: 100,
			TransactionType: record.kind, Category: record.category, TransactionAt: at,
		}, []string{"同名标签"}); err != nil {
			t.Fatalf("CreateRecord(%s): %v", record.id, err)
		}
	}

	counts, err := workspace.LabelCounts(ctx, ledger.ID)
	if err != nil {
		t.Fatalf("LabelCounts: %v", err)
	}
	categories := map[string]int{
		"同名分类/expense": counts.Categories[domain.CategoryIdentity{Name: "同名分类", Kind: domain.KindExpense}],
		"同名分类/income":  counts.Categories[domain.CategoryIdentity{Name: "同名分类", Kind: domain.KindIncome}],
		"另一分类/expense": counts.Categories[domain.CategoryIdentity{Name: "另一分类", Kind: domain.KindExpense}],
	}
	for key, want := range map[string]int{"同名分类/expense": 1, "同名分类/income": 1, "另一分类/expense": 1} {
		if categories[key] != want {
			t.Fatalf("category count %s = %d, want %d (all: %v)", key, categories[key], want, categories)
		}
	}

	tags := map[string]int{
		"同名/同分类/expense":  counts.Tags[domain.TagIdentity{Name: "同名标签", Category: "同名分类", Kind: domain.KindExpense}],
		"同名/同分类/income":   counts.Tags[domain.TagIdentity{Name: "同名标签", Category: "同名分类", Kind: domain.KindIncome}],
		"同名/另一分类/expense": counts.Tags[domain.TagIdentity{Name: "同名标签", Category: "另一分类", Kind: domain.KindExpense}],
	}
	for key, want := range map[string]int{"同名/同分类/expense": 1, "同名/同分类/income": 1, "同名/另一分类/expense": 1} {
		if tags[key] != want {
			t.Fatalf("tag count %s = %d, want %d (all: %v)", key, tags[key], want, tags)
		}
	}
}
