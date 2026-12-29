package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPathUsesTransactionsNames(t *testing.T) {
	home := filepath.Join("home", "user")
	if got := Path(home, false); got != filepath.Join(home, ".transactions.json") {
		t.Fatalf("production path = %q", got)
	}
	if got := Path(home, true); got != filepath.Join(home, ".transactions.dev.json") {
		t.Fatalf("development path = %q", got)
	}
}

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	store := Load(filepath.Join(t.TempDir(), "absent.json"))
	if got, want := store.Config(), Default(); !sameConfig(got, want) {
		t.Fatalf("config = %+v, want %+v", got, want)
	}
}

func TestLoadNormalizesEveryFieldIndependently(t *testing.T) {
	path := writeConfig(t, `{
  "width": 1200,
  "height": "tall",
  "x": 40,
  "y": null,
  "workspaceDir": "/books",
  "closeBehavior": "nonsense",
  "appearance": "sepia",
  "sidebarCollapsed": true,
  "proxy": {"mode": "manual", "url": "http://127.0.0.1:7890", "extra": true},
  "features": {"stock": false, "diary": "yes"},
  "ledgerFeatures": {"ledger-1": {"accounting": false}, "bad": 3},
  "keyEventLinkedOpen": false,
  "chartSummaryCollapsed": true,
  "dataVersion": 7,
  "backupDir": "/backups",
  "autoBackup": false,
  "recentWorkspaces": [" /a ", "/a", "", "/b", "/c", "/d", "/e", "/f"],
  "futureKey": {"nested": [1, 2]}
}`)
	store := Load(path)
	cfg := store.Config()

	if cfg.Width != 1200 || cfg.Height != 1000 {
		t.Fatalf("size = %dx%d", cfg.Width, cfg.Height)
	}
	if cfg.X == nil || *cfg.X != 40 || cfg.Y != nil {
		t.Fatalf("position = %v,%v", cfg.X, cfg.Y)
	}
	if cfg.WorkspaceDir != "/books" || cfg.CloseBehavior != CloseAsk {
		t.Fatalf("workspace/close = %q/%q", cfg.WorkspaceDir, cfg.CloseBehavior)
	}
	if cfg.Appearance != AppearanceSystem {
		t.Fatalf("appearance = %q", cfg.Appearance)
	}
	if !cfg.SidebarCollapsed {
		t.Fatal("sidebarCollapsed was not loaded")
	}
	if cfg.Proxy.Mode != ProxyManual || cfg.Proxy.URL != "http://127.0.0.1:7890" {
		t.Fatalf("proxy = %+v", cfg.Proxy)
	}
	if cfg.Features.Stock || !cfg.Features.Accounting || !cfg.Features.Diary {
		t.Fatalf("features = %+v", cfg.Features)
	}
	if cfg.KeyEventLinkedOpen {
		t.Fatalf("flags = %+v", cfg)
	}
	if cfg.BackupDir != "/backups" || cfg.AutoBackup {
		t.Fatalf("backup = %q/%v", cfg.BackupDir, cfg.AutoBackup)
	}
	wantRecent := []string{"/a", "/b", "/c", "/d", "/e"}
	if len(cfg.RecentWorkspaces) != len(wantRecent) {
		t.Fatalf("recent = %v", cfg.RecentWorkspaces)
	}
	for index, want := range wantRecent {
		if cfg.RecentWorkspaces[index] != want {
			t.Fatalf("recent = %v", cfg.RecentWorkspaces)
		}
	}

	// Saving keeps the unknown top-level key and writes pretty JSON.
	cfg.Appearance = AppearanceDark
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 2 || data[0] != '{' || data[len(data)-1] != '\n' {
		t.Fatalf("file is not a pretty JSON object with a newline: %q", data)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["futureKey"]; !ok {
		t.Fatal("the unknown top-level key was dropped")
	}
	// Fields deleted from the configuration shape are unknown now; a save keeps
	// them like any other unknown key.
	for _, key := range []string{"ledgerFeatures", "chartSummaryCollapsed", "dataVersion"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("the removed field %q was dropped", key)
		}
	}
	if raw["appearance"] != "dark" {
		t.Fatalf("appearance was not written: %v", raw["appearance"])
	}
	proxy, _ := raw["proxy"].(map[string]any)
	if _, ok := proxy["extra"]; ok {
		t.Fatal("an unknown nested proxy key survived; the old format rewrites the object")
	}

	reloaded := Load(path).Config()
	if reloaded.Appearance != AppearanceDark || !reloaded.SidebarCollapsed || reloaded.Width != 1200 ||
		len(reloaded.RecentWorkspaces) != 5 {
		t.Fatalf("reloaded = %+v", reloaded)
	}
}

