package barstore

import (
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
	s.cap = s.Size()/4 + 100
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
		got, _, _ := s.Read(keys[0], bars[0].Time, bars[0].Time+720*3600)
		done <- got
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
		if s.Size() > s.cap+month {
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
