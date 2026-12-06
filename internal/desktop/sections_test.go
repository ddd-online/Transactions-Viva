package desktop

import "testing"

// TestEverySectionIsInTheTable is the invariant the shell now relies on: each
// Section constant has exactly one entry, in order, with a page and a binding —
// a section cannot be added without a way to show it or to wire it.
func TestEverySectionIsInTheTable(t *testing.T) {
	if got, want := len(sectionEntries), int(SectionSettings)+1; got != want {
		t.Fatalf("sectionEntries = %d entries, want one per Section (%d)", got, want)
	}
	for index, entry := range sectionEntries {
		if entry.section != Section(index) {
			t.Fatalf("entry %d is %v, want %v", index, entry.section, Section(index))
		}
		if entry.label == "" {
			t.Fatalf("%v has no label", entry.section)
		}
		if entry.build == nil {
			t.Fatalf("%v has no page", entry.section)
		}
		if entry.bind == nil {
			t.Fatalf("%v has no workspace binding", entry.section)
		}
		if entry.section != SectionSettings && entry.feature == "" {
			t.Fatalf("%v has no feature switch", entry.section)
		}
	}
	if settings := sectionEntryOf(SectionSettings); !settings.bottom || settings.feature != "" {
		t.Fatalf("设置 entry = %+v, want the bottom entry without a feature switch", settings)
	}
	if rail := railEntries(); len(rail) != len(sectionEntries)-1 {
		t.Fatalf("rail entries = %d, want every section but 设置", len(rail))
	}
}
