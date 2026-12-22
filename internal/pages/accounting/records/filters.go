package records

import (
	"fmt"
	"slices"
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/layout"
	"transactions/internal/components/selectbox"
	"transactions/internal/components/tagpicker"
	"transactions/internal/components/typography"
	"transactions/internal/domain"
	"transactions/internal/icons"
)

// filterKindValues are the choices of a condition's type field. The empty
// value leaves the type unconstrained.
var filterKindValues = [...]string{"", kindExpense, kindIncome, kindTransfer}

// filterCondition is one AND group of the records filter: every field that is
// set must match the same record. The applied conditions are OR-ed together.
type filterCondition struct {
	kind     string   // stored transaction type; empty means any
	category string   // exact category; empty means any
	tags     []string // every listed tag must be on the record; empty means any
	contains string   // case-insensitive substring of the description
}

// filterDraftCondition is one condition in the dialog: its editable values
// and the tag picker whose popup, query editor and selection belong to that
// row. Applied conditions keep only the plain filterCondition values.
type filterDraftCondition struct {
	filterCondition
	tagPick tagpicker.Field
}

func newFilterDraftCondition(condition filterCondition) *filterDraftCondition {
	draft := &filterDraftCondition{filterCondition: filterCondition{
		kind:     condition.kind,
		category: condition.category,
		tags:     append([]string(nil), condition.tags...),
		contains: condition.contains,
	}}
	draft.tagPick = tagpicker.New()
	draft.tagPick.SetValues(draft.tags)
	return draft
}

// filterOptionLabel names an optional Select's empty value.
func filterOptionLabel(value string) string {
	if value == "" {
		return "不限"
	}
	return value
}

// filterKindLabel is the type field's name for its stored value.
func filterKindLabel(kind string) string {
	if kind == "" {
		return "不限"
	}
	return kindLabel(kind)
}

// filterSummary is the toolbar caption for the applied conditions. Each
// condition reads as its AND group; several groups are joined by 或.
func (m *Model) filterSummary() string {
	parts := make([]string, 0, len(m.filters))
	for _, condition := range m.filters {
		summary := filterConditionSummary(condition)
		if len(m.filters) > 1 {
			summary = "(" + summary + ")"
		}
		parts = append(parts, summary)
	}
	return "已筛选：" + strings.Join(parts, " 或 ")
}

func filterConditionSummary(condition filterCondition) string {
	parts := make([]string, 0, 4)
	if condition.kind != "" {
		parts = append(parts, kindLabel(condition.kind))
	}
	if condition.category != "" {
		parts = append(parts, "分类："+condition.category)
	}
	if len(condition.tags) > 0 {
		parts = append(parts, "标签："+strings.Join(condition.tags, "、"))
	}
	if condition.contains != "" {
		parts = append(parts, "描述包含：“"+condition.contains+"”")
	}
	return strings.Join(parts, " 且 ")
}

// filtersActive reports whether any condition is applied.
func (m *Model) filtersActive() bool { return len(m.filters) > 0 }

// matchesConditions reports whether the record satisfies at least one of the
// conditions, each of which requires all of its own fields to match.
func (rec record) matchesConditions(conditions []filterCondition) bool {
	for _, condition := range conditions {
		if condition.kind != "" && rec.kind != condition.kind {
			continue
		}
		if condition.category != "" && rec.category != condition.category {
			continue
		}
		tagMatched := true
		for _, tag := range condition.tags {
			if !slices.Contains(rec.tags, tag) {
				tagMatched = false
				break
			}
		}
		if !tagMatched {
			continue
		}
		if condition.contains != "" &&
			!strings.Contains(strings.ToLower(rec.description), strings.ToLower(condition.contains)) {
			continue
		}
		return true
	}
	return false
}

// filterOpen initialises the dialog from the applied conditions. An empty
// filter starts with one blank condition, ready to fill.
func (m *Model) openFilters() {
	m.filterDraft = m.filterDraft[:0]
	for _, condition := range m.filters {
		m.filterDraft = append(m.filterDraft, newFilterDraftCondition(condition))
	}
	if len(m.filterDraft) == 0 {
		m.filterDraft = append(m.filterDraft, newFilterDraftCondition(filterCondition{}))
	}
	m.filterRevealLast = false
	m.filterOpen = true
}

// applyFilters commits the draft. Blank conditions are dropped so an unfilled
// modal leaves the table unfiltered instead of matching everything.
func (m *Model) applyFilters() {
	conditions := make([]filterCondition, 0, len(m.filterDraft))
	for _, draft := range m.filterDraft {
		if draft == nil {
			continue
		}
		tags := make([]string, 0, len(draft.tags))
		for _, tag := range draft.tags {
			tag = strings.TrimSpace(tag)
			if tag != "" && !slices.Contains(tags, tag) {
				tags = append(tags, tag)
			}
		}
		condition := filterCondition{
			kind:     draft.kind,
			category: strings.TrimSpace(draft.category),
			tags:     tags,
			contains: strings.TrimSpace(draft.contains),
		}
		if condition.kind == "" && condition.category == "" &&
			len(condition.tags) == 0 && condition.contains == "" {
			continue
		}
		conditions = append(conditions, condition)
	}
	m.filters = conditions
	m.filterOpen = false
	m.filterRevealLast = false
	m.refilter()
}

