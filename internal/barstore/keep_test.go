package barstore

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/series"
)

var (
	day  = Key{"yahoo", "US:AAPL", "1D"}
	hour = Key{"tiingo", "US:AAPL", "1h"}
)

// What an answer is kept as: each case says which bars and holes a Read of the two days then has.
func TestAnswers(t *testing.T) {
	from := at("2026-12-01 00:00")
	h := func(n int) int64 { return from + int64(n)*3600 }
	bars := walk(from, 48, 3600, 1)
	for _, x := range []struct {
		what     string
		a        Answer
		i, j     int    // bars[i:j] are stored
		unknown  string // hours that are holes, "a-b" apart by spaces
		wantsErr bool
	}{
		{"all of it", Answer{From: h(0), To: h(48), Bars: bars, Newest: h(48)}, 0, 48, "", false},
		{"no bars at all", Answer{From: h(0), To: h(48), Newest: h(48)}, 0, 0, "", false},
		{"the last one forms", Answer{From: h(0), Bars: bars, Newest: h(47)}, 0, 47, "47-48", false},
		{"no newest", Answer{From: h(0), To: h(48), Bars: bars}, 0, 0, "0-48", true},
		{"the last N, no start", Answer{Bars: bars[30:], Newest: h(47)}, 30, 47, "0-30 47-48", false},
		{"the last N before an end", Answer{To: h(40), Bars: bars[30:40], Newest: h(48)}, 30, 40, "0-30 40-48", false},
		{"a full page", Answer{From: h(0), To: h(48), Bars: bars[20:], Newest: h(48), CutOld: true}, 20, 48, "0-20", false},
		{"a short page", Answer{From: h(0), To: h(48), Bars: bars[20:], Newest: h(48)}, 20, 48, "", false},
		{"a page from the old end", Answer{From: h(0), To: h(48), Bars: bars[:20], Newest: h(48), CutNew: true}, 0, 20, "20-48", false},
		{"cut, and empty", Answer{From: h(0), To: h(48), Newest: h(48), CutOld: true}, 0, 0, "0-48", false},
		{"cut at the new end, and empty", Answer{From: h(0), To: h(48), Newest: h(48), CutNew: true}, 0, 0, "0-48", false},
		{"more than was asked for", Answer{From: h(10), To: h(20), Bars: bars, Newest: h(48)}, 10, 20, "0-10 20-48", false},
		{"two without a price", Answer{From: h(0), To: h(48), Bars: bars[:0], Newest: h(48), NoPrice: []int64{h(7), h(5)}}, 0, 0, "5-6 7-8", false},
		{"without a price, then with", Answer{From: h(0), To: h(48), Bars: bars, Newest: h(48), NoPrice: []int64{h(7)}}, 0, 48, "", false},
		{"a cut page that starts without a price", Answer{From: h(0), To: h(48), Bars: bars[20:], Newest: h(48), NoPrice: []int64{h(19)}, CutOld: true}, 20, 48, "0-20", false},
		{"the newest is the first", Answer{From: h(0), To: h(48), Bars: bars[:1], Newest: h(0)}, 0, 0, "0-48", false},
	} {
		t.Run(x.what, func(t *testing.T) {
			s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
			s.disk = newTestDisk(t)
			x.a.Ticket = ticket(s, hour)
			if err := s.Keep(hour, x.a); (err != nil) != x.wantsErr {
				t.Fatal(err)
			}
			var holes [][2]int64
			for _, f := range strings.Fields(x.unknown) {
				var a, b int
				fmt.Sscanf(f, "%d-%d", &a, &b)
				holes = append(holes, [2]int64{h(a), h(b)})
			}
			check(t, s, hour, h(0), h(48), bars[x.i:x.j], holes...)
		})
	}
}

