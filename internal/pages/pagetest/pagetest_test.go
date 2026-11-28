package pagetest

import (
	"testing"
	"time"

	"github.com/vivaui/viva/ui"
)

func TestRunDrivesAPageWithoutTheShell(t *testing.T) {
	clicked := 0
	driver := Run(t, func(c ui.C) {
		if ui.Button(c, "记一笔").Clicked() {
			clicked++
		}
	})
	if !Shows(driver, "记一笔") {
		t.Fatal("the page did not paint its button")
	}
	if TryClick(t, driver, "没有这个控件") {
		t.Fatal("TryClick found a control that is not there")
	}
	Click(t, driver, "记一笔")
	if clicked == 0 {
		t.Fatal("the click did not reach the page")
	}
	Advance(t, driver, 300*time.Millisecond)
	Settle(t, driver)
}
