// Package tagpicker is the 标签 multi-select: the chips in the field, the query
// input, the popup with its options and the create row, and the keyboard and
// wheel routing the popup needs. A page gives it the options that apply to the
// current type and category and reads the chosen values back after a paint.
package tagpicker

import (
	"fmt"
	"slices"
	"sync"

	viva "github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// Field is one 标签 multi-select and the values it holds. Build it with New and
// keep it in the page's model.
type Field struct {
	feature   gfx.Scope
	optionIDs gfx.Scope
	removeIDs gfx.Scope
	input     gfx.ID
	trigger   gfx.ID
	dismiss   gfx.ID
	scope     gfx.ID
	state     viva.MultiSelectState
	options   []string
	disabled  bool
}

var (
	// Each Field needs option and remove scopes that are unique across the
	// window. A gfx.Tree numbers its scopes from zero, so two Fields with a
	// private tree would otherwise give their popup rows the same identities:
	// a press in one picker would also choose a row in the other. Fields share
	// one identity tree and take a fresh feature name from it.
	tagTreeMu  sync.Mutex
	tagTree    gfx.Tree
	tagTreeSeq uint64
)

// Spec is what one paint needs from the page.
type Spec struct {
	// Label, Placeholder and MaxRows are the field's words and the popup's
	// height. Empty values take the 标签 defaults, so the common case only
	// names its options.
	Label       string
	Placeholder string
	MaxRows     int
	// Options are the choices for the current type and category. The field
	// asks once per paint; a changed list replaces the popup's rows while the
	// chosen values stay.
	Options func() []string
	// AllowCreate lets typing a missing word add it as an option.
	AllowCreate bool
	Disabled    bool
	// OnChange receives the chosen tags after a pointer press that changed
	// them. A page that also routes keys reads Values after a handled key.
	OnChange func(values []string)
}

// The field is the 标签 control, so its default words and its popup's layer are
// the component's, not the page's.
const (
	defaultLabel       = "标签"
	defaultPlaceholder = "选择一个或多个标签"
	defaultMaxRows     = 7
	dialogLayer        = 20
)

// New builds a field with identities of its own.
func New() Field {
	var field Field
	tagTreeMu.Lock()
	tagTreeSeq++
	field.feature = tagTree.Sub(0, tagTree.Name(fmt.Sprintf("tag-picker-%d", tagTreeSeq)))
	field.optionIDs = tagTree.Sub(field.feature, tagTree.Name("option"))
	field.removeIDs = tagTree.Sub(field.feature, tagTree.Name("remove"))
	tagTreeMu.Unlock()
	field.state.MatchCaseInsensitive = true
	return field
}

// View paints the field. A press that changes the values calls Spec.OnChange
// inside the same paint; the field owns the values and the page sets them with
// SetValues when the draft changes outside the field (opening a record,
// applying a template).
func (f *Field) View(spec Spec) {
	var options []string
	if spec.Options != nil {
		options = spec.Options()
	}
	f.setOptions(options)
	f.state.AllowCreate = spec.AllowCreate
	f.disabled = spec.Disabled
	if f.disabled {
		f.state.Open = false
	}
	label, placeholder, maxRows := spec.Label, spec.Placeholder, spec.MaxRows
	if label == "" {
		label = defaultLabel
	}
	if placeholder == "" {
		placeholder = defaultPlaceholder
	}
	if maxRows <= 0 {
		maxRows = defaultMaxRows
	}

	// These four are focus and input identities, so they come from the page's
	// tree rather than the component's option scopes.
	f.input = ui.ID()
	f.trigger = ui.ID()
	f.dismiss = ui.ID()
	f.scope = ui.ID()

	changed := false
	// The page decides the layer: a dialog paints over the page, so its field
	// and popup have to sit above the dialog's own layer.
	ui.Slot().FillWidth().Height(ui.PageTheme().Metrics.ControlHeight).Draw(func(d *ui.DrawContext) {
		viva.PaintMultiSelect(d.Canvas, *d.Theme, d.Rect, &f.state, viva.MultiSelectOptions{
			InputID: f.input, TriggerID: f.trigger,
			DismissID: f.dismiss, Scope: f.scope,
			OptionIDs: f.optionIDs, RemoveIDs: f.removeIDs,
			Label: label, Placeholder: placeholder,
			EmptyLabel: "没有匹配项", CreatePrefix: "创建：",
			Viewport: ui.PageBounds(), Layer: dialogLayer,
			Disabled: f.disabled, MaxRows: maxRows,
		})
		if f.disabled {
			return
		}
		switch {
		case d.Canvas.Clicked(f.input):
			f.state.Open, changed = true, true
		case d.Canvas.Clicked(f.trigger):
			f.state.Open, changed = !f.state.Open, true
		case d.Canvas.Clicked(f.dismiss):
			f.state.Open, changed = false, true
		default:
			if index, ok := d.Canvas.ClickedIn(f.optionIDs); ok {
				changed = f.state.Choose(index) || changed
			}
			if index, ok := d.Canvas.ClickedIn(f.removeIDs); ok {
				changed = f.state.Remove(index) || changed
			}
		}
		if changed {
			if spec.OnChange != nil {
				spec.OnChange(f.Values())
			}
			d.Canvas.RequestFrame()
		}
	})
}

// Values are the chosen tags, in the order the field shows them.
func (f *Field) Values() []string {
	return append([]string(nil), f.state.Values()...)
}

// SetValues replaces the chosen tags, as opening a record or applying a
// template does, and closes the popup with its query cleared.
func (f *Field) SetValues(values []string) {
	f.state.Open = false
	query := &f.state.Query
	query.ReplaceRange(text.Range{Start: 0, End: query.RuneCount()}, "")
	f.state.SetValues(values)
}

// Close hides the popup.
func (f *Field) Close() { f.state.Open = false }

// Editor is the native query editor while the field has the focus, for the
// shell's text input provider.
func (f *Field) Editor(id gfx.ID) *text.Editor {
	if id != f.input {
		return nil
	}
	return &f.state.Query
}

// Key routes the popup's navigation keys. handled is false for a key the field
// does not own, so the page can pass it on.
func (f *Field) Key(event gfx.KeyEvent) (result gfx.EventResult, handled bool) {
	if f.disabled {
		return gfx.EventResult{}, false
	}
	if event.Target != f.input &&
		(!f.state.Open || event.Key != gfx.KeyEscape && event.Key != gfx.KeyTab) {
		return gfx.EventResult{}, false
	}
	return f.state.Key(event), true
}

// Scroll moves the popup while it is open.
func (f *Field) Scroll(event gfx.ScrollEvent) bool {
	return !f.disabled && f.state.Open && f.state.Wheel(event)
}

// setOptions replaces the popup's choices when the page gives it a new list.
func (f *Field) setOptions(values []string) {
	if slices.Equal(f.options, values) {
		return
	}
	f.options = append(f.options[:0], values...)
	choices := make([]viva.MultiSelectOption, len(values))
	for index, value := range values {
		choices[index] = viva.MultiSelectOption{Value: value, Label: value}
	}
	f.state.SetOptions(choices)
}