// A bar that forms by this computer's clock is neither stored nor passed over, whatever the source says. One
// from far ahead is a mistake, and refuses the answer.
func TestNothingIsKnownAheadOfTheClock(t *testing.T) {
	s, clock := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	now := at("2026-12-15 12:00")
	bars := walk(now-300, 10, 60, 1)
	if err := s.Keep(btc, Answer{Ticket: ticket(s, btc), From: now - 300, To: now + 3600, Bars: bars, Newest: now + 240}); err != nil {
		t.Fatal(err)
	}
	found, _ := s.Read(btc, now-300, now+300)
	if !slices.Equal(found.Bars, bars[:5]) || len(found.Holes) != 1 || found.Holes[0][0] > now {
		t.Fatalf("%d bars, holes %v", len(found.Bars), found.Holes)
	}
	// Up to now when the last minute has just ended: there is nothing more to ask for.
	check(t, s, btc, now-300, now, bars[:5])
	far := append(walk(at("2026-12-01 00:00"), 10, 86400, 1), walk(at("2046-01-01 00:00"), 1, 60, 1)...)
	if err := s.Keep(day, Answer{Ticket: ticket(s, day), From: far[0].Time, Bars: far, Newest: far[10].Time}); !errors.Is(err, ErrBadBar) {
		t.Error("a bar of 2046 was taken", err)
	}
	// A clock that is a week behind costs the week, and no more.
	*clock = clock.Add(-7 * 24 * time.Hour)
	if err := s.Keep(hour, Answer{Ticket: ticket(s, hour), Bars: walk(now-86400*10, 24*4, 3600, 1), Newest: now}); err != nil {
		t.Fatal(err)
	}
	*clock = clock.Add(7 * 24 * time.Hour)
	if f, _ := s.Read(hour, now-86400*10, now); len(f.Bars) != 72 || f.Holes == nil {
		t.Errorf("%d bars, holes %v", len(f.Bars), f.Holes)
	}
}

// A later answer is all there is in its span: bars that an earlier one had at other times are gone.
func TestALaterAnswerReplacesItsSpan(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	a, b := at("2026-11-01 00:00"), at("2026-12-01 00:00")
	write := func(k Key, from, to int64, bars []series.Candle) {
		t.Helper()
		if err := s.Keep(k, Answer{Ticket: ticket(s, k), From: from, To: to, Bars: bars, Newest: b}); err != nil {
			t.Fatal(err)
		}
	}
	first, moved := walk(a, 25, 86400, 1), walk(a+3600, 25, 86400, 1)
	write(day, a, b, first)
	write(day, a, b, moved)
	check(t, s, day, a, b, moved)

	// Only inside it, and the same when the files are compressed between and after.
	bars, newer := walk(a, 720, 3600, 1), walk(a+1800, 24, 3600, 2)
	write(hour, a, b, bars)
	write(hour, a+10*3600, a+34*3600, []series.Candle{newer[12]})
	want := slices.Concat(bars[:10], newer[12:13], bars[34:])
	check(t, s, hour, a, b, want)
	if err := s.Evict(); err != nil {
		t.Fatal(err)
	}
	check(t, s, hour, a, b, want)
	write(hour, a+20*3600, a+21*3600, nil)
	check(t, s, hour, a, b, want)
	write(hour, a, a+20*3600, bars[:20])
	check(t, s, hour, a, b, slices.Concat(bars[:20], bars[34:]))
}

// A begin doesn't hide that bars between the ones there are were never asked for.
func TestABeginAfterABarIsRefused(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	jun, dec := at("2026-06-01 00:00"), at("2026-12-01 00:00")
	a, b := walk(jun, 10, 86400, 1), walk(dec, 10, 86400, 1)
	put(t, s, day, a)
	put(t, s, day, b)
	if s.SetBegins(day, dec, ticket(s, day)) == nil {
		t.Error("a begin after stored bars was taken")
	}
	hole := [2]int64{a[9].Time + 22*3600, dec}
	check(t, s, day, jun, dec+86400*9, slices.Concat(a, b[:9]), hole)
	// Nor one after a time that was asked about, and a gap.
	if err := s.Keep(hour, Answer{Ticket: ticket(s, hour), From: jun, To: jun + 86400, Newest: dec}); err != nil {
		t.Fatal(err)
	}
	if s.SetBegins(hour, dec, ticket(s, hour)) == nil {
		t.Error("a begin after a gap was taken")
	}
	begins(t, s, hour, jun+86400) // the empty day before it agrees with it
	check(t, s, hour, jun-86400, jun+86400, nil)
	check(t, s, hour, jun, jun+2*86400, nil, [2]int64{jun + 86400, jun + 2*86400})
}

