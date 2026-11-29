package composer

import (
	"errors"
	"testing"

	"github.com/vivaui/viva/ui"

	"transactions/internal/domain"
	tpl "transactions/internal/pages/accounting/template"
	"transactions/internal/pages/pagetest"
)

// TestTemplateAppliesToTheDraft checks a chosen template fills the repeating
// fields and leaves the date and amount alone.
func TestTemplateAppliesToTheDraft(t *testing.T) {
	state := New()
	state.Open(Draft{Kind: "收入", Amount: "12.00", Date: "2026-01-02"})
	spec := Spec{Templates: func() []tpl.Template {
		return []tpl.Template{{
			ID: "t1", Name: "午餐", Kind: string(domain.KindExpense), Category: "餐饮美食",
			Description: "午餐", Tags: []string{"日常"},
		}}
	}}
	state.templateID = "t1"
	state.applyTemplate(spec)
	if state.draft.Kind != "支出" || state.draft.Category != "餐饮美食" ||
		state.draft.Description != "午餐" || len(state.draft.Tags) != 1 || state.draft.Tags[0] != "日常" {
		t.Fatalf("template did not fill the draft: %+v", state.draft)
	}
	if state.draft.Amount != "12.00" || state.draft.Date != "2026-01-02" {
		t.Fatalf("template changed the amount or the date: %+v", state.draft)
	}
}

// TestSaveKeepsTheDialogOpenOnError checks the page's validation message stays
// on screen, and a taken draft closes the dialog.
func TestSaveKeepsTheDialogOpenOnError(t *testing.T) {
	state := New()
	state.Open(Draft{Kind: "支出", Date: "2026-01-02"})

	failure := errors.New("请填写分类")
	state.save(Spec{OnSave: func(Draft) error { return failure }})
	if !state.IsOpen() {
		t.Fatal("a rejected draft closed the dialog")
	}
	if state.err != failure.Error() {
		t.Fatalf("error shown = %q", state.err)
	}

	saved := false
	state.save(Spec{OnSave: func(Draft) error { saved = true; return nil }})
	if !saved || state.IsOpen() {
		t.Fatal("a taken draft kept the dialog open")
	}
}

// TestSaveTemplateReportsTheStoredTemplate checks the dialog selects what the
// page stored and says so.
func TestSaveTemplateReportsTheStoredTemplate(t *testing.T) {
	state := New()
	state.Open(Draft{Kind: "支出", Category: "餐饮美食", Description: "午餐", Date: "2026-01-02"})
	state.saveTemplate(Spec{OnTemplate: func(one tpl.Template) (tpl.Template, error) {
		one.ID = "tpl-1"
		return one, nil
	}})
	if state.templateID != "tpl-1" || state.templateMsg != "模板已保存" {
		t.Fatalf("saving a template left %+v", state)
	}
}

// TestEmptyTemplatesSaysSo: a workspace without templates gets a disabled field
// that names the state, not a field that looks ready and ignores every press.
func TestEmptyTemplatesSaysSo(t *testing.T) {
	state := New()
	state.Open(Draft{Kind: "支出", Date: "2026-01-02"})
	driver := pagetest.Run(t, func(c ui.C) {
		state.View(c, Spec{
			Templates:  func() []tpl.Template { return nil },
			Categories: func(string, string) []string { return []string{"餐饮美食"} },
			TagOptions: func(string, string) []string { return nil },
			OnSave:     func(Draft) error { return nil },
		})
	})
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "还没有模板" {
			if !hit.Disabled {
				t.Fatal("the empty template Select should be disabled")
			}
			return
		}
	}
	t.Fatal("the dialog painted no empty-template field")
}