// clearFilters removes both the applied conditions and the dialog's draft,
// keeping the ledger and time range the user chose.
func (m *Model) clearFilters() {
	m.filters = nil
	m.filterDraft = []*filterDraftCondition{newFilterDraftCondition(filterCondition{})}
	m.filterOpen = false
	m.filterRevealLast = false
	m.refilter()
}

// addFilterCondition appends an empty OR group and asks the next paint to
// reveal it at the end of the scrolling list.
func (m *Model) addFilterCondition() {
	m.filterDraft = append(m.filterDraft, newFilterDraftCondition(filterCondition{}))
	m.filterRevealLast = true
}

// removeFilterCondition deletes one OR group, keeping a blank one if the last
// visible group is removed.
func (m *Model) removeFilterCondition(index int) {
	if index < 0 || index >= len(m.filterDraft) {
		return
	}
	m.filterDraft = append(m.filterDraft[:index], m.filterDraft[index+1:]...)
	if len(m.filterDraft) == 0 {
		m.filterDraft = append(m.filterDraft, newFilterDraftCondition(filterCondition{}))
	}
}

// filterCategoryChoices are the workspace's configured categories under kind,
// plus categories that only existing records name, and an empty 不限 row. The
// configured labels come from the workspace read, so the list is populated
// even when the current range has no records yet.
func (m *Model) filterCategoryChoices(kind, current string) []string {
	choices := make([]string, 0, len(m.labels.Categories)+len(m.records)+1)
	choices = append(choices, "")
	for _, category := range m.labels.Categories {
		if kind != "" && category.TransactionType != kind {
			continue
		}
		if !slices.Contains(choices, category.Name) {
			choices = append(choices, category.Name)
		}
	}
	for _, rec := range m.records {
		if kind != "" && rec.kind != kind {
			continue
		}
		if !slices.Contains(choices, rec.category) {
			choices = append(choices, rec.category)
		}
	}
	if current != "" && !slices.Contains(choices, current) {
		choices = append(choices, current)
	}
	return choices
}

// filterTagChoices are the tags configured under the condition's type and
// category, plus tags carried by existing records under that type and
// category. The configured labels come from the workspace read, so the picker
// has options even when the current range is empty.
func (m *Model) filterTagChoices(kind, category string) []string {
	choices := make([]string, 0, len(m.labels.Tags)+len(m.records)+1)
	// Tags already carried by records come first: they are the values this
	// range actually has, and the picker shows only its first MaxRows rows.
	for _, rec := range m.records {
		if kind != "" && rec.kind != kind {
			continue
		}
		if category != "" && rec.category != category {
			continue
		}
		for _, tag := range rec.tags {
			if !slices.Contains(choices, tag) {
				choices = append(choices, tag)
			}
		}
	}
	for _, tag := range m.labels.Tags {
		tagCategory, tagKind, ok := domain.ParseLabelKey(tag.CategoryTransactionType)
		if !ok {
			continue
		}
		if kind != "" && string(tagKind) != kind {
			continue
		}
		if category != "" && tagCategory != category {
			continue
		}
		if !slices.Contains(choices, tag.Name) {
			choices = append(choices, tag.Name)
		}
	}
	return choices
}

// retainFilterTags keeps only the selected tags that the narrowed option list
// still offers, preserving their order and dropping duplicates.
func retainFilterTags(tags, choices []string) []string {
	kept := make([]string, 0, len(tags))
	for _, tag := range tags {
		if slices.Contains(choices, tag) && !slices.Contains(kept, tag) {
			kept = append(kept, tag)
		}
	}
	return kept
}

// filterKindChanged drops a category or tags that no longer belong under the
// chosen type, so a condition cannot silently hold values its options hide.
func (m *Model) filterKindChanged(condition *filterDraftCondition) {
	if condition.category != "" &&
		!slices.Contains(m.filterCategoryChoices(condition.kind, ""), condition.category) {
		condition.category = ""
	}
	condition.tags = retainFilterTags(condition.tags,
		m.filterTagChoices(condition.kind, condition.category))
	condition.tagPick.SetValues(condition.tags)
}

// filterCategoryChanged drops tags that no longer belong under the chosen
// category.
func (m *Model) filterCategoryChanged(condition *filterDraftCondition) {
	condition.tags = retainFilterTags(condition.tags,
		m.filterTagChoices(condition.kind, condition.category))
	condition.tagPick.SetValues(condition.tags)
}

