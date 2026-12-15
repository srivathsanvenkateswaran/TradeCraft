package barstore

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/series"
)

var (
	errCrash = errors.New("the power is gone")
	errFull  = errors.New("the disk is full")
)

// testDisk is the real disk with Windows' rules (no open file is renamed, renamed over or deleted) that can
// stop before any step. Then it takes back what it wasn't told to keep, as a power cut may: what was written
// to a file after its last Sync, and the names that changed in a folder after its last syncDir.
type testDisk struct {
	osDisk
	t      testing.TB
	onOpen func(name string) // called after a file was opened to read
	fullAt int64             // a write of a file fails after so many bytes

	mu      sync.Mutex
	readers map[string]int
	left    int // steps until the crash, or -1
	dead    bool
	torn    int                 // what is in the place of what wasn't synced: nothing, half of it, zeros
	undo    map[string][]func() // by folder, the changes of names the disk may lose
	unsaved map[string]*testFile
}

func newTestDisk(t testing.TB) *testDisk {
	return &testDisk{t: t, left: -1, readers: map[string]int{}, undo: map[string][]func(){}, unsaved: map[string]*testFile{}}
}

// step is called before everything that changes the disk.
func (d *testDisk) step() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.dead || d.left == 0 {
		d.dead = true
		return errCrash
	}
	if d.left > 0 {
		d.left--
	}
	return nil
}

func (d *testDisk) closed(op, name string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for open, n := range d.readers {
		if n > 0 && within(open, name) {
			d.t.Errorf("%s of %s while it is read", op, name)
		}
	}
}

type testFile struct {
	file
	d        *testDisk
	name     string
	synced   int64
	written  int64
	toRead   bool
	isClosed bool
}

func (d *testDisk) open(name string) (file, error) {
	f, err := d.osDisk.open(name)
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.readers[name]++
	d.mu.Unlock()
	if fn := d.onOpen; fn != nil {
		fn(name)
	}
	return &testFile{file: f, d: d, name: name, toRead: true}, nil
}

func (d *testDisk) toWrite(name string, open func(string) (file, error)) (file, error) {
	if err := d.step(); err != nil {
		return nil, err
	}
	f, err := open(name)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	x := &testFile{file: f, d: d, name: name, synced: st.Size()}
	d.mu.Lock()
	d.unsaved[name] = x
	d.mu.Unlock()
	return x, nil
}

func (d *testDisk) create(name string) (file, error) { return d.toWrite(name, d.osDisk.create) }
func (d *testDisk) edit(name string) (file, error)   { return d.toWrite(name, d.osDisk.edit) }

func (f *testFile) Write(b []byte) (int, error) {
	if err := f.d.step(); err != nil {
		f.file.Write(b[:len(b)*2/3])
		return 0, err
	}
	if full := f.d.fullAt; full > 0 && f.written+int64(len(b)) > full {
		n, _ := f.file.Write(b[:full-f.written])
		return n, errFull
	}
	f.written += int64(len(b))
	return f.file.Write(b)
}

func (f *testFile) Truncate(n int64) error {
	if err := f.d.step(); err != nil {
		return err
	}
	f.synced = min(f.synced, n)
	return f.file.Truncate(n)
}

func (f *testFile) Sync() error {
	if err := f.d.step(); err != nil {
		return err
	}
	st, err := os.Stat(f.name)
	if err != nil {
		return err
	}
	f.synced = st.Size()
	return nil // the test's "disk" is the file itself
}

func (f *testFile) Close() error {
	if f.toRead && !f.isClosed {
		f.d.mu.Lock()
		f.d.readers[f.name]--
		f.d.mu.Unlock()
	}
	f.isClosed = true
	return f.file.Close()
}

func (d *testDisk) changed(dir string, undo func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.undo[dir] = append(d.undo[dir], undo)
}

func (d *testDisk) rename(from, to string) error {
	if err := d.step(); err != nil {
		return err
	}
	d.closed("rename", from)
	d.closed("rename", to)
	d.mu.Lock()
	if f := d.unsaved[from]; f != nil {
		if st, err := os.Stat(from); err == nil && f.synced != st.Size() {
			d.t.Errorf("%s got its name before the disk had it", to)
		}
		if !f.isClosed {
			d.t.Errorf("%s is renamed while it is open", from)
		}
	}
	d.mu.Unlock()
	old, oldErr := os.ReadFile(to)
	if err := d.osDisk.rename(from, to); err != nil {
		return err
	}
	d.changed(filepath.Dir(to), func() {
		os.Rename(to, from)
		if oldErr == nil {
			os.WriteFile(to, old, 0o600)
		}
	})
	return nil
}

