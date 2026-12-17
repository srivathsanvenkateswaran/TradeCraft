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
		{"no bars at all", Answer{From: h(0), To: h(48), Newest: h(48)}, 0, 0, "0-48", false},
		{"the last one forms", Answer{From: h(0), NoEnd: true, Bars: bars}, 0, 47, "47-48", false},
		{"a newest from before the last", Answer{From: h(0), To: h(48), Bars: bars, Newest: h(3)}, 0, 47, "47-48", false},
		{"no bars sent for the end", Answer{From: h(0), To: h(48), Bars: bars[:40], Newest: h(48)}, 0, 40, "40-48", false},
		{"not what was asked for", Answer{Bars: bars}, 0, 0, "0-48", true},
		{"no end, and not said", Answer{From: h(0), Bars: bars}, 0, 0, "0-48", true},
		{"no start, and neither said", Answer{Bars: bars, NoStart: true}, 0, 0, "0-48", true},
		{"the last N, no start", Answer{NoStart: true, NoEnd: true, Bars: bars[30:]}, 30, 47, "0-30 47-48", false},
		{"the last N before an end", Answer{NoStart: true, To: h(40), Bars: bars[30:40], Newest: h(48)}, 30, 40, "0-30 40-48", false},
		{"a full page", Answer{From: h(0), To: h(48), Bars: bars[20:], Newest: h(48), CutOld: true}, 20, 48, "0-20", false},
		{"a short page", Answer{From: h(0), To: h(48), Bars: bars[20:], Newest: h(48)}, 20, 48, "", false},
		{"a page from the old end", Answer{From: h(0), To: h(48), Bars: bars[:20], Newest: h(48), CutNew: true}, 0, 20, "20-48", false},
		{"cut, and empty", Answer{From: h(0), To: h(48), Newest: h(48), CutOld: true}, 0, 0, "0-48", false},
		{"cut at the new end, and empty", Answer{From: h(0), To: h(48), Newest: h(48), CutNew: true}, 0, 0, "0-48", false},
		{"more than was asked for", Answer{From: h(10), To: h(20), Bars: bars}, 10, 20, "0-10 20-48", false},
		{"two without a price", Answer{From: h(0), To: h(48), NoPrice: []int64{h(7), h(5)}}, 0, 0, "5-6 7-48", false},
		{"without a price, then with", Answer{From: h(0), To: h(48), Bars: bars, Newest: h(48), NoPrice: []int64{h(7)}}, 0, 48, "", false},
		{"a cut page that starts without a price", Answer{From: h(0), To: h(48), Bars: bars[20:], Newest: h(48), NoPrice: []int64{h(19)}, CutOld: true}, 20, 48, "0-20", false},
		{"one bar, which forms", Answer{From: h(0), To: h(48), Bars: bars[:1]}, 0, 0, "0-48", false},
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
	if err := s.Keep(day, Answer{Ticket: ticket(s, day), From: far[0].Time, NoEnd: true, Bars: far, Newest: far[10].Time}); !errors.Is(err, ErrBadBar) {
		t.Error("a bar of 2046 was taken", err)
	}
	// A clock that is a week behind costs the week, and no more.
	*clock = clock.Add(-7 * 24 * time.Hour)
	if err := s.Keep(hour, Answer{Ticket: ticket(s, hour), NoStart: true, NoEnd: true, Bars: walk(now-86400*10, 24*4, 3600, 1), Newest: now}); err != nil {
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
	put(t, s, day, walk(b, 1, 86400, 9)) // so that a month's end without bars is known for one
	put(t, s, hour, walk(b, 1, 3600, 9))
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
	put(t, s, hour, walk(dec, 10, 3600, 1))
	if err := s.Keep(hour, Answer{Ticket: ticket(s, hour), From: jun, To: jun + 86400}); err != nil {
		t.Fatal(err)
	}
	if s.SetBegins(hour, dec, ticket(s, hour)) == nil {
		t.Error("a begin after a gap was taken")
	}
	put(t, s, hour, walk(jun+86400, 10, 3600, 1))
	begins(t, s, hour, jun+86400) // the empty day before it agrees with it
	check(t, s, hour, jun-86400, jun+86400, nil)
}

