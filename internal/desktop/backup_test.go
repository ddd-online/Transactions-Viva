package desktop

import (
	"context"
	"testing"

	"github.com/vivaui/viva/app"

	"transactions/internal/pages/settings"
)

func TestDataBackupCreatesAndListsManualBackup(t *testing.T) {
	driver, model := open(t)
	directory := t.TempDir()
	model.config.BackupDir = directory
	click(t, driver, "设置")
	click(t, driver, "数据备份")
	click(t, driver, "立即备份")
	if entries := model.backups.List(directory); len(entries) != 1 {
		t.Fatalf("manual backups = %d, want 1", len(entries))
	}
	if !shows(driver, "手动") {
		t.Fatal("manual backup entry is not shown")
	}
}

// TestDataBackupOpenRevealsTheDirectory drives both 打开 keys of 数据备份. They
// used to hand a directory to app.OpenPath, which is for documents and refuses
// one, so the keys could only report a failure; they now reveal the directory in
// the system file manager.
func TestDataBackupOpenRevealsTheDirectory(t *testing.T) {
	driver, model := open(t)
	click(t, driver, "设置")
	click(t, driver, "数据备份")
	for i, want := range []string{model.backupDir(), model.workspace.Directory()} {
		clickNthLabel(t, driver, "打开", i)
		if got, ok := driver.LastRevealedPath(); !ok || got != want {
			t.Fatalf("打开 #%d revealed %q (found %v), want %q", i, got, ok, want)
		}
	}
}

// clickNthLabel presses the middle of the nth enabled control painted with this
// name, in the order the page declared them: 数据备份 has two keys called 打开.
func clickNthLabel(t *testing.T, driver *app.Driver, name string, n int) {
	t.Helper()
	seen := 0
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label != name || hit.IsLabel || hit.Disabled {
			continue
		}
		if seen == n {
			b := hit.Bounds
			if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
			return
		}
		seen++
	}
	t.Fatalf("no control #%d named %q", n, name)
}

func TestDataBackupRestoresAndReopensWorkspace(t *testing.T) {
	_, model := open(t)
	ctx := context.Background()
	directory := t.TempDir()
	model.config.BackupDir = directory
	if _, err := model.createManualBackup(); err != nil {
		t.Fatal(err)
	}
	before, err := model.workspace.Ledgers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.workspace.CreateLedger(ctx, "第二本", ""); err != nil {
		t.Fatal(err)
	}
	entries := model.backups.List(directory)
	if len(entries) != 1 {
		t.Fatalf("manual backups = %d", len(entries))
	}
	entry := entries[0]
	if err := model.restoreBackup(settings.BackupEntry{Path: entry.Path}); err != nil {
		t.Fatal(err)
	}
	ledgers, err := model.workspace.Ledgers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(ledgers) != len(before) {
		t.Fatalf("restored ledgers = %+v, want %+v", ledgers, before)
	}
	for _, ledger := range ledgers {
		if ledger.Name == "第二本" {
			t.Fatalf("post-backup ledger survived restore: %+v", ledgers)
		}
	}
}
