package desktop

import "transactions/internal/config"

// configSaver is the one write the shell needs from the configuration store;
// tests replace it to inject a failed save.
type configSaver interface {
	Save(config.AppConfig) error
}

// updateConfig applies mutate to a copy of the configuration, persists it and
// restores the previous copy when the write fails. Callers never hand-write the
// save/restore dance, and the workspace directory and recent list move in one
// transaction because they are mutated together.
func (m *Model) updateConfig(mutate func(*config.AppConfig) error) error {
	previous := m.config
	next := previous.Clone()
	if err := mutate(&next); err != nil {
		return err
	}
	m.config = next
	if err := m.persist(); err != nil {
		m.config = previous
		return err
	}
	return nil
}