// A begin is a bar's time, and the bar is there: said of nothing, it would hide all there is to ask for.
func TestABeginNeedsItsBar(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	dec := at("2026-12-01 00:00")
	if s.SetBegins(hour, dec, ticket(s, hour)) == nil {
		t.Error("a begin was taken with nothing stored")
	}
	put(t, s, hour, walk(dec, 10, 3600, 1))
	for _, x := range []int64{dec - 3600, dec + 1, dec + 3600} {
		if s.SetBegins(hour, x, ticket(s, hour)) == nil {
			t.Errorf("a begin %d s after the first bar was taken", x-dec)
		}
	}
	begins(t, s, hour, dec)
	// January 1st 1970 is a day like others.
	put(t, s, day, walk(0, 10, 86400, 1))
	if _, ok := s.Begins(day); ok {
		t.Error("it begins, and nobody said so")
	}
	begins(t, s, day, 0)
	if x, ok := s.Begins(day); x != 0 || !ok {
		t.Errorf("begins %d, %v", x, ok)
	}
	check(t, s, day, -86400*9, 86400*9, walk(0, 9, 86400, 1))
}

// Every file of a long history is evicted in turn, and the holes that this makes are asked for as they are.
// One of them ends on January 1st 1970, and the next one starts there.
func TestEveryEvictedDecadeIsFilled(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	s.disk = newTestDisk(t)
	from := at("1900-01-01 00:00")
	now := at("2026-12-15 00:00")
	bars := walk(from, int((now-from)/86400), 86400, 1)
	put(t, s, day, bars)
	end := bars[len(bars)-1].Time + 1
	p, _ := day.place()
	for x := p.partOf(now); x >= p.partOf(from); x-- {
		s.writing.Lock()
		err := s.drop(p.dir, x)
		s.writing.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		found, err := s.Read(day, from, end)
		if err != nil || len(found.Holes) != 1 {
			t.Fatalf("%s: holes %v, %v", p.name(x), found.Holes, err)
		}
		h := found.Holes[0]
		if err := s.Keep(day, Answer{Ticket: found.Ticket, From: h[0], To: h[1], Bars: span{h[0], h[1]}.within(bars), Newest: now}); err != nil {
			t.Fatal(err)
		}
		check(t, s, day, from, end, bars)
	}
}

// Pages that overlap by a bar have it twice in a row, and the later one counts.
func TestATimeSentTwice(t *testing.T) {
	from := at("2026-12-01 00:00")
	want := walk(from, 5, 3600, 1)
	older := want[2]
	older.Close++
	for _, i := range []int{0, 1, 2} {
		s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
		put(t, s, hour, slices.Insert(slices.Clone(want), i, older))
		check(t, s, hour, from, from+5*3600, want)
	}
}

