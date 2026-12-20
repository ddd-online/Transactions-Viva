package todo

import (
	"fmt"
	"strconv"
	"time"

	"github.com/vivaui/viva/ui"

	"transactions/internal/components/emptystate"
	"transactions/internal/components/layout"
	"transactions/internal/components/pagination"
	"transactions/internal/components/state"
	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
)

// historyPages is how many pages the completed list takes at its page size. The
// page it is on is clamped to this, so restoring the last row of the last page
// leaves the list on a page that exists.
func (m *Model) historyPages() int {
	if m.historyPageSize <= 0 {
		return 1
	}
	return max((len(m.history)+m.historyPageSize-1)/m.historyPageSize, 1)
}

// quadrant is the four-box view of doing items by urgency and importance.
func (m *Model) quadrant() {
	groups := [4][]quadrantItem{}
	for _, card := range m.cards {
		for _, item := range card.Items {
			index := 0
			if item.Urgency >= 1 && item.Importance >= 1 {
				index = 0
			} else if item.Urgency < 1 && item.Importance >= 1 {
				index = 1
			} else if item.Urgency >= 1 {
				index = 2
			} else {
				index = 3
			}
			groups[index] = append(groups[index], quadrantItem{Card: card.Title, Item: item})
		}
	}
	titles := [4]string{"重要且紧急", "重要不紧急", "紧急不重要", "不紧急不重要"}
	ui.Column().Fill().PadSides(layout.Inset, layout.Inset, 20, layout.Inset).Children(func() {
		for row := 0; row < 2; row++ {
			ui.Row().Grow(1).Basis(0).FillWidth().Children(func() {
				m.quadrantPane(titles[row*2], groups[row*2])
				ui.Divider()
				m.quadrantPane(titles[row*2+1], groups[row*2+1])
			})
			if row == 0 {
				ui.Divider()
			}
		}
	})
}

type quadrantItem struct {
	Card string
	Item domain.TodoItem
}

// quadrantPane is one quarter of the matrix: a heading, a hairline, then the
// items. It has no card surface; the two crossing dividers are the only
// structure, so the four quarters stay exactly equal.
func (m *Model) quadrantPane(title string, items []quadrantItem) {
	theme := ui.PageTheme()
	ui.Column().Grow(1).Basis(0).FillHeight().Children(func() {
		layout.SectionHeader(layout.Inset).Children(func() {
			typography.Section(title)
			layout.SectionCount(strconv.Itoa(len(items)))
			ui.Spacer()
		})
		if len(items) == 0 {
			ui.Column().Grow(1).FillWidth().Center().Children(func() {
				typography.Caption("暂时空着").Muted()
			})
			return
		}
		ui.Scroll().Grow(1).Children(func() {
			ui.Column().FillWidth().PadSides(8, 8, 8, 8).Gap(2).Children(func() {
				for index := range items {
					row := items[index]
					action := ui.Column().FillWidth().PadSides(10, 10, 8, 10).Gap(2).
						Radius(theme.Metrics.RadiusItem()).Hover(ui.Look{}.Background(state.Hover(*theme))).
						Hit(ui.ID(), "编辑 "+row.Item.Title).
						Focus(ui.Look{}.Ring(2, theme.Ring)).Children(func() {
						typography.Body(row.Item.Title).MaxLines(1).Ellipsis()
						typography.Caption(row.Card)
					})
					if action.Clicked() {
						m.openItemForm(row.Item.CardID, &row.Item)
					}
				}
			})
		})
	})
}

// historyView is the completed items list. It is a flat table: one header row
// and hairlines between rows, so it reads as a history, not as a card stack.
func (m *Model) historyView() {
	if len(m.history) == 0 {
		emptystate.Page(&icons.CircleCheck, "暂无已完成的事项",
			"在待办里勾选完成，它会出现在这里。", nil)
		return
	}
	m.historyPage = min(max(m.historyPage, 1), m.historyPages())
	start := (m.historyPage - 1) * m.historyPageSize
	end := min(start+m.historyPageSize, len(m.history))
	ui.Column().Fill().Children(func() {
		area := m.pageScroll.Area(ui.Scroll().Grow(1).Sideways().Scrollbars())
		area.Children(func() {
			ui.Column().FillWidth().MinWidth(historyTableMinWidth).
				PadBottom(layout.Inset).Children(func() {
				m.historyHeader()
				// The rows this frame started with: restoring an item reloads the
				// list under this loop (see historyRow).
				entries := m.history[start:end]
				for index := range entries {
					m.historyRow(&entries[index])
				}
			})
		})
		pagination.Bar(pagination.Spec{
			Total:  len(m.history),
			Page:   m.historyPage,
			Size:   &m.historyPageSize,
			OnPage: func(page int) { m.historyPage = page },
			OnPageSize: func(size int) {
				m.historyPageSize = size
				m.historyPage = 1
			},
		})
	})
}

