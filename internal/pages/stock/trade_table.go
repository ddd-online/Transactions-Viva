package stock

import (
	"strconv"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/layout"
	"transactions/internal/components/semantic"
	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
)

// tradeColumn is one column of a 成交 table. The 持仓 detail shows every column;
// a 记录 round leaves 资金变动 out.
type tradeColumn uint8

const (
	tradeColumnDate tradeColumn = iota
	tradeColumnType
	tradeColumnPrice
	tradeColumnLots
	tradeColumnAmount
	tradeColumnFee
	tradeColumnCash
	tradeColumnActions
)

// tradeColumnSpec is one column of a table: a fixed width, or a zero width for
// a flexible column that grows from min. 持仓 fixes every column and scrolls;
// 记录 lets the three money columns share the detail's width.
type tradeColumnSpec struct {
	column tradeColumn
	width  float32
	min    float32
}

// fixedTradeColumn is a column with its own width.
func fixedTradeColumn(column tradeColumn, width float32) tradeColumnSpec {
	return tradeColumnSpec{column: column, width: width}
}

// flexibleTradeColumn is a column that takes a share of what is left.
func flexibleTradeColumn(column tradeColumn, min float32) tradeColumnSpec {
	return tradeColumnSpec{column: column, min: min}
}

// tradeTableSpec is the 成交 table one screen needs. A screen chooses the
// columns and the two commands; the cells themselves — the date, the ¥ face,
// the signed 资金变动 — are written once, here, so the two screens cannot
// disagree about them.
type tradeTableSpec struct {
	trades  []domain.StockTrade
	columns []tradeColumnSpec
	// shortDates is the 记录 table's narrow date column: month and day only.
	shortDates bool
	// editable says whether a row offers 编辑; nil offers it on every row, and a
	// row without it keeps the slot so 删除 stays in its column.
	editable func(domain.StockTrade) bool
	edit     func(domain.StockTrade)
	remove   func(domain.StockTrade)
	// compact is the 记录 table's XSmall icon buttons; 持仓 uses Small ones.
	compact bool
	// empty is the line a table without rows shows instead of a header.
	empty string
}

// tradeTable paints the header and the rows of one 成交 table.
func tradeTable(c ui.C, spec tradeTableSpec) {
	if len(spec.trades) == 0 {
		if spec.empty != "" {
			typography.Body(c, spec.empty).Muted().PadX(layout.Inset).PadY(8)
		}
		return
	}
	layout.TableHeader(c, layout.TableHeaderSpec{PadX: layout.Gap, Gap: layout.Gap}, func(c ui.C) {
		for _, column := range spec.columns {
			tradeHeaderCell(c, column)
		}
	})
	for _, trade := range spec.trades {
		tradeRow(c, spec, trade)
	}
}

// tradeTableWidth is the width the fixed column set needs, one gap between the
// cells plus the row's own padding. A table with flexible columns does not use
// it.
func tradeTableWidth(columns []tradeColumnSpec) float32 {
	var width float32
	for _, column := range columns {
		width += column.width
	}
	return width + float32(len(columns))*layout.Gap + 2*layout.Gap
}

func tradeHeaderCell(c ui.C, column tradeColumnSpec) {
	text := ui.Text(c, tradeColumnLabel(column.column)).
		FontSize(typography.SizeCaption).
		Color(c.Theme().MutedForeground)
	sizedTradeCell(text, column)
	switch column.column {
	case tradeColumnDate, tradeColumnType, tradeColumnActions:
		text.TextCenter()
	default:
		text.TextEnd()
	}
}

func tradeColumnLabel(column tradeColumn) string {
	switch column {
	case tradeColumnDate:
		return "日期"
	case tradeColumnType:
		return "类型"
	case tradeColumnPrice:
		return "成交价"
	case tradeColumnLots:
		return "手数"
	case tradeColumnAmount:
		return "金额"
	case tradeColumnFee:
		return "费用"
	case tradeColumnCash:
		return "资金变动"
	}
	return "操作"
}

// sizedTradeCell applies a column's width: fixed or growing from its minimum.
func sizedTradeCell(text ui.Box, column tradeColumnSpec) ui.Box {
	if column.width > 0 {
		return text.Width(column.width)
	}
	return text.Grow(1).Basis(column.min).MinWidth(column.min)
}

