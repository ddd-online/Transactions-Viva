package linkmenu

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"

	"transactions/internal/pages/pagetest"
)

// TestBodyDrawsFieldsAndRows: the panel has both fields, a copy key beside each
// label, and the four action rows; each key runs its own action.
func TestBodyDrawsFieldsAndRows(t *testing.T) {
	target, anchor := &ui.Field{}, &ui.Field{}
	target.SetText("https://example.com")
	anchor.SetText("这一段文字")
	calls := map[string]int{}
	driver := pagetest.Run(t, func(c ui.C) {
		Body(c, Fields{Target: target, Anchor: anchor}, Actions{
			CopyTarget: func() { calls["target"]++ },
			CopyAnchor: func() { calls["anchor"]++ },
			Cut:        func() { calls["cut"]++ },
			Delete:     func() { calls["delete"]++ },
			ToText:     func() { calls["text"]++ },
		})
	})
	for _, label := range []string{"复制链接", "复制锚文本", "复制", "剪切", "删除", "转换为文本"} {
		if !hasControl(driver, label) {
			t.Fatalf("the panel is missing %q", label)
		}
	}
	pagetest.Click(t, driver, "复制链接")
	pagetest.Click(t, driver, "复制锚文本")
	pagetest.Click(t, driver, "复制")
	pagetest.Click(t, driver, "剪切")
	pagetest.Click(t, driver, "删除")
	pagetest.Click(t, driver, "转换为文本")
	want := map[string]int{"target": 1, "anchor": 2, "cut": 1, "delete": 1, "text": 1}
	for name, count := range want {
		if calls[name] != count {
			t.Errorf("%s ran %d times, want %d", name, calls[name], count)
		}
	}
}

// hasControl reports whether a control with that name is on screen.
func hasControl(driver *app.Driver, label string) bool {
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == label && !hit.IsLabel {
			return true
		}
	}
	return false
}
