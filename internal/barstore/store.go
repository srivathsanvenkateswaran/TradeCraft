// Package barstore keeps closed price bars on disk, per source, symbol and base interval, in a file a month:
// <dir>/<source>/<symbol>/<interval>/<YYYY-MM>.bin, which is appended to, and .bin.gz once the month is over
// (month.go has the format). Daily bars are in a file a decade, <YYYY>s.bin.
//
// Read tells what the store lacks as holes. The caller asks the source for them and gives its answer to Keep,
// with the ticket that Read gave: bars that were on their way while their source was forgotten are refused.
//
// Only the process that holds the data folder's lock may change the store: two at once lose bars that were
// acknowledged, and bring older ones back. So the lock is held around the whole of a Keep, KeepVisionMonth,
// SetBegins, ClearBegins, Forget, ForgetSymbol, Evict or Close, and Open is told how to see that it is. Any
// process may read at the same time.
package barstore

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"tradecraft/internal/series"
)

// DefaultCap is the size the store is kept to when Open is given none.
const DefaultCap = 2 << 30

// Times that a bar can have. A file's name has four digits for the year, and only daily bars are from before
// 1970 (Tiingo has some from 1962): a time of 0 or less in any other is a source's mistake.
var (
	firstTime = time.Date(1800, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	lastTime  = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
)

var (
	// ErrBadBar is Keep's error for a bar with a number that isn't one or a time that no bar has. Nothing of
	// that answer is kept: without the bar, the store would say that there is none at its time.
	ErrBadBar = errors.New("a bar that can't be stored")
	// ErrForgotten is the error for an answer whose bars were forgotten since its ticket was given. It is no
	// fault: there is nothing to do, and nothing to tell the user.
	ErrForgotten = errors.New("the bars were forgotten while the source was asked for them")
	// ErrNotWriter is the error for a change while this process doesn't hold the data folder's lock.
	ErrNotWriter = errors.New("the bar store can't be changed without the data folder's lock")
)

var errClosed = errors.New("the bar store is closed: TradeCraft is stopping")

// Store is the bars of one folder. Its methods can be called from any goroutine.
type Store struct {
	dir  string
	cap  int64
	disk disk
	now  func() time.Time
	// mayWrite is whether this process holds the data folder's lock.
	mayWrite func() bool

	writing sync.Mutex // held by whatever changes files, and taken before mu
	closed  bool
	tails   map[string]*tail // by a part's path, what Keep knows of its files
	flushed time.Time        // when the times of reading were last put on the files
	epoch   string           // what forgetsFile had when this process last looked

	mu   sync.Mutex
	free sync.Cond // a pin was let go, or held was
	pins map[string]int
	held string // the path whose files are being replaced or deleted, with all under it, or ""
	idx  *index // nil until something needs it, and never again
	// recount: the index isn't to be trusted, as a change failed halfway or was another process's.
	recount bool
	read    map[string]int64  // by a part's path, when it was read since the last flush
	gens    map[string]uint64 // by a source's or a symbol's folder, how often it was forgotten; "" is all
	said    map[string]bool   // files whose damage was logged
}

// tail is what Keep needs to know of a part to append to it, true while the files have these sizes and times.
type tail struct {
	raw, gz stamp
	good    int64 // where the raw file's last whole block ends
	doubt   bool  // the raw file's last write is there in part (see stored.doubt)
	fresh   series.Freshness
	all     span // from the first time to the last that the files answer for
	dup     int  // bars in the raw file that came for a time before all.to
	blocks  int  // blocks in the raw file
}

// waste is how many bytes a rewritten raw file wouldn't have.
func (t *tail) waste() int64 { return int64(t.dup+t.blocks) * recordLen }

// stamp tells one version of a file from another. The zero stamp is no file.
type stamp struct {
	size int64
	at   time.Time
}

// Open is the store in dir, which is made by the first change. It looks at none of the bars yet, and changes
// nothing. capBytes is the size it is kept to (DefaultCap, if the user didn't say). mayWrite is asked at every
// change, and while bars are being written, whether this process holds the data folder's lock.
func Open(dir string, capBytes int64, mayWrite func() bool) (*Store, error) {
	if capBytes <= 0 {
		return nil, fmt.Errorf("the bar store can't be kept to %d bytes", capBytes)
	}
	if mayWrite == nil {
		return nil, errors.New("the bar store needs to know who holds the data folder's lock")
	}
	if st, err := os.Stat(dir); err == nil && !st.IsDir() {
		return nil, fmt.Errorf("%s is a file, and the bar store needs a folder there", dir)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	s := &Store{dir: dir, cap: capBytes, disk: osDisk{}, now: time.Now, mayWrite: mayWrite, tails: map[string]*tail{},
		pins: map[string]int{}, read: map[string]int64{}, said: map[string]bool{}, gens: map[string]uint64{}}
	s.free.L = &s.mu
	s.epoch, _ = s.readEpoch()
	return s, nil
}

// ---------- who uses which files ----------

// under is whether path is dir or in it.
func under(path, dir string) bool {
	return path == dir || len(path) > len(dir) && path[len(dir)] == filepath.Separator && path[:len(dir)] == dir
}

// pin keeps paths as they are until unpin, after waiting for whatever is replacing them.
func (s *Store) pin(paths ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for slices.ContainsFunc(paths, func(p string) bool { return s.held != "" && under(p, s.held) }) {
		s.free.Wait()
	}
	for _, p := range paths {
		s.pins[p]++
	}
}

// pinUnder is pin for files in a folder that the caller has pinned. Whoever holds that folder or one above it
// waits for the caller, so the caller doesn't wait for them.
func (s *Store) pinUnder(dir string, paths ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for !under(dir, s.held) && slices.Contains(paths, s.held) {
		s.free.Wait()
	}
	for _, p := range paths {
		s.pins[p]++
	}
}

func (s *Store) unpin(paths ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range paths {
		if s.pins[p]--; s.pins[p] == 0 {
			delete(s.pins, p)
		}
	}
	s.free.Broadcast()
}

// hold has new readers of path, and of everything under it, wait until release. It waits for those there are,
// or without wait gives up when there is one. The caller holds writing.
func (s *Store) hold(path string, wait bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	used := func() bool {
		for p := range s.pins {
			if under(p, path) {
				return true
			}
		}
		return false
	}
	if !wait && used() {
		return false
	}
	s.held = path
	for used() {
		s.free.Wait()
	}
	return true
}

func (s *Store) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.held = ""
	s.free.Broadcast()
}
