package desktop

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/vivaui/viva/app"

	"transactions/internal/backup"
	"transactions/internal/config"
	"transactions/internal/pages/settings"
	"transactions/internal/repository"
)

// backupDir is the resolved directory shown in 数据备份: the configured path or
// the default under Documents.
func (m *Model) backupDir() string {
	return backup.ResolveDir(m.config.BackupDir, backup.DocumentsDir())
}

func (m *Model) createManualBackup() (settings.BackupResult, error) {
	if m.workspace == nil {
		return settings.BackupResult{}, repository.ErrNoWorkspace
	}
	result, err := m.backups.CreateManual(context.Background(), m.workspace, m.backupDir())
	if err != nil {
		return settings.BackupResult{}, err
	}
	return settings.BackupResult{
		Name: result.Name, SizeBytes: result.SizeBytes, Duration: result.Duration,
	}, nil
}

// deleteBackup removes one row's files from the backup directory.
func (m *Model) deleteBackup(entry settings.BackupEntry) error {
	return m.backups.Delete(m.backupDir(), entry.Path)
}

// removeRecentWorkspace forgets one path in the recent list. The open workspace
// is unaffected; opening it again puts it back at the front.
func (m *Model) removeRecentWorkspace(directory string) error {
	directory = strings.TrimSpace(directory)
	if directory == "" {
		return nil
	}
	previous := append([]string(nil), m.config.RecentWorkspaces...)
	next := make([]string, 0, len(previous))
	for _, path := range previous {
		if !strings.EqualFold(filepath.Clean(path), filepath.Clean(directory)) {
			next = append(next, path)
		}
	}
	if len(next) == len(previous) {
		return nil
	}
	return m.updateConfig(func(c *config.AppConfig) error {
		c.RecentWorkspaces = next
		return nil
	})
}

func (m *Model) listBackups() ([]settings.BackupEntry, error) {
	entries := m.backups.List(m.backupDir())
	result := make([]settings.BackupEntry, 0, len(entries))
	for _, entry := range entries {
		result = append(result, settings.BackupEntry{
			Path: entry.Path, Name: entry.Name, Kind: string(entry.Kind),
			CreatedAt: entry.CreatedAt, SizeBytes: entry.SizeBytes,
			SchemaVersion: entry.SchemaVersion, WorkspaceDir: entry.WorkspaceDir,
			HasAssets: entry.HasAssets, Restorable: entry.Restorable, Problem: entry.Problem,
		})
	}
	return result, nil
}

func (m *Model) pickRestoreBackup() (settings.BackupEntry, bool, error) {
	if m.pickBackup == nil {
		return settings.BackupEntry{}, false, nil
	}
	path, err := m.pickBackup()
	if err != nil || strings.TrimSpace(path) == "" {
		return settings.BackupEntry{}, false, err
	}
	entry, err := m.backups.EntryAt(path)
	if err != nil {
		return settings.BackupEntry{}, false, err
	}
	return settings.BackupEntry{
		Path: entry.Path, Name: entry.Name, Kind: string(entry.Kind),
		CreatedAt: entry.CreatedAt, SizeBytes: entry.SizeBytes,
		SchemaVersion: entry.SchemaVersion, WorkspaceDir: entry.WorkspaceDir,
		HasAssets: entry.HasAssets, Restorable: entry.Restorable, Problem: entry.Problem,
	}, true, nil
}

// restoreBackup replaces the workspace database and reopens it in place, so the
// pages pick up the restored data without restarting the process.
func (m *Model) restoreBackup(entry settings.BackupEntry) error {
	if m.workspace == nil {
		return repository.ErrNoWorkspace
	}
	directory := m.workspace.Directory()
	// Leave the pages first: their drafts belong to the database that is still
	// open. Restore closes it before it swaps the files, so a flush afterwards
	// would write into a closed handle.
	m.leavePages()
	pre, restoreErr := m.backups.Restore(context.Background(), m.workspace, m.backupDir(), entry.Path)
	if pre == "" && restoreErr != nil {
		return restoreErr
	}
	// Restore closes the workspace before it swaps the files, so even a failed
	// copy has left this handle unusable. Reopen whatever is on disk now through
	// the one open operation, which revalidates and rebinds every page.
	m.workspace = nil
	if openErr := m.openWorkspaceWith(directory, false, false); openErr != nil {
		m.workspaceErr = openErr.Error()
		if restoreErr != nil {
			return fmt.Errorf("%w；重新打开工作空间失败：%v", restoreErr, openErr)
		}
		return fmt.Errorf("恢复后重新打开工作空间失败：%w", openErr)
	}
	return restoreErr
}

func (m *Model) changeBackupDir() error {
	directory, err := m.pickDirectory("选择备份位置")
	if err != nil {
		return err
	}
	directory = strings.TrimSpace(directory)
	if directory == "" {
		return nil
	}
	if m.workspace != nil {
		if problem := backup.DirProblem(directory, m.workspace.Directory()); problem != "" {
			return fmt.Errorf("%s", problem)
		}
	}
	return m.updateConfig(func(c *config.AppConfig) error {
		c.BackupDir = directory
		return nil
	})
}

func (m *Model) setAutoBackup(enabled bool) error {
	return m.updateConfig(func(c *config.AppConfig) error {
		c.AutoBackup = enabled
		return nil
	})
}

func (m *Model) openRecentWorkspace(directory string) error {
	directory = strings.TrimSpace(directory)
	if directory == "" {
		return nil
	}
	if m.workspace != nil && strings.EqualFold(m.workspace.Directory(), directory) {
		return nil
	}
	if err := m.openWorkspace(directory); err != nil {
		m.workspaceErr = err.Error()
		return err
	}
	return nil
}

// autoBackupIfNeeded runs at most one automatic snapshot per day. A failure is
// deliberately silent: opening a workspace must never depend on the backup
// directory being writable.
func (m *Model) autoBackupIfNeeded() {
	if m.workspace == nil || !m.config.AutoBackup {
		return
	}
	_, _ = m.backups.AutoBackupIfNeeded(context.Background(), m.workspace, m.backupDir(), true)
}

// revealPath shows a directory of 数据备份 in the system file manager. RevealPath
// takes a directory, unlike OpenPath, which is for documents and refuses one; it
// can wait for the file manager, so the page calls it after the paint.
func (m *Model) revealPath(path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	return app.RevealPath(path)
}