const (
	historyTimeWidth     = float32(112)
	historyCardWidth     = float32(120)
	historyItemMinWidth  = float32(180)
	historyProgressWidth = float32(72)
	historyActionWidth   = float32(116)
	historyCheckWidth    = float32(13)
	historyTableMinWidth = historyTimeWidth + historyCardWidth + historyItemMinWidth +
		historyProgressWidth + historyActionWidth + 4*layout.ColumnGap + 2*layout.Inset
)

func (m *Model) historyHeader() {
	layout.TableHeader(layout.TableHeaderSpec{PadX: layout.Inset, Gap: layout.ColumnGap}, func() {
		// The row leads with its completion check, so the label is pushed past
		// the icon to sit over the timestamps it names.
		ui.Row().Width(historyTimeWidth).Gap(6).Children(func() {
			ui.Row().Width(historyCheckWidth)
			typography.Caption("完成时间")
		})
		ui.Row().Width(historyCardWidth).Children(func() {
			typography.Caption("主题")
		})
		ui.Row().Grow(1).Basis(0).MinWidth(historyItemMinWidth).Children(func() {
			typography.Caption("事项").Grow(1).MinWidth(0)
		})
		ui.Row().Width(historyProgressWidth).Justify(ui.Center).Children(func() {
			typography.Caption("进度")
		})
		ui.Row().Width(historyActionWidth).Justify(ui.Center).Children(func() {
			typography.Caption("操作")
		})
	})
}

func (m *Model) historyRow(entry *domain.TodoHistory) {
	theme := ui.PageTheme()
	item := entry.Item
	ui.Key("todo-history-" + item.ID)
	// The row takes the table's geometry but no pointer wash: nothing happens when
	// it is clicked — its two buttons are the whole interaction.
	ui.Row().Height(layout.RowHeight).FillWidth().PadX(layout.Inset).
		Gap(layout.ColumnGap).Items(ui.Center).Children(func() {
		ui.Row().Width(historyTimeWidth).Gap(6).Items(ui.Center).Children(func() {
			ui.Icon(icons.CircleCheck).Size(historyCheckWidth, historyCheckWidth).
				Shrink(0).Color(theme.Success)
			typography.Caption(time.Unix(item.CompletedAt, 0).Format("01-02 15:04")).Mono()
		})
		ui.Row().Width(historyCardWidth).Children(func() {
			typography.Caption(entry.CardTitle).Grow(1).MinWidth(0).MaxLines(1).Ellipsis()
		})
		ui.Row().Grow(1).Basis(0).MinWidth(historyItemMinWidth).Children(func() {
			typography.Body(item.Title).Grow(1).MinWidth(0).MaxLines(1).Ellipsis()
		})
		ui.Row().Width(historyProgressWidth).Justify(ui.Center).Children(func() {
			if len(item.Progress) > 0 {
				label := fmt.Sprintf("%d/%d", domain.TodoDoneCount(item.Progress), len(item.Progress))
				if ui.Button(label).Ghost().Small().Clicked() {
					m.openProgress(item)
				}
			} else {
				typography.Caption("—").Muted()
			}
		})
		ui.Row().Width(historyActionWidth).Justify(ui.Center).Gap(4).Items(ui.Center).Children(func() {
			if ui.Button("恢复").Ghost().Small().Clicked() {
				// Restoring rebuilds this list, so it lands after the paint that
				// asked for it instead of under the loop above.
				ui.After(func() { m.setStatus(item.ID, domain.TodoStatusDoing) })
			}
			if ui.Button("删除").Ghost().Small().Clicked() {
				m.deleteItem = deleteItem{open: true, id: item.ID, title: item.Title}
			}
		})
	})
}
