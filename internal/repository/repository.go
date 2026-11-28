// Package repository holds the data shapes, query parameters and error sentinels
// the pages share with the workspace store. A page declares the few methods it
// calls in its own package; the SQLite implementation lives in internal/store,
// so no page contains SQL.
package repository

import (
	"errors"

	"transactions/internal/domain"
)

// ErrDuplicate is returned when a unique key (a ledger name is not unique, but
// a category/tag key is) already exists.
var ErrDuplicate = errors.New("数据已存在")

// ErrNotFound is returned when an update targets a row that does not exist.
var ErrNotFound = errors.New("数据不存在")

// ErrInvalid is returned for a missing ledger id, an unknown transaction type
// or another request the store refuses.
var ErrInvalid = errors.New("无效的数据")

// ErrNoWorkspace is returned by a command that needs an open workspace.
var ErrNoWorkspace = errors.New("还没有打开工作空间")

// RecordSortField is a column the SQL query may order by. It is an enum, not a
// column name, so the store never interpolates caller text into ORDER BY.
type RecordSortField string

const (
	RecordSortDate   RecordSortField = "date"
	RecordSortAmount RecordSortField = "amount"
)

// RecordSort is one ORDER BY key. The first key is the primary sort; the page
// keeps the click order so several columns can be active.
type RecordSort struct {
	Field RecordSortField
	Desc  bool
}

// RecordQuery selects one ledger's records within a local-date range. Both
// dates are inclusive and empty strings mean no bound on that side. Sorts are
// applied in SQL over the whole range; an empty list means newest first.
type RecordQuery struct {
	LedgerID  string
	StartDate string
	EndDate   string
	Sorts     []RecordSort
}

// RecordEntry is a record with its tag names, the shape pages paint.
type RecordEntry struct {
	Record domain.TransactionRecord
	Tags   []string
}

// ChartPoint is one time bucket of one line. Time is "YYYY-MM" for a monthly
// chart and "YYYY" for a yearly chart; missing buckets are present with 0.
type ChartPoint struct {
	Time   string
	Amount int64
}

// ChartLineData is one chart curve, already aligned with the chart's labels.
type ChartLineData struct {
	Label           string
	TransactionType string
	Data            []ChartPoint
}

// ChartStatistics is the range's income / expense / transfer totals, used by the
// analysis summary.
type ChartStatistics struct {
	Income   int64
	Expense  int64
	Transfer int64
}

// ChartQuery asks for a line chart's buckets in a local-date range.
type ChartQuery struct {
	LedgerID    string
	StartDate   string
	EndDate     string
	Granularity string // "month" or "year"
	Lines       []domain.ChartLine
}

// ChartPieQuery asks for a pie chart's groups in a local-date range.
type ChartPieQuery struct {
	LedgerID             string
	StartDate            string
	EndDate              string
	GroupField           string // "transactionType", "category" or "tag"
	GroupTransactionType string
	GroupCategory        string
}

// ChartPieSlice is one positive group of a pie chart.
type ChartPieSlice struct {
	Key    string
	Label  string
	Amount int64
}

// ChartPieResult carries both the slices and the three empty-state counts:
// rangeRecords is everything in the range, filteredRecords / filteredTotal are
// after the type/category scope, and total is the slices' sum (tags may repeat).
type ChartPieResult struct {
	Slices          []ChartPieSlice
	Total           int64
	RangeRecords    int
	FilteredRecords int
	FilteredTotal   int64
}

// LabelSnapshot 是一个账本的分类与标签列表；它不包含用量计数。
type LabelSnapshot struct {
	Categories []domain.Category
	Tags       []domain.Tag
}

// LabelCounts 是一个账本的标签用量，按真实身份做键：分类是（名称, 类型），
// 标签是（名称, 分类, 类型）。只有 标签 页请求它。
type LabelCounts struct {
	Categories map[domain.CategoryIdentity]int
	Tags       map[domain.TagIdentity]int
}
