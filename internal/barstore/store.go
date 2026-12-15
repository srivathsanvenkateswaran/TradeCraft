// Package barstore keeps closed price bars on disk, per source, symbol and base interval, in a file a month:
// <dir>/<source>/<symbol>/<interval>/<YYYY-MM>.bin, which is appended to, and .bin.gz once the month is over
// (month.go has the format). What the store lacks is told as holes, for the caller to ask the source for.
//
// Only the process that holds the data folder's lock may call what changes the store: Write, WriteSpan,
// SetBegins, Forget, ForgetSymbol, Evict and Close. Any process may read at the same time.
package barstore

import (
	"bufio"
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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

// ErrBadBar is Write's error for a bar with a number that isn't one or a time that no bar has. Nothing of
// that write is kept: without the bar, the store would say that there is none at its time.
var ErrBadBar = errors.New("a bar that can't be stored")

var errClosed = errors.New("the bar store is closed: TradeCraft is stopping")

// Store is the bars of one folder. Its methods can be called from any goroutine.
type Store struct {
	dir  string
	cap  int64
	disk disk
	now  func() time.Time

	writing sync.Mutex // held by whatever changes files, and taken before mu
	closed  bool
	tails   map[string]*tail // by a month's path, what Write knows of its files
	flushed time.Time        // when the times of reading were last put on the files

	mu   sync.Mutex
	free sync.Cond // a pin was let go, or held was
	pins map[string]int
	held string // the path whose files are being replaced or deleted, with all under it, or ""
	idx  *index // nil until something needs it
	read map[string]int64
	said map[string]bool // files whose damage was logged
}

// tail is what Write needs to know of a month to append to it, true while the files have these sizes and times.
type tail struct {
	raw, gz stamp
	good    int64 // where the raw file's last whole block ends
	fresh   series.Freshness
	last    int64 // the end of the latest span in the raw file
	n, dup  int   // bars in the raw file, and those of them that came for a time before last
}

// stamp tells one version of a file from another. The zero stamp is no file.
type stamp struct {
	size int64
	at   time.Time
}

// Open is the store in dir, which is made by the first write. It reads nothing yet, and changes nothing.
// capBytes is the size it is kept to, DefaultCap for 0 or less.
func Open(dir string, capBytes int64) (*Store, error) {
	if st, err := os.Stat(dir); err == nil && !st.IsDir() {
		return nil, fmt.Errorf("%s is a file, and the bar store needs a folder there", dir)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if capBytes <= 0 {
		capBytes = DefaultCap
	}
	s := &Store{dir: dir, cap: capBytes, disk: osDisk{}, now: time.Now, tails: map[string]*tail{},
		pins: map[string]int{}, read: map[string]int64{}, said: map[string]bool{}}
	s.free.L = &s.mu
	return s, nil
}

// ---------- who uses which files ----------

// within is whether path is under or is dir.
func within(path, dir string) bool {
	return path == dir || len(path) > len(dir) && path[len(dir)] == filepath.Separator && path[:len(dir)] == dir
}

// pin keeps paths as they are until unpin, after waiting for whatever is replacing them.
func (s *Store) pin(paths ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for slices.ContainsFunc(paths, func(p string) bool { return s.held != "" && within(p, s.held) }) {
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
	for !within(dir, s.held) && slices.Contains(paths, s.held) {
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
			if within(p, path) {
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

// ---------- reading ----------

// Read is the stored bars of k with from <= time < to, in order, and the spans inside [from, to) that the
// store doesn't have. A time without a bar that the source was asked about (a weekend between two bars of one
// answer) is no hole, nor is what comes before Begins. A month that can't be read is a hole. The error is for
// a key that the store doesn't keep.
func (s *Store) Read(k Key, from, to int64) (bars []series.Candle, holes [][2]int64, err error) {
	p, err := k.place()
	if err != nil || from >= to {
		return nil, nil, err
	}
	months, begins := s.load(p, from, to, scan{from: from, to: to})
	n := 0
	var spans []span
	for _, d := range months {
		n += len(d.bars)
	}
	if len(months) == 1 {
		bars = months[0].bars
	} else if n > 0 {
		bars = make([]series.Candle, 0, n)
	}
	for _, d := range months {
		if len(months) > 1 {
			bars = append(bars, d.bars...)
		}
		spans = append(spans, d.spans...)
	}
	if begins != 0 {
		from = max(from, begins)
	}
	return bars, holesIn(from, to, join(spans), bars, p.apart), nil
}

// holesIn is what spans leave of [from, to). What is left before a stored bar, and is too short for another
// bar to be in it, is no hole: a day's bar answers for 22 hours, and the next comes after 24.
func holesIn(from, to int64, spans []span, bars []series.Candle, apart int64) (holes [][2]int64) {
	hole := func(a, b int64, inner bool) {
		if a >= b {
			return
		}
		if inner && b-a < apart {
			if _, ok := slices.BinarySearchFunc(bars, b, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) }); ok {
				return
			}
		}
		holes = append(holes, [2]int64{a, b})
	}
	at, inner := from, false
	for _, x := range spans {
		hole(at, min(x.from, to), inner)
		at, inner = max(at, x.to), true
	}
	hole(at, to, false)
	return holes
}

// Freshness is the least current freshness of k's months in [from, to), as Write was given it.
func (s *Store) Freshness(k Key, from, to int64) series.Freshness {
	p, err := k.place()
	if err != nil || from >= to {
		return series.Freshness{}
	}
	months, _ := s.load(p, from, to, freshOnly)
	var f series.Freshness
	for _, d := range months {
		f = series.Worse(f, d.fresh)
	}
	return f
}

// load reads the months of p that [from, to) touches, several at a time, and the time p begins.
func (s *Store) load(p place, from, to int64, want scan) ([]stored, int64) {
	dir := filepath.Join(s.dir, p.dir)
	s.pin(dir)
	defer s.unpin(dir)
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.say(dir, err)
	}
	var months []month
	for _, e := range entries {
		if m, ext, ok := parseFile(e.Name()); ok && (ext == rawExt || ext == gzExt) && m.start() < to && (m+1).start() > from {
			months = append(months, m)
		}
	}
	slices.Sort(months)
	months = slices.Compact(months)
	paths := make([]string, len(months), len(months)+1)
	for i, m := range months {
		paths[i] = filepath.Join(dir, m.String())
	}
	paths = append(paths, filepath.Join(dir, beginsFile))
	s.pinUnder(dir, paths...)
	defer s.unpin(paths...)

	out := make([]stored, len(months))
	var next atomic.Int32
	var wg sync.WaitGroup
	for range min(len(months), runtime.GOMAXPROCS(0), 8) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(months); i = int(next.Add(1)) - 1 {
				d, bad, err := readMonth(s.disk, paths[i], p, months[i], want)
				for _, name := range bad {
					s.say(name, errForeign)
				}
				if err != nil {
					s.say(paths[i], err)
					d = stored{} // a file that the disk didn't give may have newer bars than the other has
				}
				out[i] = d
			}
		})
	}
	wg.Wait()
	begins := s.begins(p)
	now := s.now().UnixNano()
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, m := range months {
		s.read[paths[i]] = now
		s.idx.use(p.dir, m, now)
	}
	return out, begins
}

