package shell

import (
	"cmp"
	"fmt"
	"runtime"
	"slices"
)

// Stage 4's panels are added by files of their own: a file's init function appends a row to a table of
// this package, and no list is edited by two pull requests. The tables are filled once, before any shell
// is made, and read by every shell, so a row holds no state: what a panel remembers is a field of the
// Shell or of a slot.
//
// A row has an id and an order, the place TradingView's measured order gives it. Two rows of one table
// with the same id or the same order are a mistake of two files: the second isn't added, and
// registryConflicts names both, which TestRegistriesRefuseDuplicates fails on and New logs.

// registry is one such table, sorted by order.
type registry[T any] struct {
	what string // what a row is, for a conflict's sentence: "rail page"
	rows []regRow[T]
}

// regRow is a row with where it was registered.
type regRow[T any] struct {
	id    string
	order int
	file  string // file:line of the call that added it
	v     T
}

// registryConflicts is the rows that weren't added, each as a sentence naming both files.
var registryConflicts []string

// add puts v in the table at its order. skip is how many callers are between add and the file that
// registers the row: 1 when an add… function of this file was called from that file's init.
func (r *registry[T]) add(id string, order int, v T, skip int) {
	file := "?"
	if _, f, line, ok := runtime.Caller(skip + 1); ok {
		file = fmt.Sprintf("%s:%d", f, line)
	}
	for _, have := range r.rows {
		if have.id == id || have.order == order {
			registryConflicts = append(registryConflicts, fmt.Sprintf("%s %q at order %d (%s) has the id or the order of %q at %d (%s)", r.what, id, order, file, have.id, have.order, have.file))
			return
		}
	}
	r.rows = append(r.rows, regRow[T]{id, order, file, v})
	slices.SortStableFunc(r.rows, func(a, b regRow[T]) int { return cmp.Compare(a.order, b.order) })
}

// list is the rows in their order. The caller doesn't change it.
func (r *registry[T]) list() []T {
	out := make([]T, len(r.rows))
	for i, row := range r.rows {
		out[i] = row.v
	}
	return out
}

// find is the row with the id.
func (r *registry[T]) find(id string) (T, bool) {
	for _, row := range r.rows {
		if row.id == id {
			return row.v, true
		}
	}
	var none T
	return none, false
}
