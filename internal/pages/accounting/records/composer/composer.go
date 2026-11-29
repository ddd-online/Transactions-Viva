// Package composer is the records page's 新增记录 / 编辑记录 dialog: the form a
// record is written in, and the draft it hands back to the page to save.
package composer

import (
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/datepicker"
	"transactions/internal/components/layout"
	"transactions/internal/components/selectbox"
	"transactions/internal/components/tagpicker"
	"transactions/internal/components/typography"
	"transactions/internal/domain"
	tpl "transactions/internal/pages/accounting/template"
)

// kindLabels is the order of the 类型 choice; a record's stored kind is its value
// in kindValue.
var kindLabels = domain.KindLabels(domain.TransactionKindChoices[:])

// markOutlier is the 标记 value that marks a record as an outlier.
const markOutlier = "离群值"

// markLabels are the 标记 choices. 无标记 clears the outlier flag.
var markLabels = [...]string{"无标记", markOutlier}

// Draft is what the dialog edits, and what it hands to the page to save. It is
// the page's shape of a record before validation: money as typed, the date as
// text, and the type as its label.
type Draft struct {
	EditingID   string // empty for a new record
	Kind        string // one of kindLabels
	Amount      string // yuan, as typed
	Category    string
	Description string
	Tags        []string
	Outlier     bool
	EventDate   string // YYYY-MM-DD, empty when nothing is linked
	Date        string // YYYY-MM-DD
}

// Spec is what the page hands the dialog each paint.
type Spec struct {
	// Categories is the 分类 choices for a type, in the page's order. current is
	// the draft's own category, which the list keeps even when it belongs to
	// another type: the form's autocomplete kept its text when the type
	// changed.
	Categories func(kind, current string) []string
	// TagOptions are the 标签 choices under a type and category; the dialog
	// asks again when either changes.
	TagOptions func(kind, category string) []string
	// Templates are the 模板 choices.
	Templates func() []tpl.Template
	// OnSave validates and writes the draft. A non-nil error keeps the dialog
	// open with the message under its fields.
	OnSave func(Draft) error
	// OnTemplate turns the dialog's repeating fields into a template; it returns
	// the stored one, with its id, and an error the dialog shows.
	OnTemplate func(tpl.Template) (tpl.Template, error)
}

// fields are the FormField scratch values, one per field; ui.FormField keeps its
// layout here between paints.
type fields struct {
	template    ui.FormFieldState
	date        ui.FormFieldState
	kind        ui.FormFieldState
	category    ui.FormFieldState
	tags        ui.FormFieldState
	mark        ui.FormFieldState
	eventDate   ui.FormFieldState
	description ui.FormFieldState
	amount      ui.FormFieldState
}

// State is the dialog's own state. Build it with New and keep it in the page's
// model.
type State struct {
	open        bool
	draft       Draft
	fields      fields
	tags        tagpicker.Field
	datePick    datepicker.State
	eventPick   datepicker.State
	mark        string
	templateID  string
	templateMsg string
	templateErr string
	err         string
}

// New builds the dialog's state and its identities.
func New() State {
	state := State{tags: tagpicker.New()}
	state.datePick = datepicker.NewState()
	state.eventPick = datepicker.NewState()
	return state
}

// IsOpen says whether the dialog is showing.
func (state *State) IsOpen() bool { return state.open }

// Open shows the dialog on a draft: a new record, or the one being edited.
func (state *State) Open(draft Draft) {
	state.open = true
	state.draft = draft
	state.templateID, state.templateMsg, state.templateErr, state.err = "", "", "", ""
	state.mark = ""
	if draft.Outlier {
		state.mark = markOutlier
	}
	state.tags.Close()
	state.datePick.Open, state.eventPick.Open = false, false
	state.tags.SetValues(draft.Tags)
}

// Close hides the dialog and everything it floats.
func (state *State) Close() {
	state.open = false
	state.tags.Close()
	state.datePick.Open, state.eventPick.Open = false, false
}

