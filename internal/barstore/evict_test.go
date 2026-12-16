package barstore

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// fill writes, for each of n symbols and a minute apart, the same month that is over, some 20 KB each.
func fill(t testing.TB, s *Store, clock *time.Time, n int) (keys []Key, bars []series.Candle) {
	bars = walk(at("2026-11-01 00:00"), 720, 3600, 1)
	for i := range n {
		k := Key{"binance", fmt.Sprintf("BINANCE:S%d", i), "1h"}
		*clock = clock.Add(time.Minute)
		put(t, s, k, bars)
		// As if the disk went by the test's clock: the files keep when they were last used.
		if err := os.Chtimes(monthFile(s, k, "2026-11.bin.gz"), *clock, *clock); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	return keys, bars
}

func has(t testing.TB, s *Store, k Key, m string) bool {
	_, err1 := os.Stat(monthFile(s, k, m+rawExt))
	_, err2 := os.Stat(monthFile(s, k, m+gzExt))
	return err1 == nil || err2 == nil
}

func TestEvictionTakesTheLeastRecentlyRead(t *testing.T) {
	dir := t.TempDir()
	s, clock := openAt(t, dir, 0, "2026-12-15 12:00")
	keys, bars := fill(t, s, clock, 5)
	one := s.Size() / 5
	from, to := bars[0].Time, bars[0].Time+60
	*clock = clock.Add(time.Hour)
	check(t, s, keys[0], from, to, bars[:1])
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	// The next process knows what was read.
	s, _ = openAt(t, dir, 3*one+one/2, "2026-12-15 15:00")
	if err := s.Evict(); err != nil {
		t.Fatal(err)
	}
	var left []bool
	for _, k := range keys {
		left = append(left, has(t, s, k, "2026-11"))
	}
	if !slices.Equal(left, []bool{true, false, false, true, true}) {
		t.Errorf("left %v", left)
	}
	sizeIsRight(t, s)
	if _, err := os.Stat(monthFile(s, keys[1], "")); err == nil {
		t.Error("an evicted symbol's empty folder is still there")
	}
	check(t, s, keys[1], bars[0].Time, bars[0].Time+720*3600, nil, [2]int64{bars[0].Time, bars[0].Time + 720*3600})
}

func TestEvictionSparesWhatIsRead(t *testing.T) {
	s, clock := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	keys, bars := fill(t, s, clock, 4)
	s.cap = s.Size() / 4 * 11 / 10
	d := newTestDisk(t)
	s.disk = d
	reading, goOn := make(chan bool), make(chan bool)
	d.onOpen = func(name string) {
		if strings.Contains(name, "S0") && strings.HasSuffix(name, gzExt) {
			d.onOpen = nil
			reading <- true
			<-goOn
		}
	}
	done := make(chan []series.Candle)
	go func() {
		got, _ := s.Read(keys[0], bars[0].Time, bars[0].Time+720*3600)
		done <- got.Bars
	}()
	<-reading
	if err := s.Evict(); err != nil {
		t.Fatal(err)
	}
	for i, k := range keys {
		if has(t, s, k, "2026-11") != (i == 0 || i == 3) { // the last one used stays in any case
			t.Errorf("symbol %d: there %v", i, i != 0 && i != 3)
		}
	}
	close(goOn)
	if !slices.Equal(<-done, bars) {
		t.Error("the reader didn't get its month")
	}
	if s.Size() <= s.cap {
		t.Fatal("the test holds nothing over the cap")
	}
	if err := s.Evict(); err != nil || s.Size() > s.cap {
		t.Error("over the cap after the reader is done", err)
	}
}

func TestTheCapHoldsAfterEveryWrite(t *testing.T) {
	s, clock := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	fill(t, s, clock, 1)
	month := s.Size()
	s.cap = 4*month + 100
	for i := range 12 {
		*clock = clock.Add(time.Minute)
		k := Key{"tiingo", fmt.Sprintf("US:S%d", i%3), "1h"}
		put(t, s, k, walk(at("2026-01-01 00:00"), 24*31*(i%4+1), 3600, uint64(i)))
		if s.Size() > s.cap {
			t.Errorf("write %d: %d bytes with a cap of %d", i, s.Size(), s.cap)
		}
		sizeIsRight(t, s)
	}
	// With a cap smaller than a month the last one written stays.
	s.cap = 1
	k := Key{"tiingo", "US:LAST", "1h"}
	*clock = clock.Add(time.Minute)
	put(t, s, k, walk(at("2026-10-01 00:00"), 24*61, 3600, 1))
	if got := files(t, s.dir); len(got) != 1 || !strings.HasSuffix(got[0], "US%3ALAST/1h/2026-11.bin.gz") {
		t.Errorf("left %v", got)
	}
}

func TestWhatWasSetAsideGoesFirst(t *testing.T) {
	s, clock := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	keys, bars := fill(t, s, clock, 3)
	os.WriteFile(monthFile(s, keys[1], "2026-11.bin.gz"), make([]byte, 5000), 0o600)
	put(t, s, keys[1], bars)
	bad := func() (n int) {
		for _, f := range files(t, s.dir) {
			if strings.Contains(f, badMark) {
				n++
			}
		}
		return n
	}
	sizeIsRight(t, s)
	if bad() != 1 {
		t.Fatal("nothing was set aside")
	}
	s.cap = s.Size() - 1
	if err := s.Evict(); err != nil {
		t.Fatal(err)
	}
	if bad() != 0 || !has(t, s, keys[0], "2026-11") {
		t.Errorf("left %v", files(t, s.dir))
	}
	sizeIsRight(t, s)
}

// Compressing a month is no use of it: the new file has the time the old one was read.
func TestCompressingKeepsTheTimeOfReading(t *testing.T) {
	s, clock := openAt(t, t.TempDir(), 0, "2026-11-29 12:00")
	k := Key{"binance", "BINANCE:OLD", "1h"}
	bars := walk(at("2026-11-02 00:00"), 100, 3600, 1)
	put(t, s, k, bars)
	*clock = clock.Add(time.Hour)
	check(t, s, k, bars[0].Time, bars[0].Time+3600, bars[:1])
	read := *clock
	*clock = time.Unix(at("2026-12-15 12:00"), 0)
	if err := s.Evict(); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(monthFile(s, k, "2026-11.bin.gz"))
	if err != nil {
		t.Fatal(err)
	}
	if !st.ModTime().Equal(read) {
		t.Errorf("the file's time is %v, want %v", st.ModTime(), read)
	}
}

// At the cap a write deletes some months at once, so that most writes needn't look for any.
func TestEvictionMakesRoomForMore(t *testing.T) {
	s, clock := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	d := newTestDisk(t)
	s.disk = d
	s.cap = 200 * 4096
	from := at("2026-11-01 00:00")
	write := func(i int) int {
		*clock = clock.Add(time.Second)
		before := len(files(t, s.dir))
		put(t, s, Key{"b", fmt.Sprint(i), "1h"}, walk(from, 2, 3600, 1))
		return before + 1 - len(files(t, s.dir))
	}
	for i := range 199 {
		write(i)
	}
	evictions, most := 0, 0
	for i := range 100 {
		if n := write(200 + i); n > 0 {
			evictions++
			most = max(most, n)
		}
		if s.Size() > s.cap {
			t.Fatalf("%d bytes, over the cap", s.Size())
		}
	}
	if evictions > 12 || evictions == 0 || most > 12 {
		t.Errorf("%d of 100 writes deleted something, %d files at most", evictions, most)
	}
}

// Windows doesn't rename a folder in which another process reads a file. Then the files go one by one, and
// when one can't, nothing older is shown for it, the caller is told, and can try again.
func TestForgetWhileAnotherProcessReads(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	k := Key{"binance", "BINANCE:BTCUSDT", "1h"}
	nov, dec := at("2026-11-01 00:00"), at("2026-12-01 00:00")
	older, newer := walk(nov, 720, 3600, 1), walk(nov, 400, 3600, 2)
	put(t, s, k, older)
	put(t, s, k, newer)
	put(t, s, k, walk(dec, 9, 3600, 1))
	old := ticket(s, k)
	for _, ext := range []string{rawExt, gzExt} {
		s.disk = &heldDisk{newTestDisk(t), monthFile(s, k, "2026-11"+ext)}
		if s.Forget("binance") == nil {
			t.Fatal("no error")
		}
		found, _ := s.Read(k, nov, dec+9*3600)
		for _, c := range found.Bars {
			if c.Time >= dec || c.Time < nov+400*3600 && c != newer[(c.Time-nov)/3600] {
				t.Fatalf("%s is held: the bar at %d is shown", ext, c.Time)
			}
		}
		if err := s.Keep(k, Answer{Ticket: old, From: nov, To: dec, Bars: older, Newest: dec}); !errors.Is(err, ErrForgotten) {
			t.Error(err)
		}
		// Held again, for the other file.
		s.disk = newTestDisk(t)
		put(t, s, k, older)
		put(t, s, k, newer)
		put(t, s, k, walk(dec, 9, 3600, 1))
	}
	if err := s.Forget("binance"); err != nil {
		t.Fatal(err)
	}
	if got := files(t, s.dir); !slices.Equal(got, []string{forgetsFile}) {
		t.Errorf("%v are left", got)
	}
	sizeIsRight(t, s)
}

// heldDisk is a disk on which another process has a file open.
type heldDisk struct {
	disk
	held string
}

func (d *heldDisk) rename(from, to string) error {
	if under(d.held, from) || d.held == to {
		return errors.New("in use")
	}
	return d.disk.rename(from, to)
}

func (d *heldDisk) remove(name string) error {
	if name == d.held {
		return errors.New("in use")
	}
	return d.disk.remove(name)
}

func (d *heldDisk) removeAll(name string) error {
	if under(d.held, name) {
		return errors.New("in use")
	}
	return d.disk.removeAll(name)
}

// SetCap changes the size the store is kept to: a size that is none is refused and leaves the cap.
func TestSetCap(t *testing.T) {
	s, err := Open(t.TempDir(), DefaultCap, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.SetCap(5 << 30)
	if got := s.Cap(); got != 5<<30 {
		t.Errorf("the cap is %d", got)
	}
	s.SetCap(0)
	s.SetCap(-3)
	if got := s.Cap(); got != 5<<30 {
		t.Errorf("after a size that is none the cap is %d", got)
	}
}
