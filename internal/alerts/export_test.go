package alerts

// WaitOpen waits until the streams that the alerts need are open, and checked once.
func WaitOpen(m *Manager) { m.opening.Wait() }

// Judged is how many times an alert's conditions were worked out.
func Judged(m *Manager) int64 { return m.judged.Load() }

// Flush writes what the checks changed and left for later.
func Flush(m *Manager) { m.flush() }

// AfterJudge has fn called after a stream's check worked out its alerts and before it fires them.
func AfterJudge(m *Manager, fn func(key string)) { m.afterJudge = fn }
