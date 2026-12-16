package shell

import (
	"context"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/watch"
	"tradecraft/internal/state"
)

// A list's file, in TradingView's format (overview, decision 25; parity design, "Watchlist import and export";
// P until TM2): the entries separated by commas, a section as "###NAME" (watch.ParseList, watch.FormatList).
// Export list… writes the list on screen as "<list>.txt" through Config.Files, which on the desktop goes to the
// Downloads folder and in a page is a download. Upload list… reads such a file into a new list named after the
// file, made the active one (P until TM2: TradingView's signed-in menu wasn't seen).
//
// TradingView's ids aren't TradeCraft's: NASDAQ:AAPL is US:AAPL here. Each symbol of an upload is looked up with
// Data.Resolve off the UI thread; one that resolves becomes the id it resolved to, and one that doesn't is kept
// as it was written, so the list keeps it and its row shows the "no data" mark a row has today (TVC:DXY,
// ECONOMICS:USGDP). A toast says how many didn't resolve. The new list is one change of the state.

// wlImportLookups is how many symbols of an upload are looked up at once.
const wlImportLookups = 4

// wlImported is an upload whose lookups are done: the list's name and entries, and how many symbols didn't
// resolve.
type wlImported struct {
	name       string
	entries    []string
	symbols    int
	unresolved int
	err        error
}

// wlImports is the uploads under way and those done, which the next frame takes.
type wlImports struct {
	pending atomic.Int32
	mu      sync.Mutex
	done    []wlImported
}

// busy is whether an upload is under way or waits to be taken.
func (q *wlImports) busy() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.pending.Load() > 0 || len(q.done) > 0
}

// wlImportedMany is the toast after an upload with n symbols, of which unresolved didn't resolve.
func wlImportedMany(n, unresolved int) string {
	of := strconv.Itoa(n) + " symbols"
	if n == 1 {
		of = "1 symbol"
	}
	if unresolved == 1 {
		return "1 of " + of + " has no data source here. It is kept as it was written."
	}
	return strconv.Itoa(unresolved) + " of " + of + " have no data source here. They are kept as they were written."
}

// importList asks for a list's file and makes a list of it.
func (s *Shell) importList() {
	if !s.hasFiles() {
		return
	}
	q, files, data, wake := &s.watchlist.imports, s.cfg.Files, s.cfg.Data, s.cfg.Wake
	q.pending.Add(1)
	go func() {
		res := wlImported{}
		defer func() {
			q.mu.Lock()
			q.done = append(q.done, res)
			q.pending.Add(-1)
			q.mu.Unlock()
			wake()
		}()
		// The system's dialog waits for the user, however long; the lookups have resolveTimeout.
		name, b, err := files.Open(context.Background(), []string{".txt"})
		if err != nil {
			res.err = err // nothing was chosen, as the strategy dialog's import reads it
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), resolveTimeout)
		defer cancel()
		res.name = strings.TrimSpace(strings.TrimSuffix(path.Base(strings.ReplaceAll(name, "\\", "/")), path.Ext(name)))
		if res.name == "" {
			res.name = "Imported"
		}
		res.entries = watch.ParseList(string(b))
		// The lookups, a few at a time; each entry keeps its place.
		var wg sync.WaitGroup
		var mu sync.Mutex
		slots := make(chan struct{}, wlImportLookups)
		for i, e := range res.entries {
			if watch.IsSection(e) {
				continue
			}
			res.symbols++
			wg.Add(1)
			slots <- struct{}{}
			go func() {
				defer func() { <-slots; wg.Done() }()
				id, err := data.Resolve(ctx, e)
				mu.Lock()
				defer mu.Unlock()
				if err != nil || id == "" {
					res.unresolved++
					return
				}
				res.entries[i] = id
			}()
		}
		wg.Wait()
		// Two entries that resolved to one id are one symbol: the first keeps its place.
		var kept []string
		for _, e := range res.entries {
			if !slices.Contains(kept, e) {
				kept = append(kept, e)
			}
		}
		res.entries = kept
	}()
}

// takeImports makes the lists of the uploads that are done, in a frame.
func (s *Shell) takeImports() {
	q := &s.watchlist.imports
	q.mu.Lock()
	done := q.done
	q.done = nil
	q.mu.Unlock()
	for _, res := range done {
		if res.err != nil { // no file was chosen
			continue
		}
		s.addImportedList(res)
		if res.unresolved > 0 {
			s.host.Toast(wlImportedMany(res.symbols, res.unresolved), kit.Info)
		}
	}
}

// addImportedList makes the list of an upload, named as its file, or with a number when the name is taken,
// and shows it: one change of the state.
func (s *Shell) addImportedList(res wlImported) {
	s.showFlagged("")
	s.update(func(st *state.State) {
		lists := watch.Lists(st)
		name := res.name
		for n := 2; !listNameFree(lists, name); n++ {
			name = res.name + " " + strconv.Itoa(n)
		}
		if !watch.NewList(lists, name) {
			return
		}
		lists.Set(name, slices.Clone(res.entries))
		off := false
		st.Watchlists, st.ActiveWatchlist, st.WatchlistShowAll = lists, &name, &off
	})
}

// exportList writes the list called name to "<name>.txt".
func (s *Shell) exportList(name string) {
	for _, l := range s.shown.Lists {
		if l.Name == name {
			s.exportEntries(name, l.Symbols)
			return
		}
	}
}

// exportEntries writes entries as a list's file called "<name>.txt", and says where it went.
func (s *Shell) exportEntries(name string, entries []string) {
	if !s.hasFiles() {
		return
	}
	files, text := s.cfg.Files, watch.FormatList(entries)
	file := strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(name) + ".txt"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), loadTimeout)
		defer cancel()
		where, err := files.Save(ctx, file, []byte(text))
		if err != nil {
			s.Toast("The list wasn't saved: "+err.Error(), kit.Failure, 0)
			return
		}
		s.Toast("Saved "+where, kit.Info, 0)
	}()
}