// What comes after the last bar that a source sent may be late, also when the question was for all up to now.
// A later bar settles it, sent or stored.
func TestALateSourceLeavesAHole(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	now := at("2026-12-15 12:00")
	from := now - 3600
	bars := walk(from, 45, 60, 1)
	ask := func(a Answer) {
		t.Helper()
		a.Ticket = ticket(s, btc)
		if err := s.Keep(btc, a); err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range []Answer{{From: from, To: now, Newest: now}, {From: from, To: now + 600, Newest: now}, {From: from, NoEnd: true, Newest: now}} {
		a.Bars = bars
		ask(a)
		check(t, s, btc, from, now, bars, [2]int64{now - 900, now})
		ask(Answer{From: now - 900, To: now, Newest: now}) // nothing yet
		check(t, s, btc, from, now, bars, [2]int64{now - 900, now})
	}
	last := walk(now-120, 1, 60, 1)
	put(t, s, btc, last)
	check(t, s, btc, from, now, append(slices.Clone(bars), last...), [2]int64{now - 900, now - 120}, [2]int64{now - 60, now})
	ask(Answer{From: now - 900, To: now - 120})
	check(t, s, btc, from, now, append(slices.Clone(bars), last...), [2]int64{now - 60, now})
}

// A source that fails by sending an empty list costs no stored bar. The holes in what was asked for are
// filled.
func TestAnEmptyAnswerOnlyFillsHoles(t *testing.T) {
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	from := at("2026-11-20 00:00")
	bars := walk(from, 24*20, 3600, 1)
	put(t, s, hour, bars[:100])
	put(t, s, hour, bars[200:400])
	want := slices.Concat(bars[:100], bars[200:400])
	outside := []series.Candle{bars[0], bars[399]}
	for _, a := range []Answer{{}, {Bars: outside}} {
		a.Ticket, a.From, a.To = ticket(s, hour), bars[1].Time, bars[399].Time
		if err := s.Keep(hour, a); err != nil {
			t.Fatal(err)
		}
		check(t, s, hour, from, bars[400].Time, want)
	}
}

// Two processes that write at once lose bars, so one without the lock doesn't write.
func TestWritingNeedsTheLock(t *testing.T) {
	dir := t.TempDir()
	s, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	bars := walk(at("2026-12-01 00:00"), 5, 3600, 1)
	put(t, s, hour, bars)
	begins(t, s, hour, bars[0].Time)
	s.mayWrite = func() bool { return false }
	tk := ticket(s, hour)
	for what, err := range map[string]error{"Keep": keep(s, hour, bars[:2], live), "SetBegins": s.SetBegins(hour, bars[0].Time, tk),
		"ClearBegins": s.ClearBegins("tiingo"), "Forget": s.Forget("tiingo"), "ForgetSymbol": s.ForgetSymbol("tiingo", "US:AAPL"), "Evict": s.Evict(),
		"KeepVisionMonth": s.KeepVisionMonth("X", "1h", time.Unix(at("2026-11-01 00:00"), 0), walk(at("2026-11-01 00:00"), 2, 3600, 1), live, ticket(s, Key{VisionSource, "X", "1h"}))} {
		if !errors.Is(err, ErrNotWriter) {
			t.Errorf("%s: %v", what, err)
		}
	}
	check(t, s, hour, bars[0].Time, bars[4].Time+3600, bars)
	// Lost between two files, it stops there.
	n := 0
	s.mayWrite = func() bool { n++; return n < 3 }
	if err := keep(s, hour, walk(at("2026-09-01 00:00"), 24*80, 3600, 2), live); !errors.Is(err, ErrNotWriter) {
		t.Error(err)
	}
	if err := s.Close(); err != nil {
		t.Error(err)
	}
	yes := func() bool { return true }
	for _, x := range []struct {
		cap int64
		may func() bool
	}{{0, yes}, {-1, yes}, {DefaultCap, nil}} {
		if _, err := Open(dir, x.cap, x.may); err == nil {
			t.Errorf("opened with a cap of %d, and with who may write %v", x.cap, x.may != nil)
		}
	}
}

// The file that says when something was last forgotten is made again when it can't be read, and no ticket from
// before counts. It never has more than one text.
func TestForgetsThatCannotBeRead(t *testing.T) {
	bars := walk(at("2026-12-01 00:00"), 5, 3600, 1)
	for what, spoil := range map[string]func(name string) error{
		"a folder": func(name string) error { return os.MkdirAll(filepath.Join(name, "x"), 0o700) },
		"too long": func(name string) error { return os.WriteFile(name, make([]byte, 1<<20), 0o600) },
		"cut":      func(name string) error { return os.WriteFile(name, []byte("12"), 0o600) },
		"empty":    func(name string) error { return os.WriteFile(name, nil, 0o600) },
	} {
		dir := t.TempDir()
		s, _ := openAt(t, dir, 0, "2026-12-15 12:00")
		put(t, s, hour, bars)
		name := filepath.Join(dir, forgetsFile)
		old := ticket(s, hour)
		if err := spoil(name); err != nil {
			t.Fatal(err)
		}
		other, _ := openAt(t, dir, 0, "2026-12-15 12:00")
		if err := s.Keep(hour, Answer{Ticket: old, NoStart: true, NoEnd: true, Bars: bars}); !errors.Is(err, ErrForgotten) {
			t.Errorf("%s: %v", what, err)
		}
		put(t, s, hour, bars)
		keep(other, hour, bars, live) // finds that something happened, and goes on
		put(t, other, hour, bars)
		check(t, s, hour, bars[0].Time, bars[4].Time+3600, bars)
		for range 20 {
			if err := s.Forget("nobody"); err != nil {
				t.Fatal(err)
			}
		}
		if st, err := os.Lstat(name); err != nil || st.Size() != epochLen {
			t.Errorf("%s: %v, %v", what, st, err)
		}
		if got := files(t, dir); len(got) != 2 {
			t.Errorf("%s: left %v", what, got)
		}
	}
}

// Two processes before the store has a folder: the key is removed while the first bars are on their way.
func TestAForgetBeforeThereIsAFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bars")
	a, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	b, _ := openAt(t, dir, 0, "2026-12-15 12:00")
	asked := ticket(a, hour)
	if err := b.Forget("tiingo"); err != nil {
		t.Fatal(err)
	}
	if err := a.Keep(hour, Answer{Ticket: asked, NoStart: true, NoEnd: true, Bars: walk(at("2026-12-01 00:00"), 5, 3600, 1)}); !errors.Is(err, ErrForgotten) {
		t.Error(err)
	}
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
	if beginOf(s, hour) != 0 || beginOf(s, Key{"tiingo", "US:MSFT", "1D"}) != 0 || beginOf(s, other) != from {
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
		"its source":   func() error { return s.Forget("tiingo") },
		"its symbol":   func() error { return s.ForgetSymbol("tiingo", "US:AAPL") },
		"its interval": func() error { return s.ForgetInterval(hour) },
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
	if s.KeepVisionMonth(k.Symbol, k.Interval, time.Unix(nov, 0), nil, live, ticket(s, k)) == nil {
		t.Error("a month without bars was taken")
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

// Bars behind a link aren't read, however whole their files are.
func TestBarsBehindALinkAreNotRead(t *testing.T) {
	theirs, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	bars := walk(at("2026-12-01 00:00"), 5, 3600, 1)
	put(t, theirs, hour, bars)
	s, _ := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	if err := os.Symlink(filepath.Join(theirs.dir, "tiingo"), filepath.Join(s.dir, "tiingo")); err != nil {
		t.Skip(err) // Windows, for users who may not
	}
	from, to := bars[0].Time, bars[4].Time+3600
	check(t, s, hour, from, to, nil, [2]int64{from, to})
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
	// The latest bar that the source is known to have.
	latest := last
	for t, c := range m.known {
		if c != nil {
			latest = max(latest, t)
		}
	}
	from, to := a.From, a.To
	if a.NoEnd {
		to = now + 10*m.step
	}
	if a.NoStart || a.CutOld {
		from = first
		if !a.NoStart {
			from = max(a.From, first)
		}
	}
	kept := map[int64]*series.Candle{}
	some := false
	for t := from; t < to; t += m.step {
		c := sent[t]
		if t >= max(latest, a.Newest) || t+m.step > now || a.CutNew && t > last || c == nil && (t >= latest || slices.Contains(a.NoPrice, t)) {
			continue
		}
		kept[t] = c
		some = some || c != nil
	}
	for t, c := range kept {
		if m.known[t] != nil && !some && len(a.NoPrice) == 0 {
			continue // an answer with nothing in it takes nothing away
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
				switch r.IntN(12) {
				case 0:
					ans.Bars, ans.NoPrice = nil, nil
				case 1:
					ans.Bars = ans.Bars[:len(ans.Bars)/2] // the rest is late
				}
				if r.IntN(5) == 0 {
					ans.NoStart = true
				}
				if r.IntN(5) == 0 && b > now {
					ans.NoEnd = true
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
				if r.IntN(2) == 0 { // the first bar there is
					for t, c := range m.known {
						if c != nil && (m.known[a] == nil || t < a) {
							a = t
						}
					}
				}
				allowed, gap := true, false
				for t := low - 4000*m.step; t < a; t += m.step {
					c, known := m.known[t]
					gap = gap || known
					allowed = allowed && c == nil && (known || !gap)
				}
				err := s.SetBegins(m.k, a, ticket(s, m.k))
				allowed = allowed && m.known[a] != nil || a == m.begins // which it has already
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