// Should a begin after stored bars be in the folder all the same, it hides no hole.
func TestAWrongBeginHidesNothing(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	from := at("2026-12-01 00:00")
	a, b := walk(from, 2, 3600, 1), walk(from+36000, 2, 3600, 1)
	put(t, s, hour, a)
	put(t, s, hour, b)
	p, _ := hour.place()
	if err := s.setBegins(p, b[0].Time); err != nil {
		t.Fatal(err)
	}
	check(t, s, hour, from, from+12*3600, slices.Concat(a, b), [2]int64{from + 7200, from + 36000})
}

// A bar that follows one without a price sooner than an interval is kept, as an exchange that opened late has
// them. The time between isn't asked for again.
func TestABarSoonAfterOneWithoutAPrice(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	from := at("2026-12-01 00:00")
	bars := walk(from+5400, 3, 3600, 1)
	if err := s.Keep(hour, Answer{Ticket: ticket(s, hour), From: from, To: from + 16200, Bars: bars, Newest: from + 16200, NoPrice: []int64{from + 3600}}); err != nil {
		t.Fatal(err)
	}
	check(t, s, hour, from, from+16200, bars)
}

// A plan that reaches further back may have older bars.
func TestBeginsCanBeCleared(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	from := at("2026-12-01 00:00")
	other := Key{"tiingo-2", "US:AAPL", "1h"}
	for _, k := range []Key{hour, {"tiingo", "US:MSFT", "1D"}, other} {
		put(t, s, k, walk(from, 3, seconds[k.Interval], 1))
		begins(t, s, k, from)
	}
	old := ticket(s, hour)
	if err := s.ClearBegins("tiingo"); err != nil {
		t.Fatal(err)
	}
	if s.Begins(hour) != 0 || s.Begins(Key{"tiingo", "US:MSFT", "1D"}) != 0 || s.Begins(other) != from {
		t.Error("the wrong begins are left")
	}
	check(t, s, hour, from-3600, from+3*3600, walk(from, 3, 3600, 1), [2]int64{from - 3600, from})
	if err := s.SetBegins(hour, from, old); !errors.Is(err, ErrForgotten) {
		t.Error("the old plan's begin came back:", err)
	}
	if s.ClearBegins("") == nil || s.ClearBegins("nobody") != nil {
		t.Error("clearing nothing")
	}
}

// Bars that were on their way when their source or symbol was forgotten don't come back.
func TestAnAnswerFromBeforeAForgetIsRefused(t *testing.T) {
	dir := t.TempDir()
	s, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	bars := walk(at("2026-12-01 00:00"), 10, 3600, 1)
	from, to := bars[0].Time, bars[0].Time+36000
	msft, other := Key{"tiingo", "US:MSFT", "1h"}, Key{"binance", "US:AAPL", "1h"}
	put(t, s, other, bars)
	answer := func(t Ticket) Answer { return Answer{Ticket: t, From: from, To: to, Bars: bars, Newest: to} }
	for what, forget := range map[string]func() error{
		"its source": func() error { return s.Forget("tiingo") },
		"its symbol": func() error { return s.ForgetSymbol("tiingo", "US:AAPL") },
		"by another process": func() error {
			o, _ := openAt(t, dir, 0, "2026-12-15 12:00")
			return o.Forget("tiingo")
		},
	} {
		asked, askedMsft, askedOther := ticket(s, hour), ticket(s, msft), ticket(s, other)
		if err := forget(); err != nil { // there were no bars yet
			t.Fatal(err)
		}
		if err := s.Keep(hour, answer(asked)); !errors.Is(err, ErrForgotten) {
			t.Fatalf("forgotten: %s: %v", what, err)
		}
		check(t, s, hour, from, to, nil, [2]int64{from, to})
		if what == "its symbol" {
			if err := errors.Join(s.Keep(msft, answer(askedMsft)), s.Keep(other, answer(askedOther))); err != nil {
				t.Errorf("another's answer was refused: %v", err)
			}
		}
		// Asked again, they are kept.
		if err := s.Keep(hour, answer(ticket(s, hour))); err != nil {
			t.Fatal(err)
		}
		check(t, s, hour, from, to, bars)
		if err := s.Forget("tiingo"); err != nil {
			t.Fatal(err)
		}
	}
	// It can't be left out, nor be another's.
	for _, x := range []Ticket{{}, ticket(s, msft), ticket(s, other)} {
		if err := s.Keep(hour, answer(x)); err == nil || errors.Is(err, ErrForgotten) {
			t.Errorf("taken with the ticket %v: %v", x, err)
		}
		if s.SetBegins(hour, from, x) == nil {
			t.Errorf("a begin was taken with the ticket %v", x)
		}
	}
}

