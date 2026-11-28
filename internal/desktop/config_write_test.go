package desktop

import (
	"errors"
	"slices"
	"testing"

	"transactions/internal/config"
)

type failingConfigSaver struct{ err error }

func (f failingConfigSaver) Save(config.AppConfig) error { return f.err }

type countingSaver struct{ calls int }

func (c *countingSaver) Save(config.AppConfig) error {
	c.calls++
	return nil
}

// TestConfigWriteRollsBackOnPersistFailure injects a failed save: the in-memory
// configuration keeps the old copy, including a workspace directory and recent
// list mutated in the same transaction.
func TestConfigWriteRollsBackOnPersistFailure(t *testing.T) {
	m := New()
	m.configStore = failingConfigSaver{err: errors.New("磁盘已满")}
	before := m.config

	err := m.updateConfig(func(c *config.AppConfig) error {
		c.Appearance = config.AppearanceDark
		c.WorkspaceDir = "/new"
		c.RecentWorkspaces = []string{"/new"}
		return nil
	})
	if err == nil {
		t.Fatal("a failed save was reported as success")
	}
	if m.config.Appearance != before.Appearance || m.config.WorkspaceDir != before.WorkspaceDir {
		t.Fatalf("config changed after a failed save: %+v", m.config)
	}
	if !slices.Equal(m.config.RecentWorkspaces, before.RecentWorkspaces) {
		t.Fatalf("recent workspaces = %v, want %v", m.config.RecentWorkspaces, before.RecentWorkspaces)
	}

	if err := m.setAppearance(config.AppearanceDark); err == nil {
		t.Fatal("setAppearance ignored the failed save")
	}
	if m.config.Appearance != before.Appearance {
		t.Fatalf("appearance = %q after a failed save", m.config.Appearance)
	}

	// A mutate error aborts before the save; the configuration is untouched.
	saver := &countingSaver{}
	m.configStore = saver
	stop := errors.New("停止")
	if err := m.updateConfig(func(c *config.AppConfig) error { return stop }); !errors.Is(err, stop) {
		t.Fatalf("mutate error = %v", err)
	}
	if saver.calls != 0 || m.config.Appearance != before.Appearance ||
		m.config.WorkspaceDir != before.WorkspaceDir ||
		!slices.Equal(m.config.RecentWorkspaces, before.RecentWorkspaces) {
		t.Fatalf("a failed mutate saved or changed the config")
	}
}

func TestConfigRollbackRestoresPositionPointers(t *testing.T) {
	m := New()
	x := 10
	m.config.X = &x
	m.configStore = failingConfigSaver{err: errors.New("磁盘已满")}

	err := m.updateConfig(func(c *config.AppConfig) error {
		*c.X = 99
		return nil
	})
	if err == nil {
		t.Fatal("a failed save was reported as success")
	}
	if m.config.X == nil || *m.config.X != 10 {
		t.Fatalf("position = %v after a failed save", m.config.X)
	}
}

func TestWorkspaceSwitchRollsBackOnPersistFailure(t *testing.T) {
	m := New()
	directory := t.TempDir()
	m.pickWorkspace = func() (string, error) { return directory, nil }
	m.configStore = failingConfigSaver{err: errors.New("磁盘已满")}

	if err := m.pickWorkspaceDir(); err == nil {
		t.Fatal("a failed workspace save was reported as success")
	}
	if m.config.WorkspaceDir != "" || len(m.config.RecentWorkspaces) != 0 {
		t.Fatalf("workspace = %q, recent = %v", m.config.WorkspaceDir, m.config.RecentWorkspaces)
	}
	m.closeWorkspace()
}