// TestNotePageFallsBackInsideItsRange: the note page's mode and scale are read
// on their own, so one bad value cannot reset the other, and a scale outside the
// slider's ends is brought back to them instead of being discarded.
func TestNotePageFallsBackInsideItsRange(t *testing.T) {
	cases := []struct {
		name string
		json string
		want NotePage
	}{
		{"unset", `{}`, NotePage{Mode: NotePageA4, Scale: NotesScaleDefault}},
		{"scaled", `{"notesPage": {"mode": "ratio", "scale": 65}}`, NotePage{Mode: NotePageRatio, Scale: 65}},
		{"unknown mode", `{"notesPage": {"mode": "letter", "scale": 70}}`, NotePage{Mode: NotePageA4, Scale: 70}},
		{"over the top", `{"notesPage": {"mode": "ratio", "scale": 400}}`, NotePage{Mode: NotePageRatio, Scale: NotesScaleMax}},
		{"under the floor", `{"notesPage": {"mode": "ratio", "scale": 4}}`, NotePage{Mode: NotePageRatio, Scale: NotesScaleMin}},
		{"wrong type", `{"notesPage": {"mode": 3, "scale": "wide"}}`, NotePage{Mode: NotePageA4, Scale: NotesScaleDefault}},
		{"not an object", `{"notesPage": 7}`, NotePage{Mode: NotePageA4, Scale: NotesScaleDefault}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := Load(writeConfig(t, test.json)).Config().NotesPage; got != test.want {
				t.Fatalf("notes page = %+v, want %+v", got, test.want)
			}
		})
	}
}

// TestDefaultNotePageIsA4: a fresh configuration opens the note on an A4 page,
// with the scaled mode's own default kept ready behind it.
func TestDefaultNotePageIsA4(t *testing.T) {
	page := Default().NotesPage
	if page.Mode != NotePageA4 || page.Scale != NotesScaleDefault {
		t.Fatalf("default notes page = %+v", page)
	}
}

func TestLoadCorruptFileReturnsDefaults(t *testing.T) {
	path := writeConfig(t, `{not json`)
	if got := Load(path).Config(); !sameConfig(got, Default()) {
		t.Fatalf("config = %+v, want defaults", got)
	}
}

func TestSetFeatureTurnsOneSwitch(t *testing.T) {
	cfg := Default()
	flags, err := cfg.SetFeature(FeatureStock, false)
	if err != nil || flags.Stock || cfg.Features.Stock {
		t.Fatalf("feature = %+v / %v", flags, err)
	}
	if _, err := cfg.SetFeature(FeatureKey("nope"), true); err != ErrFeatureKey {
		t.Fatalf("invalid key error = %v", err)
	}
}

func TestSaveWithoutPathOnlyUpdatesMemory(t *testing.T) {
	store := Load("")
	cfg := store.Config()
	cfg.Width = 900
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if store.Config().Width != 900 {
		t.Fatal("the in-memory config was not updated")
	}
}

func writeConfig(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// sameConfig compares the fields that matter to the tests; maps and slices are
// compared by content through reflect.DeepEqual.
func sameConfig(a, b AppConfig) bool {
	return reflect.DeepEqual(a, b)
}

func TestCloneCopiesReferenceFields(t *testing.T) {
	x := 10
	cfg := Default()
	cfg.X = &x
	cfg.RecentWorkspaces = []string{"a"}
	clone := cfg.Clone()
	*clone.X = 20
	clone.RecentWorkspaces[0] = "b"
	if *cfg.X != 10 || cfg.RecentWorkspaces[0] != "a" {
		t.Fatalf("clone shared the original: x=%d recent=%v", *cfg.X, cfg.RecentWorkspaces)
	}
}
