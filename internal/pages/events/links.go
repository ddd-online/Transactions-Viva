package events

import (
	"strconv"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/emptystate"
	"transactions/internal/components/layout"
	"transactions/internal/components/semantic"
	"transactions/internal/components/typography"
	"transactions/internal/repository"
)

// linksPanel is the right pane: the workspace's records whose 关联事件日期 names
// the selected day. Events are workspace-wide, so the pane shows every ledger's
// records and names each row's ledger.
func (m *Model) linksPanel(width float32) {
	layout.Rail(width, func() {
		layout.SectionHeader(layout.Inset).Children(func() {
			typography.Section("关联交易")
			if m.date != "" {
				layout.SectionCount(strconv.Itoa(len(m.linked)))
			}
			ui.Spacer()
		})
		ui.Divider()
		switch {
		case m.date == "":
			emptystate.Notice("选择事件查看关联交易")
		case len(m.linked) == 0:
			emptystate.Notice("暂无关联交易")
		default:
			ui.Scroll().Grow(1).Children(func() {
				for index := range m.linked {
					m.linkedRow(&m.linked[index])
					ui.Divider()
				}
			})
		}
	})
}

// linkedRow is one transaction: description (or category), signed amount, tags
// and the ledger and day it belongs to. It is read-only, like the rail. The
// amount owns a fixed column and the description ellipsizes: a long title must
// not push the number out of the rail.
func (m *Model) linkedRow(entry *repository.RecordEntry) {
	theme := ui.PageTheme()
	record := entry.Record
	ui.Column().FillWidth().Pad(layout.BlockGap).Gap(4).Children(func() {
		ui.Row().FillWidth().Gap(layout.Gap).Items(ui.Center).Children(func() {
			typography.BodyStrong(linkedTitle(record)).
				Grow(1).Shrink(1).MinWidth(0).Ellipsis()
			typography.Body(linkedAmount(record)).Mono().Weight(gfx.WeightMedium).
				Color(semantic.Kind(*theme, record.TransactionType)).TextEnd().
				Width(linkedAmountWidth)
		})
		if len(entry.Tags) > 0 {
			ui.Row().FillWidth().Gap(4).Clip().Children(func() {
				for _, name := range entry.Tags {
					typography.Caption(name).Color(theme.Primary).
						Background(theme.Muted).Radius(theme.Metrics.RadiusItem()).
						PadSides(1, 4, 1, 4)
				}
			})
		}
		ui.Row().FillWidth().Gap(4).Items(ui.Center).Children(func() {
			typography.Caption(m.ledgerName(record.LedgerID)).Grow(1).Ellipsis()
			typography.Caption(linkedDate(record))
		})
	})
}