// View declares the dialog while it is open.
func (state *State) View(c ui.C, spec Spec) {
	title := "新增记录"
	if state.draft.EditingID != "" {
		title = "编辑记录"
	}
	ui.Modal(c, &state.open, title, ui.ModalSpec{Width: 640}, func() {
		ui.Column(c).FillWidth().Gap(14).Children(func() {
			state.templateField(c, spec)
			ui.Row(c).Gap(12).Children(func() {
				state.formField(c, &state.fields.date, "日期", func() {
					datepicker.Picker(c, &state.datePick,
						state.dateSpec("日期", "YYYY-MM-DD", &state.draft.Date, c.Bounds()))
				})
				state.formField(c, &state.fields.kind, "类型", func() {
					ui.Choice(c, &state.draft.Kind, kindLabels, nil).Grow(1)
				})
			})
			ui.Row(c).Gap(12).Children(func() {
				state.formField(c, &state.fields.category, "分类", func() {
					selectbox.Select(c, &state.draft.Category,
						spec.Categories(state.draft.Kind, state.draft.Category), nil).
						Placeholder("选择分类").Label("分类")
				})
				state.formField(c, &state.fields.tags, "标签", func() { state.multiSelect(c, spec) })
			})
			ui.Row(c).Gap(12).Children(func() {
				state.formField(c, &state.fields.mark, "标记", func() {
					selectbox.Select(c, &state.mark, markLabels[:], nil).Placeholder("选择标记")
				})
				state.formField(c, &state.fields.eventDate, "关联事件日期", func() {
					datepicker.Picker(c, &state.eventPick,
						state.dateSpec("关联事件日期", "请选择日期", &state.draft.EventDate, c.Bounds()))
				})
			})
			state.wideFormField(c, &state.fields.description, "描述", func() {
				ui.TextField(c, &state.draft.Description, "描述", "例如：午餐 · 公司楼下")
			})
			state.wideFormField(c, &state.fields.amount, "金额", func() {
				ui.TextField(c, &state.draft.Amount, "金额", "0.00").Mono()
			})
			if state.err != "" {
				layout.StatusLine(c, state.err, func(c ui.C) {
					typography.Caption(c, state.err).Color(c.Theme().Danger)
				})
			}
			ui.Divider(c)
		})
	}, func() {
		if ui.Button(c, "取消").Outline().Clicked() {
			state.open = false
		}
		action := "创建"
		if state.draft.EditingID != "" {
			action = "保存"
		}
		if ui.Button(c, action).Clicked() {
			state.save(spec)
		}
	})
}

// templateField is the 模板 row: the template picker and 保存为模板.
func (state *State) templateField(c ui.C, spec Spec) {
	state.wideFormField(c, &state.fields.template, "模板", func() {
		ui.Row(c).Gap(8).Children(func() {
			templates := spec.Templates()
			ids := make([]string, len(templates))
			for index := range templates {
				ids[index] = templates[index].ID
			}
			name := func(id string) string {
				for _, template := range templates {
					if template.ID == id {
						return template.Name
					}
				}
				return id
			}
			pick := selectbox.Select(c, &state.templateID, ids, name).Grow(1)
			if len(ids) == 0 {
				// A workspace starts without templates; the field says so
				// instead of looking ready and ignoring every press.
				pick = pick.Placeholder("还没有模板")
			} else {
				pick = pick.Placeholder("选择模板")
			}
			if pick.Changed() {
				state.applyTemplate(spec)
			}
			if ui.Button(c, "保存为模板").Secondary().Clicked() {
				state.saveTemplate(spec)
			}
		})
	})
	if state.templateMsg != "" {
		typography.Caption(c, state.templateMsg).Color(c.Theme().Success)
	}
	if state.templateErr != "" {
		typography.Caption(c, state.templateErr).Color(c.Theme().Danger)
	}
}

// formField declares one half of a two-column form row with Viva's FormField,
// which owns the title and the control rhythm. Basis(0) makes both halves share
// the row equally instead of letting the wider control take more than its share.
func (state *State) formField(c ui.C, field *ui.FormFieldState, label string, body func()) {
	ui.FormField(c, field, label).Grow(1).Basis(0).Height(formFieldHeight).Children(body)
}

// wideFormField is a FormField that takes the dialog's whole width.
func (state *State) wideFormField(c ui.C, field *ui.FormFieldState, label string, body func()) {
	ui.FormField(c, field, label).FillWidth().Height(formFieldHeight).Children(body)
}

// formFieldHeight is the compact form row: the FormField title and its 32 px
// control. FormField reserves description and error rows by default, which this
// dialog does not use, so the fixed row keeps the modal's density.
const formFieldHeight float32 = 64

