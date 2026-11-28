package domain

import "testing"

func TestTransactionKindVocabulary(t *testing.T) {
	for _, kind := range TransactionKinds {
		if !kind.Valid() {
			t.Fatalf("kind %q is not valid", kind)
		}
		if kind.Label() == "" {
			t.Fatalf("kind %q has no label", kind)
		}
		parsed, ok := ParseTransactionKind(string(kind))
		if !ok || parsed != kind {
			t.Fatalf("ParseTransactionKind(%q) = %q, %v", kind, parsed, ok)
		}
		byLabel, ok := TransactionKindByLabel(kind.Label())
		if !ok || byLabel != kind {
			t.Fatalf("TransactionKindByLabel(%q) = %q, %v", kind.Label(), byLabel, ok)
		}
	}
	if _, ok := ParseTransactionKind("bogus"); ok {
		t.Fatal("an unknown kind parsed")
	}
	if _, ok := TransactionKindByLabel("工资"); ok {
		t.Fatal("an unknown label parsed")
	}
	if got := TransactionKindForLabel("工资"); got != KindExpense {
		t.Fatalf("TransactionKindForLabel(unknown) = %q, want expense", got)
	}
}

func TestLabelKeyRoundTrip(t *testing.T) {
	key := LabelKey("餐饮美食", KindExpense)
	if key != "餐饮美食:expense" {
		t.Fatalf("LabelKey = %q", key)
	}
	name, kind, ok := ParseLabelKey(key)
	if !ok || name != "餐饮美食" || kind != KindExpense {
		t.Fatalf("ParseLabelKey(%q) = %q, %q, %v", key, name, kind, ok)
	}
	if name, kind, ok := ParseLabelKey(LabelKey("午餐:套餐", KindIncome)); !ok || name != "午餐:套餐" || kind != KindIncome {
		t.Fatalf("a name with a colon did not round-trip: %q, %q, %v", name, kind, ok)
	}
	for _, bad := range []string{"", "没有类型", ":expense", "餐饮:", "餐饮:bogus"} {
		if _, _, ok := ParseLabelKey(bad); ok {
			t.Fatalf("ParseLabelKey(%q) accepted a malformed key", bad)
		}
	}
}

func TestTagsByCategory(t *testing.T) {
	groups := TagsByCategory([]Tag{
		{Name: "三餐", CategoryTransactionType: "餐饮美食:expense"},
		{Name: "咖啡", CategoryTransactionType: "餐饮美食:expense"},
		{Name: "还款", CategoryTransactionType: "购物消费:expense"},
		{Name: "坏行", CategoryTransactionType: "没有类型"},
	})
	if got := groups["餐饮美食:expense"]; len(got) != 2 || got[1] != "咖啡" {
		t.Fatalf("餐饮美食:expense = %v", got)
	}
	if got := groups["购物消费:expense"]; len(got) != 1 || got[0] != "还款" {
		t.Fatalf("购物消费:expense = %v", got)
	}
	if len(groups) != 2 {
		t.Fatalf("groups = %v", groups)
	}
	byKind := TagsByKind([]Tag{
		{Name: "三餐", CategoryTransactionType: "餐饮美食:expense"},
		{Name: "工资", CategoryTransactionType: "薪资:income"},
		{Name: "坏行", CategoryTransactionType: "没有类型"},
	})
	if got := byKind["expense"]; len(got) != 1 || got[0] != "三餐" {
		t.Fatalf("expense tags = %v", got)
	}
	if got := byKind["income"]; len(got) != 1 || got[0] != "工资" {
		t.Fatalf("income tags = %v", got)
	}
}

func TestKindOrders(t *testing.T) {
	if TransactionKinds[0] != KindExpense {
		t.Fatalf("the page order starts with %q, want expense", TransactionKinds[0])
	}
	if TransactionKindChoices[0] != KindIncome {
		t.Fatalf("the choice order starts with %q, want income", TransactionKindChoices[0])
	}
	if got := KindLabels(TransactionKindChoices[:]); len(got) != 3 || got[0] != "收入" {
		t.Fatalf("choice labels = %v", got)
	}
	if got := KindValues(TransactionKinds[:]); len(got) != 3 || got[0] != "expense" {
		t.Fatalf("page values = %v", got)
	}
}