// say logs once that a file or folder can't be read.
func (s *Store) say(name string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.said[name] {
		s.said[name] = true
		log.Printf("bar store: %s can't be read, so its bars are asked for again: %v", name, err)
	}
}

// ---------- writing ----------

// Write keeps closed bars of k, with how current they were. It answers when the disk has them. A bar for a
// time that the store has replaces the stored one; of two in bars with one time the later in the list counts,
// and bars needn't be in order. The bars are taken as one answer of the source, with nothing left out between
// the first and the last. A bar that can't be one (ErrBadBar) refuses them all.
//
// The caller leaves out the forming bar, which the store can't tell from a closed one.
func (s *Store) Write(k Key, bars []series.Candle, f series.Freshness) error {
	p, err := k.place()
	if err != nil || len(bars) == 0 {
		return err
	}
	if bars, err = checked(p, bars); err != nil {
		return err
	}
	last := bars[len(bars)-1].Time
	// It ends with the month, so that a bar doesn't start the next month's file.
	return s.write(p, bars[0].Time, min(last+p.apart, (monthOf(last)+1).start()), bars, f)
}

// WriteSpan is Write for an answer to a question about [from, to): the source has no other bars there than
// these, or none at all. It is how a hole that has no bars (a holiday) stops being one. to must not be after
// the open of the newest bar the source has, since what it has later would never be asked for; times that can
// still get a bar by this computer's clock are left out.
func (s *Store) WriteSpan(k Key, from, to int64, bars []series.Candle, f series.Freshness) error {
	p, err := k.place()
	if err != nil {
		return err
	}
	if bars, err = checked(p, bars); err != nil {
		return err
	}
	if from < firstTime || to > lastTime || len(bars) > 0 && (bars[0].Time < from || bars[len(bars)-1].Time >= to) {
		return fmt.Errorf("the span from %d to %d doesn't hold the bars written with it", from, to)
	}
	to = min(to, s.now().Unix()-p.sec+1)
	if len(bars) > 0 {
		to = max(to, bars[len(bars)-1].Time+1)
	}
	if from >= to {
		return nil
	}
	return s.write(p, from, to, bars, f)
}

