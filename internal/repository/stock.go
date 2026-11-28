// Package repository 的股票数据形状。股票账户属于工作空间，不属于账本；
// 页面各自声明自己的仓储缝，SQLite 实现放在 internal/store。
package repository

import (
	"transactions/internal/domain"
)

// StockFill 是委托里的一笔成交。价格单位厘，手数是 A 股手数（1 手 = 100 股）。
type StockFill struct {
	PriceMilli int64
	Lots       int
}

// StockOrderRequest 是一次下单。RoundFee 只在建仓时接受；其余轮次沿用建仓快照。
type StockOrderRequest struct {
	AccountID string
	StockCode string
	StockName string
	TradeType string
	TradeTime int64
	Remark    string
	Tag       string
	Fills     []StockFill
	RoundFee  *domain.RoundFee
}

// StockTradeUpdate edits one fill. TradeTime <= 0 keeps the stored time.
type StockTradeUpdate struct {
	AccountID  string
	TradeID    string
	PriceMilli int64
	Lots       int
	TradeTime  int64
}
