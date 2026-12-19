package alerts

// ClearLog empties the log of fired alerts, as TradingView's Clear log does, writes the empty log and tells
// who listens (OnLogCleared). The alerts stay as they are: their counts and their last fires are theirs. A
// webhook that is being sent while the log is emptied is still sent; its entry is gone with the rest.
func (m *Manager) ClearLog() error {
	m.mu.Lock()
	m.log = nil
	err := writeList("alert-log", m.log)
	told := make([]func(), 0, len(m.cleared))
	for _, fn := range m.cleared {
		told = append(told, fn)
	}
	m.mu.Unlock()
	if err != nil {
		return err
	}
	for _, fn := range told {
		fn()
	}
	return nil
}

// OnLogCleared calls fn each time the log is emptied, so that every window and page shows it empty; the
// returned func stops it.
func (m *Manager) OnLogCleared(fn func()) (stop func()) {
	m.mu.Lock()
	if m.cleared == nil {
		m.cleared = map[int]func(){}
	}
	id := m.nextID
	m.nextID++
	m.cleared[id] = fn
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		delete(m.cleared, id)
		m.mu.Unlock()
	}
}