// checked is bars in order, each time once, or ErrBadBar. It leaves the caller's slice as it is.
func checked(p place, bars []series.Candle) ([]series.Candle, error) {
	sorted := true
	for i, c := range bars {
		if c.Time < firstTime || c.Time >= lastTime-86400 || c.Time == 0 || c.Time < 0 && p.sec < 86400 {
			return nil, fmt.Errorf("%w: its time is %d", ErrBadBar, c.Time)
		}
		for _, v := range [...]float64{c.Open, c.High, c.Low, c.Close, c.Volume} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("%w: the one at %d has the number %v", ErrBadBar, c.Time, v)
			}
		}
		sorted = sorted && (i == 0 || bars[i-1].Time < c.Time)
	}
	if !sorted {
		bars = inOrder(slices.Clone(bars))
	}
	return bars, nil
}

func (s *Store) write(p place, from, to int64, bars []series.Candle, f series.Freshness) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	if s.closed {
		return errClosed
	}
	s.prepare()
	dir := filepath.Join(s.dir, p.dir)
	if b := s.begins(p); b != 0 && from < b {
		// Off before the bars are there: in between the store only knows less.
		if err := s.setBegins(p, 0); err != nil {
			return err
		}
	}
	first, last := monthOf(from), monthOf(to-1)
	renamed := false
	for m := first; m <= last; m++ {
		// Each time: evicting the month before, when readers used every other one since, took the folder too.
		if err := s.makeDir(dir); err != nil {
			return err
		}
		end := min(to, (m + 1).start())
		n, _ := slices.BinarySearchFunc(bars, end, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) })
		r, err := s.writeMonth(p, dir, m, max(from, m.start()), end, bars[:n], f)
		renamed = renamed || r
		if err != nil {
			return fmt.Errorf("the bar store couldn't write %s of %s: %w", m, p.dir, err)
		}
		bars = bars[n:]
		s.housekeep(s.evict())
	}
	if renamed {
		if err := s.disk.syncDir(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	s.mergeEnded(p, dir, first, last)
	if now := s.now(); now.Sub(s.flushed) > 10*time.Minute {
		s.flush()
	}
	s.housekeep(s.evict())
	return nil
}

// housekeep logs what went wrong after the bars were safe. The next write tries it again.
func (s *Store) housekeep(err error) {
	if err != nil {
		log.Printf("bar store: %v", err)
	}
}

// makeDir makes a series' folder and sees to it that the disk has the names of the new ones.
func (s *Store) makeDir(dir string) error {
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	var parents []string // of the folders that aren't there yet
	for d := dir; ; {
		if _, err := os.Stat(d); !errors.Is(err, fs.ErrNotExist) || d == filepath.Dir(d) {
			break
		}
		d = filepath.Dir(d)
		parents = append(parents, d)
	}
	if err := s.disk.mkdirAll(dir); err != nil {
		return err
	}
	for _, d := range parents {
		if err := s.disk.syncDir(d); err != nil {
			return err
		}
	}
	return nil
}

// The raw file is rewritten into the .bin.gz before its month is over when at least dupsWorth of its bars, and
// half of them all, came for times it had, and after it when it is rawWorth and as big as the .bin.gz is. A
// smaller one waits for a write to another month or for Evict.
const (
	dupsWorth = 8192
	rawWorth  = 1 << 20
)

// writeMonth puts bars, the answer for [from, to) inside month m, on the disk. renamed is whether a file got
// its name, which the caller still has to make the disk know.
func (s *Store) writeMonth(p place, dir string, m month, from, to int64, bars []series.Candle, f series.Freshness) (renamed bool, err error) {
	base := filepath.Join(dir, m.String())
	t, err := s.tail(p, base, m)
	if err != nil {
		return false, err
	}
	ended := (m + 1).start() <= s.now().Unix()
	whole := from <= m.start() && to >= (m+1).start()
	isNew := t.raw == stamp{} && t.gz == stamp{}
	if !whole {
		f = series.Worse(t.fresh, f) // some of the month's bars are still the older ones
	}
	if isNew && ended && whole {
		d := stored{bars: bars, spans: []span{{from, to}}, fresh: f}
		if err := s.replace(base+gzExt, func(w io.Writer) error { return d.zip(w, p, m) }); err != nil {
			return false, err
		}
		s.settled(p, base, m, &tail{good: recordLen, fresh: f, last: math.MinInt64})
		return true, nil
	}
	var fresh []byte
	if f != t.fresh {
		if fresh, err = freshRows(f); err != nil {
			return false, err
		}
	}
	next := *t
	next.fresh, next.n = f, t.n+len(bars)
	for _, c := range bars {
		if c.Time >= t.last {
			break
		}
		next.dup++
	}
	next.last = max(t.last, to)
	if t.raw == (stamp{}) {
		b := appendBlocks(header(p, m, false, 0), blockSeed(p, m, false), false, from, to, bars, fresh)
		next.good = int64(len(b))
		err = s.replace(base+rawExt, func(w io.Writer) error { _, err := w.Write(b); return err })
		renamed = true
	} else {
		b := appendBlocks(nil, blockSeed(p, m, false), false, from, to, bars, fresh)
		next.good = t.good + int64(len(b))
		err = s.append(base+rawExt, t.good, b)
	}
	if err != nil {
		delete(s.tails, base)
		return false, err
	}
	s.settled(p, base, m, &next)
	if next.dup >= dupsWorth && next.dup >= next.n/2 || ended && (whole || next.good >= rawWorth && next.good >= next.gz.size) {
		s.housekeep(s.merge(p, dir, m))
	}
	return renamed, nil
}

// append puts b at good, the end of the file's last whole block: what a crash left after it goes.
func (s *Store) append(name string, good int64, b []byte) error {
	f, err := s.disk.edit(name)
	if err != nil {
		return err
	}
	if err = f.Truncate(good); err == nil {
		_, err = f.Seek(good, io.SeekStart)
	}
	if err == nil {
		if _, err = f.Write(b); err == nil {
			err = f.Sync()
		}
		if err != nil {
			f.Truncate(good) // not stored, so not shown either
		}
	}
	return errors.Join(err, f.Close())
}

var tempSeq atomic.Int64

// tempMark is in the name of every file that isn't whole yet.
const tempMark = ".tmp-"

// replace writes a file under another name and gives it its own when the disk has all of it.
func (s *Store) replace(name string, fill func(io.Writer) error) error {
	tmp := fmt.Sprintf("%s%s%d-%d", name, tempMark, os.Getpid(), tempSeq.Add(1))
	f, err := s.disk.create(tmp)
	if err != nil {
		return err
	}
	b := bufio.NewWriterSize(f, 64<<10)
	if err = fill(b); err == nil {
		err = b.Flush()
	}
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err == nil {
		err = s.disk.rename(tmp, name)
	}
	if err != nil {
		s.disk.remove(tmp)
	}
	return err
}

// tail is what a month's files have, as far as appending needs it. Files that aren't ours are set aside.
func (s *Store) tail(p place, base string, m month) (*tail, error) {
	raw, err := s.stamp(base + rawExt)
	if err != nil {
		return nil, err
	}
	gz, err := s.stamp(base + gzExt)
	if err != nil {
		return nil, err
	}
	if t := s.tails[base]; t != nil && t.raw == raw && t.gz == gz {
		return t, nil
	}
	t := &tail{raw: raw, gz: gz, good: recordLen, last: math.MinInt64}
	if gz != (stamp{}) {
		var d stored
		switch err := s.scan(base+gzExt, true, &d, p, m, freshOnly); {
		case err == errForeign:
			if err := s.setAside(base, gzExt); err != nil {
				return nil, err
			}
			t.gz = stamp{}
		case err != nil:
			return nil, err
		}
		t.fresh = d.fresh
	}
	if raw != (stamp{}) {
		d := stored{fresh: t.fresh}
		switch err := s.scan(base+rawExt, false, &d, p, m, wholeMonth); {
		case err == errForeign:
			if err := s.setAside(base, rawExt); err != nil {
				return nil, err
			}
			t.raw = stamp{}
		case err != nil:
			return nil, err
		default:
			t.good, t.fresh, t.n = d.good, d.fresh, d.n
			for _, x := range d.spans {
				t.last = max(t.last, x.to)
			}
			d.settle()
			t.dup = t.n - len(d.bars)
		}
	}
	if t.raw != (stamp{}) {
		s.tails[base] = t
	}
	return t, nil
}

func (s *Store) scan(name string, zipped bool, d *stored, p place, m month, want scan) error {
	f, err := s.disk.open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return d.read(f, zipped, p, m, want)
}

func (s *Store) stamp(name string) (stamp, error) {
	st, err := os.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return stamp{}, nil
	}
	if err != nil {
		return stamp{}, err
	}
	if !st.Mode().IsRegular() {
		return stamp{}, errors.New(name + " isn't a file")
	}
	return stamp{st.Size(), st.ModTime()}, nil
}

