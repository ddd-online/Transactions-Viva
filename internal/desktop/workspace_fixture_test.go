package desktop

import storepkg "transactions/internal/store"

// adoptWorkspace binds an already-open fixture workspace for a test, without
// touching the configuration or the automatic backup.
func (m *Model) adoptWorkspace(workspace *storepkg.Workspace) error {
	if err := m.bindWorkspace(workspace); err != nil {
		return err
	}
	m.commitWorkspace(workspace)
	return nil
}
