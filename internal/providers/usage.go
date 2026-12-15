package providers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Usage is the day's and the month's counts per source, kept in data/usage.json so that a restart doesn't
// reset a daily or monthly quota (Tiingo's, FMP's, CoinGecko's). Days and months are UTC. Keys the file has
// that this version doesn't know are kept.
type Usage struct {
	writing sync.Mutex // one write of the file at a time, and Close after the last; taken before mu

	mu   sync.Mutex
	path string // "" keeps the counts in memory only
	// readOnly: Add doesn't write the file by itself; whoever holds the data folder's lock calls Flush (the
	// CLI's Local mode).
	readOnly bool
	other    map[string]json.RawMessage // the file's other top-level keys
	rows     map[string]*usageRow
	dirty    bool
	flushed  time.Time
	deltas   []usageDelta // read-only: the counts since the last Flush
	closed   bool         // Close has run: counts stay in memory
}

// usageRow is one source's counts.
type usageRow struct {
	Day        string
	DayCount   int64
	DayBytes   int64
	Month      string
	MonthCount int64
	MonthBytes int64
	Symbols    []string // the distinct symbols of the month, for a source that limits them
	other      map[string]json.RawMessage
}

func (r *usageRow) MarshalJSON() ([]byte, error) {
	m := make(map[string]any, len(r.other)+6)
	for k, v := range r.other {
		m[k] = v
	}
	m["day"], m["dayCount"], m["month"], m["monthCount"] = r.Day, r.DayCount, r.Month, r.MonthCount
	if r.DayBytes > 0 || r.MonthBytes > 0 {
		m["dayBytes"], m["monthBytes"] = r.DayBytes, r.MonthBytes
	}
	if len(r.Symbols) > 0 {
		m["symbols"] = r.Symbols
	}
	return json.Marshal(m)
}

// month moves r on to month m.
func (r *usageRow) month(m string) {
	if r.Month != m {
		r.Month, r.MonthCount, r.MonthBytes, r.Symbols = m, 0, 0, nil
	}
}

func (r *usageRow) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &r.other); err != nil {
		return err
	}
	for k, dst := range map[string]any{"day": &r.Day, "dayCount": &r.DayCount, "dayBytes": &r.DayBytes,
		"month": &r.Month, "monthCount": &r.MonthCount, "monthBytes": &r.MonthBytes, "symbols": &r.Symbols} {
		if v, ok := r.other[k]; ok {
			if err := json.Unmarshal(v, dst); err != nil {
				return fmt.Errorf("%s: %w", k, err)
			}
			delete(r.other, k)
		}
	}
	return nil
}

// memUsage is a Usage that writes no file.
func memUsage() *Usage { return &Usage{rows: map[string]*usageRow{}} }

// OpenUsage reads path, an empty count when there is no file. A file that can't be read as counts is renamed
// usage.json.bad-<time>, kept for whoever wants to look, and counting starts again.
func OpenUsage(path string) (*Usage, error) {
	u := &Usage{path: path}
	if err := u.load(); err != nil {
		return nil, err
	}
	return u, nil
}

