package desktop

import (
	"testing"

	"transactions/internal/pages/settings"
)

// TestSettingsSnapshotRebuildsOnlyWhenNeeded is the fake-snapshot check: the
// build runs for the first paint, a section switch and a write, and not for a
// paint that changed nothing.
func TestSettingsSnapshotRebuildsOnlyWhenNeeded(t *testing.T) {
	m := New()
	var built []string
	m.settingsSnapshotBuilder = func(section string) settings.Spec {
		built = append(built, section)
		return settings.Spec{}
	}

	// Entering the settings section marks the snapshot stale once.
	m.section = SectionAccounting
	m.openSection(SectionSettings)
	m.ensureSettingsSnapshot(settings.SectionGeneral)
	m.ensureSettingsSnapshot(settings.SectionGeneral)

	// A repaint that changed nothing (the scroll path) does not rebuild.
	m.ensureSettingsSnapshot(settings.SectionGeneral)

	// A setting write marks it stale; the next paint rebuilds only this section.
	m.invalidate()
	m.ensureSettingsSnapshot(settings.SectionGeneral)
	m.ensureSettingsSnapshot(settings.SectionGeneral)

	// Switching section rebuilds that section once.
	m.ensureSettingsSnapshot(settings.SectionLedgers)
	m.ensureSettingsSnapshot(settings.SectionLedgers)

	want := []string{"general", "general", "ledgers"}
	if len(built) != len(want) {
		t.Fatalf("snapshots built = %v, want %v", built, want)
	}
	for index := range want {
		if built[index] != want[index] {
			t.Fatalf("snapshots built = %v, want %v", built, want)
		}
	}
}