func TestVisionMonthsAreWhole(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	nov, dec := at("2026-11-01 00:00"), at("2026-12-01 00:00")
	k := Key{VisionSource, "BINANCE:X", "1h"}
	if s.KeepVisionMonth(k.Symbol, k.Interval, time.Unix(dec, 0), walk(dec, 5, 3600, 1), live, ticket(s, k)) == nil {
		t.Error("a month that isn't over was taken")
	}
	if s.KeepVisionMonth(k.Symbol, k.Interval, time.Unix(nov, 0), walk(dec-3600, 2, 3600, 1), live, ticket(s, k)) == nil {
		t.Error("another month's bar was taken")
	}
	if err := s.KeepVisionMonth(k.Symbol, k.Interval, time.Unix(nov+86400*9, 0), walk(nov+7200, 5, 3600, 1), live, ticket(s, k)); err != nil {
		t.Fatal(err)
	}
	check(t, s, k, nov, dec, walk(nov+7200, 5, 3600, 1))
}

// Nothing between two days that were written one by one can be a bar, wherever a read starts or ends.
func TestAReadBetweenTwoDays(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	a := at("2019-12-30 05:00") // over the end of a file too
	for i := range int64(4) {
		put(t, s, day, walk(a+i*86400, 1, 1, uint64(i)))
	}
	for h := range int64(96) {
		for _, r := range [][2]int64{{a + h*3600, a + 3*86400 + 1}, {a, a + h*3600 + 1}} {
			if r[1] > a+3*86400+79200 {
				continue
			}
			if f, _ := s.Read(day, r[0], r[1]); f.Holes != nil && r[0] < r[1] {
				t.Fatalf("from %d to %d: holes %v", r[0]-a, r[1]-a, f.Holes)
			}
		}
	}
}

// A live symbol's file of minute by minute blocks doesn't stay three times its bars' size until the month ends.
func TestTinyBlocksAreRewritten(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	d := newTestDisk(t)
	s.disk = d
	bars := walk(at("2026-12-01 00:00"), 9000, 60, 1)
	for i := 1; i < len(bars); i++ {
		put(t, s, btc, bars[i-1:i+1])
	}
	if s.Size() > 9000*recordLen*3/2 {
		t.Errorf("%d bytes for %d of bars", s.Size(), 9000*recordLen)
	}
	check(t, s, btc, bars[0].Time, bars[0].Time+9000*60, bars)
	sizeIsRight(t, s)
}

func TestDaysAreInAFileADecade(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	bars := walk(at("1996-12-15 00:00"), 30*365, 86400, 1)
	put(t, s, day, bars)
	want := []string{"yahoo/US%3AAAPL/1D/1990s.bin", "yahoo/US%3AAAPL/1D/2000s.bin.gz", "yahoo/US%3AAAPL/1D/2010s.bin.gz", "yahoo/US%3AAAPL/1D/2020s.bin"}
	if got := files(t, s.dir); !slices.Equal(got, want) {
		t.Errorf("files %v", got)
	}
	check(t, s, day, bars[0].Time, bars[len(bars)-1].Time+1, bars)
	sizeIsRight(t, s)
}

