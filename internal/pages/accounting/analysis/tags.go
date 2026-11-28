package analysis

import (
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/tagpicker"
	"transactions/internal/domain"
)

// tagField paints the curve's 标签 field. Its choices follow the selected
// transaction type and, when set, category. A tag the line already names stays
// visible in the field and in the popup even when the category no longer offers
// it: the shared field keeps its selected values, so the edit can remove them
// rather than silently dropping them.
func (m *Model) tagField(c ui.C) {
	options := m.lineTagOptions()
	disabled := len(options) == 0 && len(m.form.lineTags) == 0
	placeholder := ""
	if disabled {
		placeholder = "该类型下暂无标签"
	}
	m.tagSelect.View(c, tagpicker.Spec{
		Label: "曲线标签", Placeholder: placeholder, MaxRows: 5,
		Options:  func() []string { return options },
		Disabled: disabled,
		OnChange: func([]string) { m.syncLineTags() },
	})
}

// syncLineTags copies the field's chosen tags into the curve form.
func (m *Model) syncLineTags() {
	m.form.lineTags = append(m.form.lineTags[:0], m.tagSelect.Values()...)
}

// lineTagOptions are the choices for the current type and category. With no
// category, all of the type's tags are available (with names de-duplicated).
func (m *Model) lineTagOptions() []string {
	kind := m.lineKindValue()
	category := strings.TrimSpace(m.form.lineCategory)
	if category != "" {
		return m.tagKeyed[domain.LabelKey(category, domain.TransactionKind(kind))]
	}
	seen := map[string]bool{}
	options := make([]string, 0, len(m.tagsByKind[kind]))
	for _, tag := range m.tagsByKind[kind] {
		if seen[tag] {
			continue
		}
		seen[tag] = true
		options = append(options, tag)
	}
	return options
}

// setTags replaces the selected values when the dialog opens.
func (m *Model) setTags(values []string) {
	m.tagSelect.SetValues(values)
	m.syncLineTags()
}

// resetTagSelect clears the query and the selected values after a type or
// category change.
func (m *Model) resetTagSelect() {
	m.tagSelect.SetValues(nil)
	m.form.lineTags = nil
}

// Key routes the tag popup's navigation keys and query while the curve dialog is
// open. Config.OnKey reaches this through the accounting page.
func (m *Model) Key(event gfx.KeyEvent) gfx.EventResult {
	// A focused chart is stepped with the arrows, Home and End.
	if !m.chartHit.IsZero() && event.Target == m.chartHit {
		return m.chartKey(event)
	}
	if !m.dialogOpen || m.modal != modalLine {
		return m.pageScroll.Key(event)
	}
	result, handled := m.tagSelect.Key(event)
	if !handled {
		return gfx.EventResult{}
	}
	m.syncLineTags()
	return result
}

// Scroll moves the tag popup while it is open.
func (m *Model) Scroll(event gfx.ScrollEvent) gfx.EventResult {
	if !m.dialogOpen || m.modal != modalLine || !m.tagSelect.Scroll(event) {
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

// TagsEditor is the native editor of the tag query while the field is focused,
// for Config.TextInput.
func (m *Model) TagsEditor(id gfx.ID) *text.Editor {
	if !m.dialogOpen || m.modal != modalLine {
		return nil
	}
	return m.tagSelect.Editor(id)
}