// settled notes a month's files as they are after a write.
func (s *Store) settled(p place, base string, m month, t *tail) {
	var rerr, gerr error
	t.raw, rerr = s.stamp(base + rawExt)
	t.gz, gerr = s.stamp(base + gzExt)
	delete(s.tails, base)
	if rerr == nil && gerr == nil && t.raw != (stamp{}) { // without a raw file there is little to find out again
		s.tails[base] = t
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idx.set(p.dir, m, t.raw.size+t.gz.size, s.now().UnixNano())
}

// badMark is in the name of a file that was set aside.
const badMark = ".bad-"

// setAside gives a file that isn't one of ours another name. It is kept until the store needs the room.
func (s *Store) setAside(base, ext string) error {
	s.hold(base, true)
	defer s.release()
	bad := fmt.Sprintf("%s%s%s%d", base, ext, badMark, s.now().UnixNano())
	if err := s.disk.rename(base+ext, bad); err != nil {
		return err
	}
	log.Printf("bar store: %s isn't a month that this version reads, so it is kept as %s", base+ext, filepath.Base(bad))
	if st, err := s.stamp(bad); err == nil {
		s.mu.Lock()
		s.idx.setBad(bad, st.size)
		s.mu.Unlock()
	}
	return nil
}

// merge writes a month's two files into one new .bin.gz. While somebody reads the month it does nothing.
func (s *Store) merge(p place, dir string, m month) error {
	base := filepath.Join(dir, m.String())
	if _, err := s.tail(p, base, m); err != nil { // sets aside what isn't ours
		return err
	}
	d, bad, err := readMonth(s.disk, base, p, m, wholeMonth)
	if err != nil || len(bad) > 0 {
		return err
	}
	// The rename is replace's last step, so the month is held from before it until the .bin is gone.
	held := false
	defer func() {
		if held {
			s.release()
		}
	}()
	errRead := errors.New("the month is being read")
	err = s.replace(base+gzExt, func(w io.Writer) error {
		if err := d.zip(w, p, m); err != nil {
			return err
		}
		if held = s.hold(base, false); !held {
			return errRead
		}
		return nil
	})
	if errors.Is(err, errRead) {
		return nil
	}
	if err == nil {
		err = s.disk.syncDir(dir) // the .bin may go only when the disk knows the new file by its name
	}
	if err == nil {
		err = s.disk.remove(base + rawExt)
	}
	if err != nil {
		delete(s.tails, base)
		return fmt.Errorf("%s couldn't be compressed: %w", base+rawExt, err)
	}
	s.mu.Lock()
	used := s.idx.used(p.dir, m)
	s.mu.Unlock()
	if used != 0 {
		s.disk.touch(base+gzExt, time.Unix(0, used))
	}
	s.settled(p, base, m, &tail{good: recordLen, fresh: d.fresh, last: math.MinInt64})
	if used != 0 {
		s.mu.Lock()
		s.idx.use(p.dir, m, used) // compressing it is no use of it
		s.mu.Unlock()
	}
	return nil
}

// mergeEnded compresses the months of p that are over and still have a raw file, except from first to last,
// which were just written and may soon be again.
func (s *Store) mergeEnded(p place, dir string, first, last month) {
	for _, e := range list(dir) {
		m, ext, ok := parseFile(e.Name())
		if ok && ext == rawExt && (m < first || m > last) && (m+1).start() <= s.now().Unix() {
			s.housekeep(s.merge(p, dir, m))
		}
	}
}

// Close puts the times of reading on the files, for the next start's evictions, after a write that is under
// way. Writing then fails; reading goes on.
func (s *Store) Close() error {
	s.writing.Lock()
	defer s.writing.Unlock()
	if !s.closed {
		s.closed = true
		s.flush()
	}
	return nil
}

// ---------- where a series begins ----------

const beginsFile = "begins"

var beginsMagic = [8]byte{'T', 'C', 'B', 'E', 'G', 'I', 'N', '\n'}

// beginsRow is the file: magic[8] version:u32 zero:u32 time:i64 key[16] zero:u32 crc:u32.
func beginsRow(p place, t int64) []byte {
	b := make([]byte, recordLen)
	copy(b, beginsMagic[:])
	le.PutUint32(b[8:], version)
	le.PutUint64(b[16:], uint64(t))
	copy(b[24:40], p.id[:])
	le.PutUint32(b[44:], crc32.Checksum(b[:44], castagnoli))
	return b
}

// begins is the stored begin, 0 for none or one that can't be read. The caller has pinned the file or holds
// writing.
func (s *Store) begins(p place) int64 {
	f, err := s.disk.open(filepath.Join(s.dir, p.dir, beginsFile))
	if err != nil {
		return 0
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, recordLen+1))
	if err != nil || len(b) != recordLen {
		return 0
	}
	if t := int64(le.Uint64(b[16:])); bytes.Equal(b, beginsRow(p, t)) {
		return t
	}
	return 0
}