// Size is asked for while Evict makes the index again.
func TestSizeWhileEvicting(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	put(t, s, btc, walk(at("2026-12-01 00:00"), 5, 60, 1))
	want := s.Size()
	s.disk = newTestDisk(t)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			for range 1000 {
				s.Evict()
			}
		})
	}
	for range 4 {
		wg.Go(func() {
			for range 50000 {
				if n := s.Size(); n != want {
					t.Errorf("Size is %d", n)
					return
				}
			}
		})
	}
	wg.Wait()
}

// Links in the store's folder lead to what isn't the store's: it neither reads, writes nor deletes there. And
// files in it that it didn't make stay.
func TestLinksAreNotFollowed(t *testing.T) {
	for _, level := range []string{"tiingo", "tiingo/US%3AAAPL", "tiingo/US%3AAAPL/1h"} {
		out := t.TempDir()
		s, _ := openAt(t, t.TempDir(), 1, "2026-12-15 12:00")
		in := filepath.Join(out, filepath.FromSlash(strings.TrimPrefix("tiingo/US%3AAAPL/1h", level)))
		theirs := []string{filepath.Join(in, "notes.tmp-1"), filepath.Join(in, "my.tmp-folder", "x"), filepath.Join(in, "2020-01.bin"),
			filepath.Join(in, "2020-02.bin.tmp-1-1"), filepath.Join(in, "begins")}
		link := filepath.Join(s.dir, filepath.FromSlash(level))
		for _, f := range append(theirs, link) {
			if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
				t.Fatal(err)
			}
			if f != link {
				os.WriteFile(f, []byte("theirs"), 0o600)
			}
		}
		if err := os.Symlink(out, link); err != nil {
			t.Skip(err) // Windows, for users who may not
		}
		bars := walk(at("2026-11-01 00:00"), 800, 3600, 1)
		put(t, s, btc, walk(bars[0].Time, 5, 60, 1))
		if keep(s, hour, bars, live) == nil {
			t.Errorf("%s: written through a link", level)
		}
		s.Read(hour, 0, bars[0].Time)
		s.SetBegins(hour, bars[0].Time, ticket(s, hour))
		s.ClearBegins("tiingo")
		s.Evict()
		s.ForgetSymbol("tiingo", "US:AAPL")
		s.Forget("tiingo")
		for _, f := range theirs {
			if b, _ := os.ReadFile(f); string(b) != "theirs" {
				t.Errorf("%s: %s is gone or changed", level, f)
			}
		}
	}
}

func TestOnlyItsOwnLeftoversAreDeleted(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	put(t, s, hour, walk(at("2026-12-01 00:00"), 5, 3600, 1))
	dir := filepath.Dir(monthFile(s, hour, "x"))
	theirs := []string{filepath.Join(dir, "notes.tmp-1"), filepath.Join(dir, "notes.tmp-1-1"), filepath.Join(dir, "my.tmp-1-1", "x"),
		filepath.Join(dir, "2026-01.bin.tmp-mine"), filepath.Join(s.dir, ".trash-mine", "x"), filepath.Join(s.dir, "notes"),
		filepath.Join(dir, "2026-01.txt"), filepath.Join(dir, "2026-01.bin.backup")}
	ours := []string{filepath.Join(dir, "2026-01.bin.tmp-12-3"), filepath.Join(dir, "2026-01.bin.gz.tmp-12-3"), filepath.Join(dir, "begins.tmp-1-1"),
		filepath.Join(s.dir, ".forgets.tmp-1-1"), filepath.Join(s.dir, ".trash-12-3", "y", "x")}
	for _, f := range slices.Concat(theirs, ours) {
		os.MkdirAll(filepath.Dir(f), 0o700)
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Evict(); err != nil {
		t.Fatal(err)
	}
	for _, f := range theirs {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("%s was deleted", f)
		}
	}
	for _, f := range ours {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s is left", f)
		}
	}
}

// ---------- the model ----------

// slots is what is known of a series whose bars can only open on whole steps: for each step nothing (it isn't
// in the map), that there is no bar, or the bar.
type slots map[int64]*series.Candle

// model is the store's promise in the plainest way it can be said.
type model struct {
	k      Key
	step   int64
	known  slots
	begins int64
}

