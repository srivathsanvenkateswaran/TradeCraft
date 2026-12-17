package barstore

import (
	"errors"
	"io"
	"io/fs"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
)

var (
	btc  = Key{"binance", "BINANCE:BTCUSDT", "1m"}
	live = series.Freshness{Kind: series.Live, Source: "Binance"}
)

// What the store logs is expected here, some of it a thousand times.
func TestMain(m *testing.M) {
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

func at(s string) int64 {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t.Unix()
}

// walk is n bars from a time, step seconds apart, that look like a price. Another seed has other prices.
func walk(from int64, n int, step int64, seed uint64) []series.Candle {
	r := rand.New(rand.NewPCG(seed, uint64(from)))
	out, price := make([]series.Candle, n), 60000.0
	for i := range out {
		open := price
		price += math.Round(r.NormFloat64()*2000) / 100
		out[i] = series.Candle{Time: from + int64(i)*step, Open: open, High: max(open, price) + 1.25, Low: min(open, price) - 2.5,
			Close: price, Volume: math.Round(r.ExpFloat64()*1e6) / 1e5}
	}
	return out
}

// openAt is a store whose clock stands at now, which the test may move.
func openAt(t testing.TB, dir string, capBytes int64, now string) (*Store, *time.Time) {
	t.Helper()
	if capBytes == 0 {
		capBytes = DefaultCap
	}
	s, err := Open(dir, capBytes, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Unix(at(now), 0)
	s.now = func() time.Time { return clock }
	return s, &clock
}

func ticket(s *Store, k Key) Ticket {
	found, _ := s.Read(k, 0, 0)
	return found.Ticket
}

// keep stores bars as all there are from the first to the last, which is closed.
func keep(s *Store, k Key, bars []series.Candle, f series.Freshness) error {
	last := int64(0)
	for i, c := range bars {
		if i == 0 || c.Time > last {
			last = c.Time
		}
	}
	return s.Keep(k, Answer{Ticket: ticket(s, k), NoStart: true, NoEnd: true, Bars: bars, Newest: last + max(seconds[k.Interval], 1), CutNew: true, Fresh: f})
}

func put(t testing.TB, s *Store, k Key, bars []series.Candle) {
	t.Helper()
	if err := keep(s, k, bars, live); err != nil {
		t.Fatal(err)
	}
}

func check(t testing.TB, s *Store, k Key, from, to int64, want []series.Candle, holes ...[2]int64) {
	t.Helper()
	found, err := s.Read(k, from, to)
	if err != nil {
		t.Fatal(err)
	}
	got, gotHoles := found.Bars, found.Holes
	if !slices.Equal(got, want) {
		t.Fatalf("read %d bars, want %d: not the ones written", len(got), len(want))
	}
	if !slices.Equal(gotHoles, holes) {
		t.Fatalf("holes %v, want %v", gotHoles, holes)
	}
}

// files is the names of the files under dir, with slashes.
func files(t testing.TB, dir string) (names []string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			names = append(names, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestWriteThenRead(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache", "bars")
	s, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	from := at("2026-10-30 00:00")
	bars := walk(from, 4*1440, 60, 1) // over a month's end
	end := from + 4*86400
	put(t, s, btc, bars)
	check(t, s, btc, from, end, bars)
	check(t, s, btc, from+600, from+1200, bars[10:20])
	check(t, s, btc, from-60, from+60, bars[:1], [2]int64{from - 60, from})
	check(t, s, btc, math.MinInt64, math.MaxInt64, bars, [2]int64{math.MinInt64, from}, [2]int64{end, math.MaxInt64})
	check(t, s, btc, end, from, nil)
	check(t, s, Key{"binance", "BINANCE:ETHUSDT", "1m"}, from, end, nil, [2]int64{from, end})

	again, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	check(t, again, btc, from, end, bars)
	want := []string{"binance/BINANCE%3ABTCUSDT/1m/2026-10.bin", "binance/BINANCE%3ABTCUSDT/1m/2026-11.bin"}
	if got := files(t, dir); !slices.Equal(got, want) {
		t.Errorf("files %v, want %v", got, want)
	}
	if _, err := s.Read(Key{"binance", "X", "4h"}, 0, 1); err == nil {
		t.Error("a 4h series was read: those are the source's own")
	}
	for _, k := range []Key{{"", "X", "1m"}, {"binance", "", "1m"}, {"binance", "X", "../1m"}, {"binance", "X", "1M"}} {
		if keep(s, k, bars, live) == nil {
			t.Errorf("%v was written", k)
		}
	}
}

func TestNothingIsMadeBeforeAWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bars")
	s, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	check(t, s, btc, 60, 120, nil, [2]int64{60, 120})
	if s.Size() != 0 || beginOf(s, btc) != 0 || s.Evict() != nil || s.Close() != nil {
		t.Error("an empty store isn't empty")
	}
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the folder was made")
	}
	if err := keep(s, btc, walk(at("2026-12-01 00:00"), 1, 60, 1), live); err == nil {
		t.Error("written after Close")
	}
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o600)
	if _, err := Open(file, DefaultCap, func() bool { return true }); err == nil {
		t.Error("a file was opened as a store")
	}
}

func TestAMonthIsCompressedWhenItCloses(t *testing.T) {
	dir := t.TempDir()
	s, clock := openAt(t, dir, 0, "2026-11-30 23:00")
	bars := walk(at("2026-11-30 20:00"), 180, 60, 1)
	put(t, s, btc, bars)
	month := "binance/BINANCE%3ABTCUSDT/1m/2026-11.bin"
	if got := files(t, dir); !slices.Equal(got, []string{month}) {
		t.Fatalf("files %v", got)
	}
	*clock = time.Unix(at("2026-12-01 00:10"), 0)
	more := walk(at("2026-11-30 23:00"), 65, 60, 2)
	put(t, s, btc, more[:60])
	put(t, s, btc, more[60:])
	if got := files(t, dir); !slices.Equal(got, []string{month + ".gz", "binance/BINANCE%3ABTCUSDT/1m/2026-12.bin"}) {
		t.Fatalf("files %v", got)
	}
	check(t, s, btc, bars[0].Time, at("2026-12-01 00:05"), slices.Concat(bars, more))

	// A whole month that is over is compressed at once, and bars that come for it later are kept beside it
	// until Evict.
	feb := walk(at("2026-02-01 00:00"), 28*24, 3600, 1)
	k := Key{"binance", "BINANCE:BTCUSDT", "1h"}
	put(t, s, k, feb)
	newer := walk(feb[5].Time, 3, 3600, 9)
	put(t, s, k, newer)
	want := slices.Clone(feb)
	copy(want[5:], newer)
	check(t, s, k, feb[0].Time, at("2026-03-01 00:00"), want)
	base := filepath.Join(dir, "binance", "BINANCE%3ABTCUSDT", "1h", "2026-02.bin")
	if _, err := os.Stat(base); err != nil {
		t.Fatal(err)
	}
	if err := s.Evict(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(base); err == nil {
		t.Error("the raw file is still there after Evict")
	}
	check(t, s, k, feb[0].Time, at("2026-03-01 00:00"), want)
	sizeIsRight(t, s)
}

func sizeIsRight(t testing.TB, s *Store) {
	t.Helper()
	var n int64
	for _, f := range files(t, s.dir) {
		if strings.HasSuffix(f, beginsFile) || f == forgetsFile {
			continue
		}
		st, err := os.Stat(filepath.Join(s.dir, f))
		if err != nil {
			t.Fatal(err)
		}
		n += onDisk(st.Size())
	}
	if s.Size() != n {
		t.Errorf("Size is %d, the files have %d", s.Size(), n)
	}
}

// The same bars again and again don't make the open month's file grow without end.
func TestRepeatedBarsAreRewritten(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	bars := walk(at("2026-12-01 00:00"), 5000, 60, 1)
	for range 40 {
		put(t, s, btc, bars)
	}
	if max := int64(5 * 5000 * recordLen); s.Size() > max {
		t.Errorf("%d bytes after 40 writes of 5,000 bars, want at most %d", s.Size(), max)
	}
	check(t, s, btc, bars[0].Time, bars[0].Time+5000*60, bars)
	sizeIsRight(t, s)
}

func TestHolesAreReported(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	a, b := walk(at("2026-01-01 00:00"), 31*1440, 60, 1), walk(at("2026-03-01 00:00"), 1440, 60, 1)
	put(t, s, btc, a)
	put(t, s, btc, b)
	hole := [2]int64{at("2026-02-01 00:00"), at("2026-03-01 00:00")}
	check(t, s, btc, a[0].Time, b[0].Time+86400, slices.Concat(a, b), hole)

	// A weekend between two bars of one answer is no hole; between two answers it is, until the source was
	// asked about it.
	k := Key{"tiingo", "US:AAPL", "1D"}
	day := func(d string) series.Candle { return walk(at(d+" 14:30"), 1, 1, 1)[0] }
	week := []series.Candle{day("2026-10-01"), day("2026-10-02"), day("2026-10-05")}
	put(t, s, k, week)
	check(t, s, k, week[0].Time, week[2].Time+1, week)
	put(t, s, k, []series.Candle{day("2026-10-06")}) // the next day: nothing fits between
	// The clocks changed on November 1st: this bar opens 23 hours after the last.
	late := []series.Candle{day("2026-10-30"), walk(at("2026-11-02 15:30"), 1, 1, 1)[0]}
	put(t, s, k, late)
	from, to := day("2026-10-06").Time+22*3600, late[0].Time
	all := slices.Concat(week, []series.Candle{day("2026-10-06")}, late)
	check(t, s, k, week[0].Time, late[1].Time+1, all, [2]int64{from, to})
	if err := s.Keep(k, Answer{Ticket: ticket(s, k), From: from, To: to, Newest: to}); err != nil {
		t.Fatal(err)
	}
	check(t, s, k, week[0].Time, late[1].Time+1, all)
}

func TestADayThatOpensAnHourEarlierIsStillAskedFor(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	k := Key{"yahoo", "US:AAPL", "1D"}
	mon, tue := at("2026-03-09 14:30"), at("2026-03-10 13:30")
	put(t, s, k, walk(mon, 1, 1, 1))
	found, _ := s.Read(k, mon, tue+3600)
	if holes := found.Holes; len(holes) != 1 || holes[0][0] > tue {
		t.Errorf("holes %v don't have the bar at %d", found.Holes, tue)
	}
}

func TestDuplicatesReplace(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	bars, newer := walk(at("2026-12-01 00:00"), 100, 60, 1), walk(at("2026-12-01 00:30"), 100, 60, 2)
	put(t, s, btc, bars)
	put(t, s, btc, newer)
	want := slices.Concat(bars[:30], newer)
	check(t, s, btc, bars[0].Time, newer[99].Time+60, want)

	// Out of order and doubled in one write: sorted, and the later in the list counts.
	mixed := slices.Clone(newer)
	slices.Reverse(mixed)
	fixed := mixed[40]
	fixed.Close++
	mixed = append(mixed, fixed)
	given := slices.Clone(mixed)
	put(t, s, btc, mixed)
	if !slices.Equal(mixed, given) {
		t.Error("Write changed its caller's bars")
	}
	want[30+59] = fixed
	check(t, s, btc, bars[0].Time, newer[99].Time+60, want)
}

func TestBadBarsAreRefused(t *testing.T) {
	dir := t.TempDir()
	s, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	good := walk(at("2026-12-01 00:00"), 3, 60, 1)
	for name, change := range map[string]func(*series.Candle){
		"NaN":             func(c *series.Candle) { c.Close = math.NaN() },
		"infinite":        func(c *series.Candle) { c.Volume = math.Inf(1) },
		"time 0":          func(c *series.Candle) { c.Time = 0 },
		"negative time":   func(c *series.Candle) { c.Time = -60 },
		"milliseconds":    func(c *series.Candle) { c.Time *= 1000 },
		"twenty years on": func(c *series.Candle) { c.Time = at("2046-01-01 00:00") },
	} {
		bars := slices.Clone(good)
		change(&bars[1])
		if err := s.Keep(btc, Answer{Ticket: ticket(s, btc), NoStart: true, NoEnd: true, Bars: bars, Newest: good[2].Time + 60}); !errors.Is(err, ErrBadBar) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got := files(t, dir); got != nil {
		t.Errorf("a refused answer left %v", got)
	}
	// Daily bars are older than 1970, and one is of its first day.
	k := Key{"tiingo", "US:GE", "1D"}
	old := walk(at("1962-01-02 00:00"), 3000, 86400, 1)
	put(t, s, k, old)
	check(t, s, k, old[0].Time, old[len(old)-1].Time+1, old)
}

func TestFreshnessIsKeptPerMonth(t *testing.T) {
	dir := t.TempDir()
	s, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	k := Key{"alpaca", "US:AAPL", "1h"}
	iex := series.Freshness{Kind: series.LivePartial, Venue: "IEX", Source: "Alpaca", Reason: "one venue's trades", Fix: "massive"}
	late := series.Freshness{Kind: series.Delayed, DelayMin: 15}
	nov, dec := at("2026-11-01 00:00"), at("2026-12-01 00:00")
	write := func(from int64, n int, f series.Freshness) {
		t.Helper()
		if err := keep(s, k, walk(from, n, 3600, 1), f); err != nil {
			t.Fatal(err)
		}
	}
	want := func(f series.Freshness, from, to int64) {
		t.Helper()
		again, _ := openAt(t, dir, 0, "2026-12-15 12:00")
		for _, x := range []*Store{s, again} {
			if got := x.Freshness(k, from, to); got != f {
				t.Fatalf("freshness %+v, want %+v", got, f)
			}
		}
	}
	write(nov, 24, iex)
	write(dec, 24, live)
	want(iex, nov, dec)
	want(live, dec, dec+60)
	want(iex, nov, dec+60)
	want(series.Freshness{}, dec+40*86400, dec+50*86400)
	write(dec+86400, 24, late) // some of the month is delayed now, and stays so
	want(late, dec, dec+60)
	write(dec+2*86400, 24, live)
	want(late, dec, dec+60)
	if err := s.Evict(); err != nil { // compresses November
		t.Fatal(err)
	}
	want(iex, nov, dec)
	write(nov, 720, live) // all of November again, from a better plan
	want(live, nov, dec)
	long := live
	long.Reason = strings.Repeat("x", 2*freshMax)
	write(dec+3*86400, 1, long)
	long.Source = long.Reason
	if keep(s, Key{"alpaca", "US:X", "1h"}, walk(dec, 1, 3600, 1), long) == nil {
		t.Error("a freshness too long to keep was taken")
	}
}

// beginOf is s.Begins, and 0 for none.
func beginOf(s *Store, k Key) int64 {
	t, ok := s.Begins(k)
	if !ok {
		return 0
	}
	return t
}

func begins(t testing.TB, s *Store, k Key, begin int64) {
	t.Helper()
	if err := s.SetBegins(k, begin, ticket(s, k)); err != nil {
		t.Fatal(err)
	}
}

func TestBeginsIsKept(t *testing.T) {
	dir := t.TempDir()
	s, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	first := at("2026-11-10 08:00")
	bars := walk(first, 100, 60, 1)
	put(t, s, btc, bars)
	check(t, s, btc, first-600, first+6000, bars, [2]int64{first - 600, first})
	begins(t, s, btc, first)
	s, _ = openAt(t, dir, 0, "2026-12-15 12:00")
	if got := beginOf(s, btc); got != first {
		t.Fatalf("begins %d, want %d", got, first)
	}
	check(t, s, btc, first-600, first+6000, bars)
	check(t, s, btc, first-600, first-60, nil)
	if beginOf(s, Key{"binance", "BINANCE:BTCUSDT", "1h"}) != 0 {
		t.Error("another interval begins too")
	}
	// Older bars after all: the begin was wrong.
	put(t, s, btc, walk(first-120, 1, 60, 1))
	if got := beginOf(s, btc); got != 0 {
		t.Errorf("begins %d after an older bar", got)
	}
	begins(t, s, btc, first-120)
	for _, bad := range []int64{0, math.MaxInt64, at("2027-01-01 00:00")} {
		if s.SetBegins(btc, bad, ticket(s, btc)) == nil {
			t.Errorf("a begin at %d was kept", bad)
		}
	}
	// One that can't be read is none.
	name := filepath.Join(dir, "binance", "BINANCE%3ABTCUSDT", "1m", beginsFile)
	b, _ := os.ReadFile(name)
	b[17]++
	os.WriteFile(name, b, 0o600)
	if got := beginOf(s, btc); got != 0 {
		t.Errorf("a damaged begin reads %d", got)
	}
}

func TestForgetASource(t *testing.T) {
	dir := t.TempDir()
	s, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	bars := walk(at("2026-12-01 00:00"), 10, 60, 1)
	from, to := bars[0].Time, bars[0].Time+600
	keys := []Key{{"tiingo", "US:AAPL", "1m"}, {"tiingo", "US:AAPL", "1h"}, {"tiingo", "US:MSFT", "1m"}, {"binance", "US:AAPL", "1m"},
		{"tiingo-2", "US:AAPL", "1m"}}
	for _, k := range keys {
		step := int64(60)
		if k.Interval == "1h" {
			step = 3600
		}
		put(t, s, k, walk(from, 10, step, 1))
		begins(t, s, k, from)
	}
	gone := func(k Key) {
		t.Helper()
		check(t, s, k, from, to, nil, [2]int64{from, to})
		if beginOf(s, k) != 0 {
			t.Errorf("%v still begins", k)
		}
	}
	// One interval of a symbol: its other intervals stay.
	if err := s.ForgetInterval(keys[1]); err != nil {
		t.Fatal(err)
	}
	gone(keys[1])
	check(t, s, keys[0], from, to, bars)
	sizeIsRight(t, s)
	if err := s.ForgetSymbol("tiingo", "US:AAPL"); err != nil {
		t.Fatal(err)
	}
	gone(keys[0])
	gone(keys[1])
	check(t, s, keys[2], from, to, bars)
	sizeIsRight(t, s)
	if err := s.Forget("tiingo"); err != nil {
		t.Fatal(err)
	}
	gone(keys[2])
	check(t, s, keys[3], from, to, bars)
	check(t, s, keys[4], from, to, bars)
	sizeIsRight(t, s)
	if _, err := os.Stat(filepath.Join(dir, "tiingo")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the source's folder is still there")
	}
	put(t, s, keys[0], bars) // and it can come back
	check(t, s, keys[0], from, to, bars)
	for _, source := range []string{"", ".", "..", "../x", "/", "nobody"} {
		s.Forget(source)
	}
	if s.ForgetSymbol("binance", "") == nil || s.Forget("") == nil {
		t.Error("a forget of nothing in particular was taken")
	}
	check(t, s, keys[3], from, to, bars)
}

func TestModesAreTheOwnersOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such modes")
	}
	dir := filepath.Join(t.TempDir(), "cache", "bars")
	os.MkdirAll(dir, 0o755)
	os.Chmod(dir, 0o755)
	s, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	k := Key{"binance", "BINANCE:BTCUSDT", "1h"}
	put(t, s, k, walk(at("2026-09-20 00:00"), 1800, 3600, 1))
	begins(t, s, k, at("2026-09-20 00:00"))
	if err := s.Forget("nobody"); err != nil {
		t.Fatal(err)
	}
	n := 0
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		st, err := d.Info()
		if err != nil {
			t.Fatal(err)
		}
		want := fs.FileMode(0o600)
		if d.IsDir() {
			want = 0o700
		}
		if n++; st.Mode().Perm() != want {
			t.Errorf("%s has mode %o, want %o", p, st.Mode().Perm(), want)
		}
		return nil
	})
	if n < 8 {
		t.Errorf("only %d files and folders", n)
	}
}

