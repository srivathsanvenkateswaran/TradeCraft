package shell

import "testing"

// tryRow adds v to r for the length of the test: the registries are the package's, and what a test adds
// must not show in the next one's window. The tests of this package don't run side by side.
func tryRow[T any](t testing.TB, r *registry[T], id string, order int, v T) {
	t.Helper()
	rows, conflicts := append([]regRow[T](nil), r.rows...), len(registryConflicts)
	r.add(id, order, v, 1)
	t.Cleanup(func() {
		r.rows = rows
		registryConflicts = registryConflicts[:min(conflicts, len(registryConflicts))]
	})
}

// tryRailPage and tryBottomTab register p and b for the test.
func tryRailPage(t testing.TB, p railPage)   { t.Helper(); tryRow(t, &railPages, p.ID, p.Order, p) }
func tryBottomTab(t testing.TB, b bottomTab) { t.Helper(); tryRow(t, &bottomTabs, b.ID, b.Order, b) }