// load reads u's file into u, replacing what u held. A file that can't be read as counts is renamed (caller
// holds mu, or u is new).
func (u *Usage) load() error {
	u.rows, u.other = map[string]*usageRow{}, nil
	b, err := os.ReadFile(u.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var doc map[string]json.RawMessage
	err = json.Unmarshal(b, &doc)
	if err == nil {
		if raw, ok := doc["sources"]; ok {
			err = json.Unmarshal(raw, &u.rows)
			delete(doc, "sources")
		}
	}
	if u.rows == nil {
		u.rows = map[string]*usageRow{} // "sources": null
	}
	if err != nil {
		bad := u.path + ".bad-" + time.Now().UTC().Format("20060102-150405")
		log.Printf("%s couldn't be read (%v), so it is kept as %s and the counts start again", filepath.Base(u.path), err, filepath.Base(bad))
		if rerr := os.Rename(u.path, bad); rerr != nil {
			return rerr
		}
		u.rows = map[string]*usageRow{}
		return nil
	}
	u.other = doc
	return nil
}

// usageDelta is one count a read-only Usage hasn't written yet.
type usageDelta struct {
	source string
	n      int
	bytes  int64
	at     time.Time
	symbol string // a symbol of the month, with no request of its own
}

// SetReadOnly has Add leave the file to Flush, which then reads the file again and adds what this process
// counted since its last Flush, so that another process's counts written meanwhile stay (the CLI writes only
// under the data folder's lock, one write at a time).
func (u *Usage) SetReadOnly(ro bool) {
	u.mu.Lock()
	u.readOnly = ro
	u.mu.Unlock()
}

func dayOfT(t time.Time) string   { return t.UTC().Format("2006-01-02") }
func monthOfT(t time.Time) string { return t.UTC().Format("2006-01") }

// row is source's counts, moved on to now's day and month (caller holds mu).
func (u *Usage) row(source string, now time.Time) *usageRow {
	r := u.rows[source]
	if r == nil {
		r = &usageRow{}
		u.rows[source] = r
	}
	if d := dayOfT(now); r.Day != d {
		r.Day, r.DayCount, r.DayBytes = d, 0, 0
	}
	r.month(monthOfT(now))
	return r
}

// Add counts n requests to source now.
func (u *Usage) Add(source string, n int) error { return u.addAt(source, n, 0, time.Now()) }

// addAt counts n requests and bytes received from source at now, and writes the file at most once a second.
func (u *Usage) addAt(source string, n int, bytes int64, now time.Time) error {
	if u.count(source, n, bytes, now) {
		return u.Flush()
	}
	return nil
}

// count is addAt's counting, and reports whether the file is due: the caller that hears so writes it, and the
// others go on.
func (u *Usage) count(source string, n int, bytes int64, now time.Time) (due bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	r := u.row(source, now)
	r.DayCount += int64(n)
	r.MonthCount += int64(n)
	r.DayBytes += bytes
	r.MonthBytes += bytes
	u.dirty = true
	if u.readOnly {
		u.deltas = append(u.deltas, usageDelta{source: source, n: n, bytes: bytes, at: now})
		return false
	}
	if u.path == "" || u.closed || time.Since(u.flushed) < time.Second {
		return false
	}
	u.flushed = time.Now()
	return true
}

// addSymbol counts symbol among source's of the month. The file has it with the next write of a count.
func (u *Usage) addSymbol(source, symbol string, now time.Time) {
	u.mu.Lock()
	defer u.mu.Unlock()
	r := u.row(source, now)
	if slices.Contains(r.Symbols, symbol) {
		return
	}
	r.Symbols, u.dirty = append(r.Symbols, symbol), true
	if u.readOnly {
		u.deltas = append(u.deltas, usageDelta{source: source, at: now, symbol: symbol})
	}
}

// symbols is how many distinct symbols besides symbol source was asked for in now's month.
func (u *Usage) symbols(source, symbol string, now time.Time) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	r := u.rows[source]
	if r == nil || r.Month != monthOfT(now) {
		return 0
	}
	n := len(r.Symbols)
	if slices.Contains(r.Symbols, symbol) {
		n--
	}
	return n
}

// setAtLeast raises source's count for the window of per to n, the provider's own count (a quota header).
func (u *Usage) setAtLeast(source string, per time.Duration, n int64, now time.Time) {
	u.mu.Lock()
	defer u.mu.Unlock()
	r := u.row(source, now)
	switch {
	case per >= 28*24*time.Hour:
		if n > r.MonthCount {
			r.MonthCount, u.dirty = n, true
		}
	case per >= 24*time.Hour:
		if n > r.DayCount {
			r.DayCount, u.dirty = n, true
		}
	}
}

// Count is source's requests in the day (a window of a day or more, under 28 days) or the month (28 days or
// more) that now is in; 0 for a shorter window, which the limiter's buckets count.
func (u *Usage) Count(source string, window time.Duration, now time.Time) int {
	n, _ := u.counts(source, window, now)
	return int(n)
}