// keep is what Keep should make of an answer.
func (m *model) keep(a Answer, now int64) {
	sent := map[int64]*series.Candle{}
	first, last := int64(1<<62), int64(-1<<62)
	for _, t := range a.NoPrice {
		first, last = min(first, t), max(last, t)
	}
	for _, c := range a.Bars {
		sent[c.Time] = &c
		first, last = min(first, c.Time), max(last, c.Time)
	}
	to := a.To
	if to == 0 {
		to = now + 10*m.step
	}
	from := a.From
	if from == 0 || a.CutOld {
		from = max(from, first)
	}
	for t := from; t < to; t += m.step {
		c := sent[t]
		if t >= a.Newest || t+m.step > now || a.CutNew && t > last || c == nil && slices.Contains(a.NoPrice, t) {
			continue
		}
		m.known[t] = c
		if c != nil && t < m.begins {
			m.begins = 0
		}
	}
}

// slots is what the store says of [from, to).
func (m *model) read(s *Store, from, to int64) (slots, error) {
	f, err := s.Read(m.k, from, to)
	if err != nil {
		return nil, err
	}
	got := slots{}
	for t := from; t < to; t += m.step {
		got[t] = nil
	}
	for _, h := range f.Holes {
		if h[0] < from || h[1] > to || h[0] >= h[1] {
			return nil, fmt.Errorf("the hole %v isn't in what was read", h)
		}
		for t := from + (h[0]-from+m.step-1)/m.step*m.step; t < h[1]; t += m.step {
			delete(got, t)
		}
	}
	for i, c := range f.Bars {
		if was, ok := got[c.Time]; !ok || was != nil || i > 0 && f.Bars[i-1].Time >= c.Time {
			return nil, fmt.Errorf("the bar at %d is out of order, outside or in a hole", c.Time)
		}
		got[c.Time] = &c
	}
	return got, nil
}

func same(a, b *series.Candle) bool { return a == b || a != nil && b != nil && *a == *b }

// check compares a read with the model. With lost, what the model knows may be unknown.
func (m *model) check(s *Store, from, to int64, lost bool) error {
	got, err := m.read(s, from, to)
	if err != nil {
		return err
	}
	for t := from; t < to; t += m.step {
		want, known := m.known[t]
		c, ok := got[t]
		switch {
		case !known && t < m.begins:
			known, want = true, nil
		case known && !ok && lost:
			delete(m.known, t)
			continue
		}
		if known != ok || !same(want, c) {
			return fmt.Errorf("%v at %s: known %v %v, want %v %v", m.k, time.Unix(t, 0).UTC(), ok, c, known, want)
		}
	}
	return nil
}

