package desktop

import (
	"testing"
)

// TestNotesFeatureSwitchHidesTheSection turns 笔记 off in settings and checks the
// navigation loses the section.
func TestNotesFeatureSwitchHidesTheSection(t *testing.T) {
	driver, _ := open(t)
	click(t, driver, "设置")
	click(t, driver, "笔记功能开关")
	if hasControl(driver, "笔记") {
		t.Fatal("笔记 is still in the navigation after being switched off")
	}
}