// Begins is the time of k's first bar ever, known once its source has run out there (SetBegins), or 0.
func (s *Store) Begins(k Key) int64 {
	p, err := k.place()
	if err != nil {
		return 0
	}
	name := filepath.Join(s.dir, p.dir, beginsFile)
	s.pin(name)
	defer s.unpin(name)
	return s.begins(p)
}

// SetBegins keeps the time of k's first bar ever, 0 to forget it. A write of older bars forgets it too.
func (s *Store) SetBegins(k Key, t int64) error {
	p, err := k.place()
	if err != nil {
		return err
	}
	if t != 0 && (t < firstTime || t >= lastTime) {
		return fmt.Errorf("no bars begin at %d", t)
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	if s.closed {
		return errClosed
	}
	if s.begins(p) == t {
		return nil
	}
	s.prepare()
	return s.setBegins(p, t)
}

func (s *Store) setBegins(p place, t int64) error {
	dir := filepath.Join(s.dir, p.dir)
	name := filepath.Join(dir, beginsFile)
	if t != 0 {
		if err := s.makeDir(dir); err != nil {
			return err
		}
	}
	s.hold(name, true)
	defer s.release()
	var err error
	if t == 0 {
		if err = s.disk.remove(name); errors.Is(err, fs.ErrNotExist) {
			return nil
		}
	} else {
		err = s.replace(name, func(w io.Writer) error { _, err := w.Write(beginsRow(p, t)); return err })
	}
	if err != nil {
		return err
	}
	return s.disk.syncDir(dir)
}

// ---------- forgetting ----------

// trashMark starts the name of a folder that is being deleted. No source's folder starts so.
const trashMark = ".trash-"

// Forget deletes everything that came from source. Its bars are gone for every reader at once, also when the
// deletion itself is cut short; the next change then finishes it.
func (s *Store) Forget(source string) error {
	if source == "" {
		return errors.New("which source's bars to forget wasn't said")
	}
	return s.forget(sourceDir(source))
}

// ForgetSymbol deletes what came from source for symbol, in every interval (after a split, say).
func (s *Store) ForgetSymbol(source, symbol string) error {
	if source == "" || symbol == "" {
		return errors.New("which bars to forget wasn't said")
	}
	return s.forget(filepath.Join(sourceDir(source), symbolDir(symbol)))
}

func (s *Store) forget(rel string) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	if s.closed {
		return errClosed
	}
	s.prepare()
	path := filepath.Join(s.dir, rel)
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	trash := filepath.Join(s.dir, fmt.Sprintf("%s%d-%d", trashMark, s.now().UnixNano(), tempSeq.Add(1)))
	s.hold(path, true)
	err := s.disk.rename(path, trash)
	if err != nil {
		trash = path // another process reads a file in it, on Windows: delete what can be
	}
	for base := range s.tails {
		if within(base, path) {
			delete(s.tails, base)
		}
	}
	s.mu.Lock()
	for base := range s.read {
		if within(base, path) {
			delete(s.read, base)
		}
	}
	s.idx.forget(rel, path)
	s.mu.Unlock()
	if err != nil {
		err = s.disk.removeAll(trash)
		s.release()
	} else {
		s.release()
		err = s.disk.syncDir(filepath.Dir(path))
		err = errors.Join(err, s.disk.syncDir(s.dir), s.disk.removeAll(trash))
	}
	if err != nil {
		s.mu.Lock()
		s.idx = nil // what is left is counted again
		s.mu.Unlock()
		return fmt.Errorf("the bar store couldn't delete all of %s: %w", rel, err)
	}
	return nil
}

// isTrash is whether a name is of a folder to delete, and isTemp of a file that was never finished.
func isTrash(name string) bool { return strings.HasPrefix(name, trashMark) }
func isTemp(name string) bool  { return strings.Contains(name, tempMark) }