// filterView is the toolbar's 筛选记录 modal. A condition is one AND group;
// conditions are OR-ed. Only 应用筛选 commits the draft.
func (m *Model) filterView() {
	if !m.filterOpen {
		return
	}
	typeFocus := ui.ID()
	ui.Modal(&m.filterOpen, "筛选记录", ui.ModalSpec{
		Width: 720, InitialFocus: typeFocus,
	}, func() {
		ui.Column().FillWidth().Gap(layout.BlockGap).Children(func() {
			scroll := ui.Scroll().FillWidth().MaxHeight(360).Scrollbars()
			if m.filterRevealLast {
				scroll.ScrollState().ScrollToEnd()
				m.filterRevealLast = false
			}
			scroll.Children(func() {
				ui.Column().FillWidth().Gap(layout.Gap).Children(func() {
					removeAt := -1
					for index, condition := range m.filterDraft {
						if m.filterConditionEditor(index, condition, typeFocus) {
							removeAt = index
						}
						if index < len(m.filterDraft)-1 {
							ui.Row().FillWidth().Items(ui.Center).Justify(ui.Center).Children(func() {
								typography.Caption("或")
							})
						}
					}
					if removeAt >= 0 {
						m.removeFilterCondition(removeAt)
					}
				})
			})
			ui.Row().FillWidth().Children(func() {
				if ui.Button("添加条件").Secondary().Icon(icons.Plus).Clicked() {
					m.addFilterCondition()
				}
			})
		})
	}, func() {
		ui.Row().FillWidth().Gap(layout.Gap).Items(ui.Center).Children(func() {
			if m.filtersActive() {
				if ui.Button("清除筛选").Ghost().Clicked() {
					m.clearFilters()
				}
			}
			ui.Spacer()
			if ui.Button("取消").Secondary().Clicked() {
				m.filterOpen = false
			}
			if ui.Button("应用筛选").Clicked() {
				m.applyFilters()
			}
		})
	})
}

// filterConditionEditor paints one AND group and reports the delete press to
// the caller after the whole list has been declared.
func (m *Model) filterConditionEditor(index int, condition *filterDraftCondition, initialFocus gfx.ID) bool {
	if condition == nil {
		return false
	}
	theme := ui.PageTheme()
	number := index + 1
	removed := false
	// Each condition owns a tag multi-select with its own input and popup
	// identities; key the card so two conditions never share that popup.
	ui.KeyInt(index)
	ui.Column().FillWidth().Pad(layout.BlockGap).Gap(layout.Gap).
		Background(theme.Muted).Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Row().FillWidth().Items(ui.Center).Children(func() {
			typography.BodyStrong(fmt.Sprintf("条件 %d", number))
			ui.Spacer()
			if len(m.filterDraft) > 1 {
				if ui.Button(fmt.Sprintf("删除条件 %d", number)).Ghost().Small().Clicked() {
					removed = true
				}
			}
		})
		ui.Row().FillWidth().Gap(layout.Gap).Children(func() {
			// 标签 carries chips and two lines of placeholder; 描述包含 carries
			// free text. They take a little more room than the two short-select
			// columns so neither clips at the modal's narrow width.
			ui.Column().Grow(3).Basis(0).Gap(4).Children(func() {
				typography.Caption("类型")
				var opts []ui.Option
				if index == 0 && !initialFocus.IsZero() {
					opts = append(opts, ui.WithID(initialFocus))
				}
				if selectbox.Select(&condition.kind, filterKindValues[:], filterKindLabel, opts...).
					Label(fmt.Sprintf("条件 %d 类型", number)).FillWidth().Changed() {
					m.filterKindChanged(condition)
				}
			})
			ui.Column().Grow(3).Basis(0).Gap(4).Children(func() {
				typography.Caption("分类")
				if selectbox.Select(&condition.category,
					m.filterCategoryChoices(condition.kind, condition.category), filterOptionLabel).
					Label(fmt.Sprintf("条件 %d 分类", number)).FillWidth().Changed() {
					m.filterCategoryChanged(condition)
				}
			})
			ui.Column().Grow(4).Basis(0).Gap(4).Children(func() {
				typography.Caption("标签")
				choices := m.filterTagChoices(condition.kind, condition.category)
				placeholder := "选择标签"
				disabled := len(choices) == 0 && len(condition.tags) == 0
				if disabled {
					placeholder = "没有可选标签"
				}
				condition.tagPick.View(tagpicker.Spec{
					Label:       fmt.Sprintf("条件 %d 标签", number),
					Placeholder: placeholder,
					Disabled:    disabled,
					Options: func() []string {
						return choices
					},
					OnChange: func(tags []string) {
						condition.tags = append(condition.tags[:0], tags...)
					},
				})
			})
			ui.Column().Grow(4).Basis(0).Gap(4).Children(func() {
				typography.Caption("描述包含")
				field := ui.TextField(&condition.contains,
					fmt.Sprintf("条件 %d 描述包含", number), "描述中的任意字符").FillWidth()
				if field.Submitted() {
					m.applyFilters()
				}
			})
		})
	})
	return removed
}