// ---------- names ----------

func TestNamesAreSafeAndApart(t *testing.T) {
	long := strings.Repeat("A", 300)
	symbols := []string{"US:AAPL", "us:aapl", "US:aapl", "US%3AAAPL", "BRK.B", "BRK.B.", "BRK.B ", "BRK.B%2E", ".", "..", "...", "../..", "/", `\`,
		`..\..`, "a/b", "C:", "C:x", "CON", "con", "CON.X", "CON.", "%43ON", "PRN", "AUX", "NUL", "NUL.txt", "COM1", "COM10", "LPT9", "COM", "CONIN$", "\x00", "\xff",
		"\u00e9", "e\u0301", "NIFTY 50", "M&M", "EUR/USD", "*", "?", "~", long, long + "A", strings.ToLower(long), strings.Repeat("A", 100), strings.Repeat("A", 101),
		" ", "-", "_", "1m", "begins", ".trash-1", "A.tmp-1"}
	for _, first := range []byte{'a', 'A'} {
		seen := map[string]string{}
		for _, s := range symbols {
			n := safeName(s, first)
			if !safe(n) {
				t.Errorf("%q gives the name %q", s, n)
			}
			if o, ok := seen[strings.ToLower(n)]; ok {
				t.Errorf("%q and %q both give %q", s, o, n)
			}
			seen[strings.ToLower(n)] = s
		}
	}
	if got := safeName("binance-us", 'a') + " " + safeName("US:BRK.B", 'A'); got != "binance-us US%3ABRK.B" {
		t.Error("names are", got)
	}

	// On the disk this test has, which on a Mac and on Windows takes big and small letters for the same.
	dir := t.TempDir()
	s, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	from := at("2026-12-01 00:00")
	for i, sym := range symbols {
		put(t, s, Key{sym, sym, "1m"}, walk(from, 3, 60, uint64(i)))
	}
	for i, sym := range symbols {
		check(t, s, Key{sym, sym, "1m"}, from, from+180, walk(from, 3, 60, uint64(i)))
	}
	if n := len(files(t, dir)); n != len(symbols) {
		t.Errorf("%d files for %d symbols", n, len(symbols))
	}
}

// safe is whether a name is a plain one on every system.
func safe(n string) bool {
	base, _, _ := strings.Cut(strings.ToUpper(n), ".")
	if n == "" || len(n) > longestName || n[0] == '.' || n[len(n)-1] == '.' || slices.Contains([]string{"CON", "PRN", "AUX", "NUL"}, base) ||
		len(base) == 4 && (base[:3] == "COM" || base[:3] == "LPT") && base[3] >= '0' && base[3] <= '9' {
		return false
	}
	return !strings.ContainsFunc(n, func(r rune) bool {
		return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || strings.ContainsRune("-_.%~", r))
	})
}

func FuzzNames(f *testing.F) {
	f.Add("US:AAPL", "us:aapl")
	f.Add("CON", "%43ON")
	f.Fuzz(func(t *testing.T, a, b string) {
		for _, first := range []byte{'a', 'A'} {
			na, nb := safeName(a, first), safeName(b, first)
			if a != "" && !safe(na) {
				t.Errorf("%q gives %q", a, na)
			}
			if a != b && strings.EqualFold(na, nb) {
				t.Errorf("%q and %q give %q and %q", a, b, na, nb)
			}
		}
	})
}

func TestParts(t *testing.T) {
	for d, names := range map[string][2]string{"1970-01-01": {"1970-01", "1970s"}, "1969-12-31": {"1969-12", "1960s"},
		"2024-02-29": {"2024-02", "2020s"}, "1800-01-01": {"1800-01", "1800s"}, "9999-12-31": {"9999-12", "9990s"}} {
		x := at(d + " 12:00")
		for i, p := range []place{{sec: 60}, {sec: 86400}} {
			m := p.partOf(x)
			if p.name(m) != names[i] || p.start(m) > x || p.start(m+1) <= x || p.partOf(p.start(m)) != m || p.partOf(p.start(m)-1) != m-1 {
				t.Errorf("%s is in %s, from %d to %d", d, p.name(m), p.start(m), p.start(m+1))
			}
			if got, ext, ok := p.parse(p.name(m) + gzExt); got != m || ext != gzExt || !ok {
				t.Errorf("%s reads back as %s %s %v", p.name(m), p.name(got), ext, ok)
			}
			if _, _, ok := (place{sec: 86460 - p.sec}).parse(p.name(m) + rawExt); ok {
				t.Errorf("%s is taken for another interval's", p.name(m))
			}
		}
	}
	for _, n := range []string{"begins", "2026-13.bin", "2026-1.bin", ".bin", "x2026-01.bin", "2025s.bin", "2020.bin", "0s.bin", "-020s.bin"} {
		for _, p := range []place{{sec: 60}, {sec: 86400}} {
			if _, _, ok := p.parse(n); ok {
				t.Errorf("%s is taken for a part", n)
			}
		}
	}
	if !reflect.DeepEqual(join([]span{{5, 6}, {1, 3}, {3, 4}, {2, 3}}), []span{{1, 4}, {5, 6}}) {
		t.Error("join")
	}
}