// Random answers, corrections, begins, evictions, forgets, late answers and restarts, with a clock that moves
// on, against the model.
func TestRandomAnswers(t *testing.T) {
	runs := 60
	if testing.Short() {
		runs = 10
	}
	for seed := range runs {
		r := rand.New(rand.NewPCG(uint64(seed), 4))
		dir := t.TempDir()
		s, clock := openAt(t, dir, 0, "2020-01-20 12:00")
		s.disk = newTestDisk(t)
		var ms []*model
		for _, k := range []Key{hour, day, {"tiingo", "US:MSFT", "1h"}} {
			ms = append(ms, &model{k: k, step: seconds[k.Interval], known: slots{}})
		}
		type late struct {
			m *model
			a Answer
		}
		var waiting []late // answers on their way
		var log []string
		fail := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatalf("seed %d, %v\nafter %s", seed, err, strings.Join(log[max(0, len(log)-12):], "\n"))
			}
		}
		for range 60 {
			m := ms[r.IntN(len(ms))]
			now := clock.Unix()
			low := now/m.step*m.step - 2000*m.step // some months of hours, and over a decade's end for days
			a := low + r.Int64N(2000)*m.step
			b := min(a+(1+r.Int64N(400))*m.step, now/m.step*m.step+3*m.step)
			log = append(log, fmt.Sprintf("%v from %d to %d at %d", m.k, a, b, now))
			op := r.IntN(20)
			switch {
			case op < 12: // an answer, some of it kept later
				ans := Answer{Ticket: ticket(s, m.k), From: a, To: b, CutOld: r.IntN(3) == 0, CutNew: r.IntN(4) == 0,
					Newest: []int64{now / m.step * m.step, b, b - 2*m.step, now + 5*m.step}[r.IntN(4)]}
				for t := a; t < b; t += m.step {
					switch x := r.IntN(12); {
					case x < 9:
						ans.Bars = append(ans.Bars, walk(t, 1, 1, r.Uint64())[0])
					case x < 10:
						ans.NoPrice = append(ans.NoPrice, t)
					}
				}
				if n := len(ans.Bars); r.IntN(2) == 0 && ans.CutOld {
					ans.Bars = ans.Bars[n/2:]
				}
				if r.IntN(5) == 0 {
					ans.From = 0
				}
				if r.IntN(5) == 0 && b > now {
					ans.To = 0
				}
				r.Shuffle(len(ans.Bars), func(i, j int) { ans.Bars[i], ans.Bars[j] = ans.Bars[j], ans.Bars[i] })
				log = append(log, fmt.Sprintf("  answer of %d bars, %d without a price, newest %d, cut %v %v", len(ans.Bars), len(ans.NoPrice), ans.Newest, ans.CutOld, ans.CutNew))
				if r.IntN(8) == 0 {
					waiting = append(waiting, late{m, ans})
					continue
				}
				fail(s.Keep(m.k, ans))
				m.keep(ans, now)
			case op < 13 && len(waiting) > 0:
				x := waiting[0]
				waiting = waiting[1:]
				fail(s.Keep(x.m.k, x.a))
				x.m.keep(x.a, now)
			case op < 15:
				allowed, gap := true, false
				for t := low - 4000*m.step; t < a; t += m.step {
					c, known := m.known[t]
					gap = gap || known
					allowed = allowed && c == nil && (known || !gap)
				}
				err := s.SetBegins(m.k, a, ticket(s, m.k))
				if (err == nil) != allowed {
					fail(fmt.Errorf("a begin at %d: %v, want it taken: %v", a, err, allowed))
				}
				if allowed {
					m.begins = a
				}
			case op < 16:
				s.cap = max(s.Size()*int64(50+r.IntN(60))/100, 1)
				fail(s.Evict())
				for _, m := range ms {
					fail(m.check(s, m.low(clock.Unix()), clock.Unix()/m.step*m.step, true))
					// Under a begin a read doesn't tell what was evicted.
					p, _ := m.k.place()
					left, _ := s.load(p, math.MinInt64, math.MaxInt64, everything)
					maps.DeleteFunc(m.known, func(t int64, _ *series.Candle) bool {
						return !slices.ContainsFunc(left, func(d stored) bool {
							return slices.ContainsFunc(d.spans, func(x span) bool { return x.from <= t && t < x.to })
						})
					})
				}
				s.cap = DefaultCap
			case op < 17:
				one := r.IntN(2) == 0
				if one {
					fail(s.ForgetSymbol(m.k.Source, m.k.Symbol))
				} else {
					fail(s.Forget(m.k.Source))
				}
				for _, o := range ms {
					if o.k.Source == m.k.Source && (!one || o.k.Symbol == m.k.Symbol) {
						o.known, o.begins = slots{}, 0
						for _, x := range waiting {
							if x.m == o && !errors.Is(s.Keep(o.k, x.a), ErrForgotten) {
								fail(errors.New("a late answer wasn't refused"))
							}
						}
						waiting = slices.DeleteFunc(waiting, func(x late) bool { return x.m == o })
					}
				}
			case op < 18:
				fail(s.Close())
				waiting = nil
				old := *clock
				s, clock = openAt(t, dir, 0, "2020-01-20 12:00")
				*clock = old
				s.disk = newTestDisk(t)
			default:
				*clock = clock.Add(time.Duration(r.IntN(10*24*3600)) * time.Second)
			}
			fail(m.check(s, a, max(a, b), false))
		}
		for _, m := range ms {
			fail(m.check(s, m.low(clock.Unix()), clock.Unix()/m.step*m.step+5*m.step, false))
		}
		sizeIsRight(t, s)
	}
}

func (m *model) low(now int64) int64 { return now/m.step*m.step - 2600*m.step }
