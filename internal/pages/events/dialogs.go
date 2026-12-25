package events

import (
	"fmt"

	"github.com/vivaui/viva/ui"

	"transactions/internal/components/datepicker"
	"transactions/internal/components/imageviewer"
	"transactions/internal/components/layout"
	"transactions/internal/components/typography"
)

// addDialog is 新增事件: a day and an optional title. 新增 without a day is
// disabled, as the dialog's confirm was.
func (m *Model) addDialog() {
	ui.Modal(&m.add.open, "新增事件", ui.ModalSpec{Width: 420}, func() {
		ui.Column().FillWidth().Gap(layout.BlockGap).Children(func() {
			ui.Column().FillWidth().Gap(4).Children(func() {
				typography.Caption("日期")
				datepicker.Picker(&m.add.pick, datepicker.Spec{
					Label:       "日期",
					Start:       m.add.date,
					Grain:       datepicker.ByDay,
					CloseOnPick: true,
					Viewport:    m.bounds,
					Fill:        true,
					OnRange: func(start, _ string) {
						m.add.date = start
					},
				})
			})
			ui.Column().FillWidth().Gap(4).Children(func() {
				typography.Caption("标题")
				ui.TextField(&m.add.title, "标题", "例如：公司年会").AutoFocus()
			})
		})
	}, func() {
		ui.Row().Gap(layout.Gap).Justify(ui.End).Children(func() {
			if ui.Button("取消").Secondary().Clicked() {
				m.add.open = false
			}
			if ui.Button("创建").Primary().Disabled(m.add.date == "").Clicked() {
				m.submitAdd()
			}
		})
	})
}

// deleteEventDialog confirms deleting a day's event, including its pictures.
func (m *Model) deleteEventDialog() {
	ui.Modal(&m.deleteEvent.open, "删除事件「"+m.deleteEvent.title+"」？",
		ui.ModalSpec{Width: 420, Description: "事件里的图片会一并删除。"}, nil, func() {
			ui.Row().Gap(layout.Gap).Justify(ui.End).Children(func() {
				if ui.Button("取消").Secondary().Clicked() {
					m.deleteEvent.open = false
				}
				if ui.Button("删除").Danger().Clicked() {
					m.confirmDeleteEvent()
				}
			})
		})
}

// deleteImageDialog confirms deleting one picture.
func (m *Model) deleteImageDialog() {
	ui.Modal(&m.deleteImage.open, "删除这张图片？",
		ui.ModalSpec{Width: 420}, nil, func() {
			ui.Row().Gap(layout.Gap).Justify(ui.End).Children(func() {
				if ui.Button("取消").Secondary().Clicked() {
					m.deleteImage.open = false
				}
				if ui.Button("删除").Danger().Clicked() {
					m.confirmDeleteImage()
				}
			})
		})
}

// previewDialog is the lightbox: the picture at fit size in a dialog shaped like
// it, a wheel zoom and a drag, with 上一张 / 下一张 and the arrow keys to move
// through the day's list. The modal itself closes on Escape and on a press
// outside it. The viewer is the notes page's too, so a picture opens at the same
// size on both pages.
func (m *Model) previewDialog() {
	if image, ok := m.mainImage(); ok && m.viewer.Shown() {
		m.viewer.Show(m.previewPicture(image))
	}
	m.viewer.View(imageviewer.Spec{
		Title: "事件图片",
		Label: "事件图片预览",
		Keys:  m.previewKeys,
		Footer: func() {
			ui.Row().FillWidth().Gap(layout.Gap).Items(ui.Center).Children(func() {
				if ui.Button("上一张").Secondary().Clicked() {
					m.stepPreview(-1)
				}
				ui.Spacer()
				typography.Caption(fmt.Sprintf("%d / %d", m.preview.index+1, len(m.images)))
				ui.Spacer()
				if ui.Button("下一张").Secondary().Clicked() {
					m.stepPreview(1)
				}
			})
		},
	})
}
