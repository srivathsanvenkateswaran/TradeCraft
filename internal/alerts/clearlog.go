package alerts

// ClearLog empties the log of fired alerts, as TradingView's Clear log does, and writes the empty log. The
// alerts stay as they are: their counts and their last fires are theirs. A webhook that is being sent while
// the log is emptied is still sent; its entry is gone with the rest.
func (m *Manager) ClearLog() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.log = nil
	return writeList("alert-log", m.log)
}
