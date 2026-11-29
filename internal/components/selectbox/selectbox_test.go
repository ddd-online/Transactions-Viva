package selectbox

import (
	"testing"

	"github.com/vivaui/viva/ui"

	"transactions/internal/pages/pagetest"
)

// TestSelectWithNoChoicesIsDisabled: a Select whose list would be empty reads as
// disabled. Viva paints no list for it, so an enabled-looking field would
// ignore every press.
func TestSelectWithNoChoicesIsDisabled(t *testing.T) {
	value := ""
	driver := pagetest.Run(t, func(c ui.C) {
		Select(c, &value, []string{}, nil).Placeholder("还没有模板")
	})
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "还没有模板" {
			if !hit.Disabled {
				t.Fatal("a Select with no choices should be disabled")
			}
			return
		}
	}
	t.Fatal("the Select painted no hit to check")
}

// TestSelectWithChoicesStaysEnabled keeps the enabled state where there is
// something to choose.
func TestSelectWithChoicesStaysEnabled(t *testing.T) {
	value := ""
	driver := pagetest.Run(t, func(c ui.C) {
		Select(c, &value, []string{"甲", "乙"}, nil).Placeholder("选择")
	})
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "选择" && hit.Disabled {
			t.Fatal("a Select with choices should stay enabled")
		}
	}
}
