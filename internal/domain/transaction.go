package domain

import "strings"

// TransactionKind is a transaction type as the workspace stores it. The strings
// are part of the data contract: a stored record, category, tag and template all
// carry one of them.
type TransactionKind string

const (
	KindExpense  TransactionKind = "expense"
	KindIncome   TransactionKind = "income"
	KindTransfer TransactionKind = "transfer"
)

// TransactionKinds is the order the category cards and the analysis forms show:
// 支出, 收入, 转账.
var TransactionKinds = [...]TransactionKind{KindExpense, KindIncome, KindTransfer}

// TransactionKindChoices is the order the record form offers: 收入, 支出, 转账.
var TransactionKindChoices = [...]TransactionKind{KindIncome, KindExpense, KindTransfer}

// Label is the type's Chinese name.
func (k TransactionKind) Label() string {
	switch k {
	case KindIncome:
		return "收入"
	case KindTransfer:
		return "转账"
	case KindExpense:
		return "支出"
	}
	return string(k)
}

// Valid reports whether k is one of the three types.
func (k TransactionKind) Valid() bool {
	switch k {
	case KindExpense, KindIncome, KindTransfer:
		return true
	}
	return false
}

// ParseTransactionKind maps a stored value to a kind; ok is false for a value
// the workspace does not store.
func ParseTransactionKind(value string) (TransactionKind, bool) {
	kind := TransactionKind(value)
	return kind, kind.Valid()
}

// TransactionKindByLabel maps a type's Chinese name back to the stored value.
func TransactionKindByLabel(label string) (TransactionKind, bool) {
	for _, kind := range TransactionKinds {
		if kind.Label() == label {
			return kind, true
		}
	}
	return "", false
}

// KindLabels are the type names of kinds, in the order given.
func KindLabels(kinds []TransactionKind) []string {
	labels := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		labels = append(labels, kind.Label())
	}
	return labels
}

// KindValues are the stored values of kinds, in the order given.
func KindValues(kinds []TransactionKind) []string {
	values := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		values = append(values, string(kind))
	}
	return values
}

// TransactionKindLabel is the Chinese name shown for a stored value. An unknown
// value shows as 支出, the form's default, as the old template helper did.
func TransactionKindLabel(value string) string {
	if kind, ok := ParseTransactionKind(value); ok {
		return kind.Label()
	}
	return KindExpense.Label()
}

// TransactionKindForLabel maps a label back to its stored value. An unknown
// label is the form's default, 支出.
func TransactionKindForLabel(label string) TransactionKind {
	if kind, ok := TransactionKindByLabel(label); ok {
		return kind
	}
	return KindExpense
}

// CategoryIdentity 是分类的真实身份：名称 + 类型。同一名称在不同类型下是
// 两个分类。
type CategoryIdentity struct {
	Name string
	Kind TransactionKind
}

// TagIdentity 是标签的真实身份：名称 + 所属分类 + 类型。同一名称在不同分类
// 或类型下是不同标签。
type TagIdentity struct {
	Name     string
	Category string
	Kind     TransactionKind
}

// LabelKey builds the persisted key a tag's category and type share:
// "分类名:类型". The category's own key row is the same shape.
func LabelKey(name string, kind TransactionKind) string {
	return name + ":" + string(kind)
}

// ParseLabelKey splits a persisted category key at its last colon and validates
// the type. A name may contain a colon; the type is always the last segment.
func ParseLabelKey(key string) (name string, kind TransactionKind, ok bool) {
	index := strings.LastIndex(key, ":")
	if index <= 0 || index == len(key)-1 {
		return "", "", false
	}
	kind = TransactionKind(key[index+1:])
	if !kind.Valid() {
		return "", "", false
	}
	return key[:index], kind, true
}

// TagsByCategory groups tags under their persisted category key. A tag whose
// key does not parse is left out, as a page leaves out a row it cannot show.
func TagsByCategory(tags []Tag) map[string][]string {
	groups := make(map[string][]string)
	for _, tag := range tags {
		if _, _, ok := ParseLabelKey(tag.CategoryTransactionType); !ok {
			continue
		}
		groups[tag.CategoryTransactionType] = append(groups[tag.CategoryTransactionType], tag.Name)
	}
	return groups
}

// TagsByKind groups tag names by their transaction type.
func TagsByKind(tags []Tag) map[string][]string {
	groups := make(map[string][]string)
	for _, tag := range tags {
		_, kind, ok := ParseLabelKey(tag.CategoryTransactionType)
		if !ok {
			continue
		}
		groups[string(kind)] = append(groups[string(kind)], tag.Name)
	}
	return groups
}
