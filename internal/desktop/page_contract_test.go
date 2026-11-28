package desktop

import "testing"

// TestEverySectionHasAPage pins the shell's page map: a section constant
// without a page would paint nothing, so all seven are checked once here.
func TestEverySectionHasAPage(t *testing.T) {
	m := New()
	for section := SectionAccounting; section <= SectionSettings; section++ {
		if !m.pageFor(section).Bound() {
			t.Fatalf("section %v has no page", section)
		}
	}
}