// dateSpec is the dialog's single-day picker: the toolbar's DatePicker fixed to
// days, without the grain choice and the period arrows; it writes the day it is
// given back into value and closes.
func (state *State) dateSpec(label, placeholder string, value *string, viewport gfx.Rect) datepicker.Spec {
	return datepicker.Spec{
		Label: label, Placeholder: placeholder, Start: *value,
		Grain: datepicker.ByDay, Fill: true, CloseOnPick: true,
		Viewport: viewport,
		OnRange:  func(start, _ string) { *value = start },
	}
}

// multiSelect paints the 标签 field and copies a press's result into the draft.
func (state *State) multiSelect(c ui.C, spec Spec) {
	state.tags.View(c, tagpicker.Spec{
		Options: func() []string {
			if spec.TagOptions == nil {
				return nil
			}
			return spec.TagOptions(state.draft.Kind, state.draft.Category)
		},
		AllowCreate: true,
		OnChange: func(tags []string) {
			state.draft.Tags = append(state.draft.Tags[:0], tags...)
		},
	})
}

// Editor is the native editor of the tags query while the field is focused, for
// Config.TextInput.
func (state *State) Editor(id gfx.ID) *text.Editor {
	if !state.open {
		return nil
	}
	return state.tags.Editor(id)
}

// Key routes the tags popup's navigation keys and returns the words typed into
// it; Config.OnKey reaches this through the page.
func (state *State) Key(event gfx.KeyEvent) gfx.EventResult {
	if !state.open {
		return gfx.EventResult{}
	}
	if event.Key == gfx.KeyEscape && (state.datePick.Open || state.eventPick.Open) {
		state.datePick.Open, state.eventPick.Open = false, false
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	for _, pick := range []*datepicker.State{&state.datePick, &state.eventPick} {
		if pick.Open {
			if result := pick.Key(event); result.Handled {
				return result
			}
		}
	}
	result, handled := state.tags.Key(event)
	if !handled {
		return gfx.EventResult{}
	}
	state.draft.Tags = append(state.draft.Tags[:0], state.tags.Values()...)
	return result
}

// Scroll moves the tags popup while it is open.
func (state *State) Scroll(event gfx.ScrollEvent) gfx.EventResult {
	if !state.open || !state.tags.Scroll(event) {
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

// applyTemplate copies the type, category, description and tags of the chosen
// template into the draft; the date, amount and marks stay as the user set them.
func (state *State) applyTemplate(spec Spec) {
	if spec.Templates == nil {
		return
	}
	for _, entry := range spec.Templates() {
		if entry.ID != state.templateID {
			continue
		}
		state.draft.Kind = domain.TransactionKindLabel(entry.Kind)
		state.draft.Category = entry.Category
		state.draft.Description = entry.Description
		state.draft.Tags = append(state.draft.Tags[:0], entry.Tags...)
		state.tags.SetValues(entry.Tags)
		return
	}
}

// saveTemplate hands the dialog's repeating fields to the page as a template and
// selects what it stored.
func (state *State) saveTemplate(spec Spec) {
	if spec.OnTemplate == nil {
		return
	}
	name := state.draft.Kind + " · " + strings.TrimSpace(state.draft.Category)
	if strings.TrimSpace(state.draft.Category) == "" {
		name = state.draft.Kind + " · 模板"
	}
	stored, err := spec.OnTemplate(tpl.Template{
		Name:        name,
		Kind:        string(domain.TransactionKindForLabel(state.draft.Kind)),
		Category:    strings.TrimSpace(state.draft.Category),
		Description: strings.TrimSpace(state.draft.Description),
		Tags:        state.tags.Values(),
		Outlier:     state.mark == markOutlier,
	})
	if err != nil {
		state.templateMsg, state.templateErr = "", "模板保存失败："+err.Error()
		return
	}
	state.templateID = stored.ID
	state.templateMsg, state.templateErr = "模板已保存", ""
}

// save validates the draft through the page and closes when it took it.
func (state *State) save(spec Spec) {
	if spec.OnSave == nil {
		return
	}
	draft := state.draft
	draft.Outlier = state.mark == markOutlier
	draft.Tags = state.tags.Values()
	if err := spec.OnSave(draft); err != nil {
		state.err = err.Error()
		return
	}
	state.err = ""
	state.open = false
}