func tradeRow(c ui.C, spec tradeTableSpec, trade domain.StockTrade) {
	theme := c.Theme()
	ui.Row(c.Key(trade.ID)).Height(layout.RowHeight).FillWidth().
		PadX(layout.Gap).Gap(layout.Gap).Items(ui.Center).Children(func() {
		for _, column := range spec.columns {
			tradeRowCell(c, spec, *theme, trade, column)
		}
	})
}

func tradeRowCell(c ui.C, spec tradeTableSpec, theme gfx.Theme, trade domain.StockTrade, column tradeColumnSpec) {
	if column.column == tradeColumnActions {
		tradeActionCell(c, spec, theme, trade, column)
		return
	}
	var text ui.Box
	switch column.column {
	case tradeColumnDate:
		text = ui.Text(c, tradeDateText(trade.TradeTime, spec.shortDates)).
			FontSize(typography.SizeBody).Mono()
	case tradeColumnType:
		text = ui.Text(c, domain.TradeTypeLabel(trade.TradeType)).
			FontSize(typography.SizeBody).
			Color(tradeTypeColor(theme, trade.TradeType))
	case tradeColumnPrice:
		text = ui.Text(c, domain.MilliToYuan(trade.PriceMilli)).
			FontSize(typography.SizeBody).Mono()
	case tradeColumnLots:
		text = ui.Text(c, strconv.Itoa(trade.Lots)).
			FontSize(typography.SizeBody).Mono()
	case tradeColumnAmount:
		text = ui.Text(c, money(trade.AmountCents)).
			FontSize(typography.SizeBody).Mono()
	case tradeColumnFee:
		text = ui.Text(c, money(trade.FeeCents)).
			FontSize(typography.SizeBody).Mono()
	case tradeColumnCash:
		cash := tradeCashCents(trade)
		text = ui.Text(c, signedMoney(cash)).
			FontSize(typography.SizeBody).Mono().Color(pnlColor(theme, cash))
	}
	sizedTradeCell(text, column)
	switch column.column {
	case tradeColumnDate, tradeColumnType:
		text.TextCenter()
	default:
		text.TextEnd()
	}
}

func tradeActionCell(c ui.C, spec tradeTableSpec, theme gfx.Theme, trade domain.StockTrade, column tradeColumnSpec) {
	ui.Spacer(c)
	ui.Row(c).Width(column.width).Gap(2).Items(ui.Center).Justify(ui.Center).Children(func() {
		editable := spec.edit != nil && (spec.editable == nil || spec.editable(trade))
		if editable {
			button := ui.Button(c, "编辑成交").Ghost().Icon(icons.Pencil)
			if spec.compact {
				button = button.XSmall()
			} else {
				button = button.Small()
			}
			if button.IconOnly().Tooltip("编辑成交").Clicked() {
				spec.edit(trade)
			}
		} else if spec.edit != nil {
			// A row without 编辑 keeps the slot, one icon button wide, so the
			// 删除 button lines up with the rows above.
			ui.Row(c).Width(theme.Metrics.ControlHeight)
		}
		if spec.remove != nil {
			button := ui.Button(c, "删除整笔委托").Ghost().Icon(icons.Trash2)
			if spec.compact {
				button = button.XSmall()
			} else {
				button = button.Small()
			}
			if button.IconOnly().Tooltip("删除整笔委托").Clicked() {
				spec.remove(trade)
			}
		}
	})
}

// tradeTypeColor colours the 类型 cell by the trade's direction.
func tradeTypeColor(theme gfx.Theme, tradeType string) gfx.Color {
	switch tradeType {
	case domain.TradeOpen:
		return semantic.Expense(theme)
	case domain.TradeClose:
		return semantic.Income(theme)
	}
	return theme.MutedForeground
}

// tradeDateText is the one date face of the table: a full local date, or the
// narrow month-and-day the 记录 table's column has room for.
func tradeDateText(at int64, short bool) string {
	if at <= 0 {
		return "—"
	}
	if short {
		return time.Unix(at, 0).Format("01-02")
	}
	return time.Unix(at, 0).Format(domain.DiaryDateLayout)
}

// tradeCashCents is the money leaving or reaching the account for one fill: a
// buy costs amount plus fee, a sell returns amount minus fee.
func tradeCashCents(trade domain.StockTrade) int64 {
	if domain.IsBuy(trade.TradeType) {
		return -(trade.AmountCents + trade.FeeCents)
	}
	return trade.AmountCents - trade.FeeCents
}