func (d *testDisk) remove(name string) error {
	if err := d.step(); err != nil {
		return err
	}
	d.closed("removal", name)
	old, oldErr := os.ReadFile(name)
	if err := d.osDisk.remove(name); err != nil {
		return err
	}
	if oldErr == nil {
		d.changed(filepath.Dir(name), func() {
			os.MkdirAll(filepath.Dir(name), 0o700)
			os.WriteFile(name, old, 0o600)
		})
	}
	return nil
}

// removeAll stops halfway too.
func (d *testDisk) removeAll(name string) error {
	d.closed("removal", name)
	var all []string
	filepath.WalkDir(name, func(p string, _ os.DirEntry, _ error) error { all = append(all, p); return nil })
	slices.Reverse(all)
	for _, p := range all {
		if err := d.step(); err != nil {
			return err
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (d *testDisk) mkdirAll(name string) error {
	if err := d.step(); err != nil {
		return err
	}
	return d.osDisk.mkdirAll(name)
}

func (d *testDisk) syncDir(name string) error {
	if err := d.step(); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.undo, name)
	return nil
}

func (d *testDisk) touch(name string, at time.Time) error {
	if err := d.step(); err != nil {
		return err
	}
	return d.osDisk.touch(name, at)
}

// cut is the power cut: names says which of the changes of names are lost.
func (d *testDisk) cut(names string) {
	for name, f := range d.unsaved {
		st, err := os.Stat(name)
		if err != nil || st.Size() <= f.synced {
			continue
		}
		size := st.Size()
		switch d.torn {
		case 0:
			os.Truncate(name, f.synced)
		case 1:
			os.Truncate(name, (f.synced+size)/2)
		case 2:
			os.Truncate(name, f.synced)
			os.Truncate(name, size)
		}
	}
	for _, undo := range d.undo {
		slices.Reverse(undo)
		switch names {
		case "none lost":
			undo = nil
		case "last kept":
			undo = undo[1:]
		case "last lost":
			undo = undo[:1]
		}
		for _, fn := range undo {
			fn()
		}
	}
}

// model is what a store may answer: for each key and time the bar that was acknowledged, and those that a
// write that didn't finish may have brought.
type model struct {
	safe  map[Key]map[int64]series.Candle
	maybe map[Key]map[int64][]series.Candle
	loose map[Key]bool // an eviction or a forget may have taken bars of it
}

func newModel() *model {
	return &model{map[Key]map[int64]series.Candle{}, map[Key]map[int64][]series.Candle{}, map[Key]bool{}}
}

func (m *model) clone() *model {
	c := newModel()
	for k := range m.safe {
		c.safe[k], c.maybe[k] = maps.Clone(m.safe[k]), maps.Clone(m.maybe[k])
	}
	return c
}

func (m *model) write(s *Store, k Key, bars []series.Candle) error {
	if m.safe[k] == nil {
		m.safe[k], m.maybe[k] = map[int64]series.Candle{}, map[int64][]series.Candle{}
	}
	for _, c := range bars {
		m.maybe[k][c.Time] = append(m.maybe[k][c.Time], c)
	}
	err := s.Write(k, bars, live)
	if err == nil {
		for _, c := range bars {
			m.safe[k][c.Time] = c
			m.maybe[k][c.Time] = nil
		}
	}
	return err
}

func (m *model) check(s *Store) error {
	for k, safe := range m.safe {
		got, holes, err := s.Read(k, 1, at("2027-01-01 00:00"))
		if err != nil {
			return err
		}
		times := map[int64]bool{}
		for i, c := range got {
			if i > 0 && got[i-1].Time >= c.Time {
				return fmt.Errorf("%v: out of order at %d", k, c.Time)
			}
			if c != safe[c.Time] && !slices.Contains(m.maybe[k][c.Time], c) {
				return fmt.Errorf("%v: a wrong bar at %d: %v, want %v", k, c.Time, c, safe[c.Time])
			}
			times[c.Time] = true
		}
		inHole := func(t int64) bool {
			return slices.ContainsFunc(holes, func(h [2]int64) bool { return h[0] <= t && t < h[1] })
		}
		for t := range safe {
			if !times[t] && (!m.loose[k] || !inHole(t)) {
				return fmt.Errorf("%v: the bar at %d is lost", k, t)
			}
		}
		for t := range m.maybe[k] {
			if !times[t] && !inHole(t) && t >= s.Begins(k) {
				return fmt.Errorf("%v: the bar at %d is neither there nor missing", k, t)
			}
		}
	}
	return nil
}

// TestACrashAtAnyStep stops each change of the store before each of its steps, takes back what the disk needn't
// have kept, and opens the store again.
func TestACrashAtAnyStep(t *testing.T) {
	hour := Key{"tiingo", "US:AAPL", "1h"}
	other := Key{"binance", "BINANCE:ETHUSDT", "1h"}
	nov, dec := at("2026-11-01 00:00"), at("2026-12-01 00:00")
	setup := func(s *Store, m *model) error { // November raw over compressed, December raw
		return errors.Join(m.write(s, hour, walk(nov, 720, 3600, 1)), m.write(s, hour, walk(nov+36000, 30, 3600, 2)),
			m.write(s, other, walk(dec, 20, 3600, 3)), s.SetBegins(hour, nov))
	}
	for name, change := range map[string]func(s *Store, m *model) error{
		"first write": func(s *Store, m *model) error {
			return m.write(s, Key{"new", "X", "1h"}, walk(nov-86400, 800, 3600, 4))
		},
		"append":        func(s *Store, m *model) error { return m.write(s, hour, walk(nov+72000, 40, 3600, 4)) },
		"older bars":    func(s *Store, m *model) error { return m.write(s, hour, walk(nov-7200, 40, 3600, 4)) },
		"compress":      func(s *Store, m *model) error { return m.write(s, hour, walk(dec, 24, 3600, 4)) },
		"a whole month": func(s *Store, m *model) error { return m.write(s, hour, walk(nov, 720, 3600, 4)) },
		"compress twice": func(s *Store, m *model) error {
			return errors.Join(m.write(s, hour, walk(nov, 720, 3600, 4)), m.write(s, hour, walk(nov+3600, 9, 3600, 5)), s.Evict())
		},
		"evict": func(s *Store, m *model) error {
			m.loose[hour], m.loose[other] = true, true
			s.cap = 1
			return s.evictNow()
		},
		"forget": func(s *Store, m *model) error {
			m.loose[hour] = true
			return s.Forget("tiingo")
		},
		"forget a symbol, and fetch it again": func(s *Store, m *model) error {
			m.loose[hour] = true
			if err := s.ForgetSymbol("tiingo", "US:AAPL"); err != nil {
				return err
			}
			delete(m.safe, hour)
			m.loose[hour] = false
			return m.write(s, hour, walk(nov+36000, 30, 3600, 6))
		},
		"begin": func(s *Store, m *model) error { return errors.Join(s.SetBegins(hour, nov), s.SetBegins(hour, 0)) },
	} {
		t.Run(name, func(t *testing.T) {
			start, startModel := t.TempDir(), newModel()
			s, _ := openAt(t, start, 0, "2026-12-15 12:00")
			s.disk = newTestDisk(t)
			if err := setup(s, startModel); err != nil {
				t.Fatal(err)
			}
			for _, names := range []string{"none lost", "all lost", "last kept", "last lost"} {
				for torn := range 3 {
					if torn > 0 && names != "none lost" {
						break // what is in a file and which names are lost don't meet
					}
					for n := 0; ; n++ {
						dir := filepath.Join(t.TempDir(), "bars")
						if err := os.CopyFS(dir, os.DirFS(start)); err != nil {
							t.Fatal(err)
						}
						m := startModel.clone()
						s, _ := openAt(t, dir, 0, "2026-12-15 12:00")
						d := newTestDisk(t)
						s.disk = d
						d.left, d.torn = n, torn
						err := change(s, m)
						crashed := d.dead
						if !crashed && err != nil {
							t.Fatal(err)
						}
						d.cut(names)
						where := fmt.Sprintf("%s, %d, before step %d", names, torn, n)
						s, _ = openAt(t, dir, 0, "2026-12-15 12:00")
						if err := m.check(s); err != nil {
							t.Fatalf("%s: %v", where, err)
						}
						s.disk = newTestDisk(t) // which doesn't wait for the real one
						// It goes on from there: all that was lost comes again, and nothing is left over.
						if n%3 == 0 || !crashed {
							for k := range m.safe {
								if err := m.write(s, k, walk(nov+3600, 50, 3600, 8)); err != nil {
									t.Fatalf("%s: %v", where, err)
								}
							}
							if err := errors.Join(m.check(s), s.Evict(), m.check(s)); err != nil {
								t.Fatalf("%s, and after the next write: %v", where, err)
							}
							for _, f := range files(t, dir) {
								if isTemp(f) || isTrash(f) || strings.Contains(f, badMark) {
									t.Fatalf("%s: %s is left", where, f)
								}
							}
							sizeIsRight(t, s)
						}
						if !crashed {
							if n < 2 {
								t.Fatalf("only %d steps", n)
							}
							break
						}
					}
				}
			}
		})
	}
}

// evictNow is the eviction that a write ends with, without compressing first.
func (s *Store) evictNow() error {
	s.writing.Lock()
	defer s.writing.Unlock()
	s.prepare()
	// The last month used stays, so one more is made the last.
	s.mu.Lock()
	s.idx.set("none", 0, 1, math.MaxInt64)
	s.mu.Unlock()
	return s.evict()
}

// Readers, a writer, evictions and forgets at once, on a disk with Windows' rules.
func TestReadersAndAWriter(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	d := newTestDisk(t)
	s.disk = d
	keys := []Key{{"a", "X", "1h"}, {"a", "Y", "1h"}, {"b", "X", "1h"}}
	from, n := at("2026-10-01 00:00"), 1800
	// Every version of a bar has its numbers from one walk, so a mixed-up one shows.
	versions := make([][]series.Candle, 4)
	for i := range versions {
		versions[i] = walk(from, n, 3600, uint64(i))
	}
	for _, k := range keys {
		put(t, s, k, versions[0])
	}
	s.cap = s.Size() * 2 / 3
	var reads, full atomic.Int64
	stop := make(chan bool)
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			r := rand.New(rand.NewPCG(uint64(i), 1))
			for {
				select {
				case <-stop:
					return
				default:
				}
				k := keys[r.IntN(len(keys))]
				a := r.IntN(n - 1)
				b := a + 1 + r.IntN(n-a-1)
				lo, hi := from+int64(a)*3600, from+int64(b)*3600
				got, holes, err := s.Read(k, lo, hi)
				if err != nil {
					t.Error(err)
					return
				}
				missing := int64(b - a)
				for _, c := range got {
					j := int(c.Time-from) / 3600
					if !slices.ContainsFunc(versions, func(v []series.Candle) bool { return v[j] == c }) {
						t.Errorf("a bar that nobody wrote: %v", c)
						return
					}
				}
				for _, h := range holes {
					missing -= (h[1] - h[0]) / 3600
				}
				if missing != int64(len(got)) {
					t.Errorf("%d bars and holes %v for %d hours", len(got), holes, b-a)
					return
				}
				s.Begins(k)
				s.Freshness(k, lo, hi)
				reads.Add(1)
				if holes == nil {
					full.Add(1)
				}
			}
		})
	}
	r := rand.New(rand.NewPCG(7, 7))
	for i, end := 0, time.Now().Add(1500*time.Millisecond); time.Now().Before(end) || i < 50; i++ {
		k, v := keys[r.IntN(len(keys))], versions[r.IntN(len(versions))]
		a := r.IntN(n - 1)
		var err error
		switch r.IntN(12) {
		case 0:
			err = s.Evict()
		case 1:
			err = s.Forget(k.Source)
		case 2:
			err = s.ForgetSymbol(k.Source, k.Symbol)
		case 3:
			err = s.SetBegins(k, from)
		case 4, 5:
			err = s.Write(k, v, live)
		default:
			err = s.Write(k, v[a:min(n, a+200)], live)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	close(stop)
	wg.Wait()
	t.Logf("%d reads, %d of them without a hole", reads.Load(), full.Load())
	if reads.Load() < 20 || full.Load() == 0 {
		t.Errorf("%d reads, %d of them without a hole", reads.Load(), full.Load())
	}
	sizeIsRight(t, s)
}

// Another process reads a store that this one writes (the command line beside the app), without this one's
// pins: the months it reads are whole all the same.
func TestAnotherProcessReads(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there the writer waits for the other process's reader, and leaves the month raw")
	}
	dir := t.TempDir()
	s, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	k := Key{"a", "X", "1h"}
	from := at("2026-11-01 00:00")
	bars := walk(from, 720, 3600, 1)
	put(t, s, k, bars[:700])
	stop := make(chan bool)
	var wg sync.WaitGroup
	wg.Go(func() {
		other, _ := openAt(t, dir, 0, "2026-12-15 12:00")
		for {
			select {
			case <-stop:
				return
			default:
			}
			got, _, _ := other.Read(k, from, from+700*3600)
			if !slices.Equal(got, bars[:700]) {
				t.Errorf("%d bars of 700", len(got))
				return
			}
		}
	})
	for range 60 {
		put(t, s, k, bars[300:500])
		if err := s.Evict(); err != nil {
			t.Fatal(err)
		}
	}
	close(stop)
	wg.Wait()
}

var _ io.Writer = (*testFile)(nil)