// counts is Count's requests and bytes.
func (u *Usage) counts(source string, window time.Duration, now time.Time) (requests, bytes int64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	r := u.rows[source]
	if r == nil {
		return 0, 0
	}
	switch {
	case window >= 28*24*time.Hour:
		if r.Month == monthOfT(now) {
			return r.MonthCount, r.MonthBytes
		}
	case window >= 24*time.Hour:
		if r.Day == dayOfT(now) {
			return r.DayCount, r.DayBytes
		}
	}
	return 0, 0
}

// Flush writes the counts if they changed since the last write.
func (u *Usage) Flush() error { return u.flush(false) }

// Unsaved reports whether there are counts Flush would write.
func (u *Usage) Unsaved() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.dirty && u.path != ""
}

// Close waits for a write that is under way and writes what is left. After it, counts stay in memory: the
// process is about to free the data folder for the next one.
func (u *Usage) Close() error { return u.flush(true) }

// Sweep removes the temporary files of writes that a crash left unfinished. Only for the process that holds
// the data folder's lock, before it counts: to any other they may be a write under way.
func (u *Usage) Sweep() {
	dir, prefix := filepath.Dir(u.path), filepath.Base(u.path)+".tmp-"
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if strings.HasPrefix(f.Name(), prefix) {
			if err := os.Remove(filepath.Join(dir, f.Name())); err != nil {
				log.Printf("couldn't remove %s, left by a write that didn't finish: %v", f.Name(), err)
			}
		}
	}
}

var tempSeq atomic.Int64

// syncFile puts a write on the disk; a test makes it slow.
var syncFile = (*os.File).Sync

// usageTemp is a name for one write of path's next version: this process's and this write's own, so that
// two processes writing at once (the app and a CLI that took the lock after it) never share one.
func usageTemp(p string) string {
	return fmt.Sprintf("%s.tmp-%d-%d", p, os.Getpid(), tempSeq.Add(1))
}

// flush writes the counts if they changed, and with last is the last to. The disk is waited for without mu,
// so requests go on counting; what they count is the next write's.
func (u *Usage) flush(last bool) error {
	u.writing.Lock()
	defer u.writing.Unlock()
	b, deltas, err := u.snapshot(last)
	if b == nil || err != nil {
		return err
	}
	if err = writeUsage(u.path, b); err != nil {
		u.mu.Lock()
		u.dirty, u.deltas = true, append(deltas, u.deltas...) // the next write's again
		u.mu.Unlock()
	}
	return err
}

// snapshot is the file's next version, nil when there is nothing to write, and the read-only counts in it.
func (u *Usage) snapshot(last bool) (b []byte, deltas []usageDelta, err error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.path == "" || !u.dirty || u.closed {
		u.closed = u.closed || last
		return nil, nil, nil
	}
	u.closed = last
	if u.readOnly {
		deltas = u.deltas
		if err := u.load(); err != nil {
			return nil, nil, err
		}
		for _, d := range deltas {
			r := u.rows[d.source]
			if r == nil {
				r = &usageRow{}
				u.rows[d.source] = r
			}
			// A day or month the file has moved past since is over: its count isn't added to the new one.
			if day := dayOfT(d.at); r.Day <= day {
				if r.Day < day {
					r.Day, r.DayCount, r.DayBytes = day, 0, 0
				}
				r.DayCount += int64(d.n)
				r.DayBytes += d.bytes
			}
			if month := monthOfT(d.at); r.Month <= month {
				r.month(month)
				if d.symbol != "" && !slices.Contains(r.Symbols, d.symbol) {
					r.Symbols = append(r.Symbols, d.symbol)
				}
				r.MonthCount += int64(d.n)
				r.MonthBytes += d.bytes
			}
		}
		u.deltas = nil
	}
	doc := make(map[string]any, len(u.other)+1)
	for k, v := range u.other {
		doc[k] = v
	}
	doc["sources"] = u.rows
	if b, err = json.MarshalIndent(doc, "", "  "); err != nil {
		return nil, nil, err
	}
	u.dirty, u.flushed = false, time.Now()
	return append(b, '\n'), deltas, nil
}

// writeUsage replaces the file at path with b.
func writeUsage(path string, b []byte) error {
	// The new version is on the disk before it takes the file's name, so a crash leaves the old one or the
	// new one, never half of one.
	tmp := usageTemp(path)
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = syncFile(f)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
