package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

// Every key that stage 4 types comes out of Parse and Marshal as it went in, with the keys of no field
// kept at each new level: the settings' sections, the settings and the state.
func TestStage4KeysRoundTrip(t *testing.T) {
	in := read(t, "stage4.json")
	roundTrip(t, "stage4.json", in)
	s := parse(t, string(in))
	set := s.Settings
	if set == nil || set.Trading == nil || set.Alerts == nil || set.Events == nil {
		t.Fatalf("the settings' sections aren't read: %+v", set)
	}
	for what, extra := range map[string]map[string]json.RawMessage{
		"the state": s.Extra, "the settings": set.Extra,
		"trading": set.Trading.Extra, "alerts": set.Alerts.Extra, "events": set.Events.Extra,
	} {
		if len(extra) != 1 || extra["x-unknown"] == nil {
			t.Errorf("%s keeps %v; want x-unknown alone", what, extra)
		}
	}
	tr, al, ev := set.Trading, set.Alerts, set.Events
	if tr.BuySell == nil || !*tr.BuySell || tr.ExecSound == nil || *tr.ExecSound != "Chime" || tr.PnLBrackets == nil ||
		*tr.PnLBrackets != "percent" || tr.Align == nil || *tr.Align != "right" || tr.InSnapshots == nil || *tr.InSnapshots {
		t.Errorf("trading: %+v", tr)
	}
	if al.Volume == nil || *al.Volume != 75 || al.LineColor == nil || *al.LineColor != "#ff9800" || al.HideToasts == nil || !*al.HideToasts {
		t.Errorf("alerts: %+v", al)
	}
	if ev.BreaksColor == nil || *ev.BreaksColor != "#4caf50" || ev.Splits == nil || !*ev.Splits || ev.News == nil || *ev.News {
		t.Errorf("events: %+v", ev)
	}
	if set.ExtendedHours == nil || !*set.ExtendedHours || set.Adjust == nil || *set.Adjust || set.BarStoreGB == nil || *set.BarStoreGB != 2.5 {
		t.Errorf("settings: %+v", set)
	}
	if got := s.WatchlistFlags["green"]; len(got) != 2 || got[1] != "BINANCE:BTCUSDT" {
		t.Errorf("the green flags are %v", got)
	}
	if f, ok := s.WatchlistFlags["orange"]; !ok || f == nil {
		t.Error("an empty colour isn't kept as an empty list")
	}
	if len(s.WatchlistFlags) != 8 || s.WatchlistFlags["x-unknown-colour"] == nil {
		t.Errorf("the flags are %v", s.WatchlistFlags)
	}
	if len(s.Screens) != 2 || !strings.Contains(string(s.Screens["s1"]), `"x-unknown"`) {
		t.Errorf("the screens are %v", s.Screens)
	}

	// Through the Store too, and in a clone.
	dir := t.TempDir()
	write(t, dir, string(in))
	st := open(t, dir)
	st.Update("desktop", func(s *State) { s.Layout = ptr("2") })
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(string(in), `"layout": "1"`, `"layout": "2"`, 1)
	is(t, st, dir, want)
	isJSON(t, "the clone", marshal(t, s.Clone()), string(in))
}

func TestStage4AbsentStaysAbsent(t *testing.T) {
	for _, in := range []string{
		`{}`,
		`{"settings":{}}`,
		`{"settings":{"trading":{},"alerts":{},"events":{}}}`,
		`{"settings":{"trading":{"buySell":false}},"watchlistFlags":{},"screens":{}}`,
		`{"settings":{"alerts":{"volume":0},"barStoreGB":0,"extendedHours":false}}`,
	} {
		isJSON(t, in, marshalCompact(t, parse(t, in)), in)
	}
	s := parse(t, `{"settings":{}}`)
	if s.WatchlistFlags != nil || s.Screens != nil || s.Settings.Trading != nil || s.Settings.Alerts != nil ||
		s.Settings.Events != nil || s.Settings.ExtendedHours != nil || s.Settings.Adjust != nil || s.Settings.BarStoreGB != nil {
		t.Errorf("an absent key has a value: %+v %+v", s, s.Settings)
	}
	if p, err := PaperOf(s); p != nil || err != nil {
		t.Errorf("PaperOf without a paper: %v, %v", p, err)
	}
	if p, err := PaperOf(parse(t, `{"paper":null}`)); p != nil || err != nil {
		t.Errorf("PaperOf with a null paper: %v, %v", p, err)
	}
	// Values of another type stay as they are, beside the ones that fit.
	odd := `{"settings":{"trading":{"buySell":"yes","oneClick":true},"alerts":7,"barStoreGB":"2"},"watchlistFlags":{"red":[1]},"screens":[]}`
	s = parse(t, odd)
	isJSON(t, odd, marshalCompact(t, s), odd)
	if s.WatchlistFlags != nil || s.Screens != nil || s.Settings.Alerts != nil || s.Settings.Trading.BuySell != nil ||
		s.Settings.Trading.OneClick == nil {
		t.Errorf("values of another type: %+v %+v", s, s.Settings.Trading)
	}
}

func TestPaperOf(t *testing.T) {
	s := parse(t, string(read(t, "stage4.json")))
	a, err := PaperOf(s)
	if err != nil || a == nil {
		t.Fatalf("%v, %v", a, err)
	}
	if p := a.Positions["NASDAQ:AAPL"]; a.Balance != 98000.5+p.Qty*p.Avg || a.Positions["NASDAQ:AAPL"].Qty != 10 || a.Extra["x-unknown"] == nil {
		t.Errorf("%+v", a)
	}
	if _, err := PaperOf(parse(t, `{"paper":{"cash":"x"}}`)); err == nil {
		t.Error("an account that can't be read: no error")
	}
}

// paperState is a state with an account, and the account's text.
const paperState = `{"layout":"1","paper":{"initial":100000,"cash":100000,"feePct":0,"positions":{},"orders":[],"history":[]}}`

func TestAPaperWriteFromAnotherOriginIsRefused(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	write(t, dir, paperState)
	st := open(t, dir)
	var got []Change
	st.Subscribe(func(c Change) { got = append(got, c) })
	other := json.RawMessage(`{"initial":100000,"cash":1,"feePct":0,"positions":{},"orders":[],"history":[]}`)

	// A patch is refused whole, with an error that says why.
	for _, p := range []patch{
		{"paper": other},
		{"paper": other, "layout": json.RawMessage(`"2"`)},
		{"paper": json.RawMessage(`null`)},
	} {
		if err := st.Patch("http", p); !errors.Is(err, ErrPaperNotOurs) {
			t.Errorf("%s: %v", p["paper"], err)
		}
	}
	is(t, st, dir, paperState)

	// An Update has the rest of its change, and the account it found.
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	st.Update("desktop", func(s *State) {
		s.Paper = other
		s.Layout = ptr("3")
	})
	st.Update("desktop", func(s *State) { s.Paper = nil })
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	is(t, st, dir, strings.Replace(paperState, `"layout":"1"`, `"layout":"3"`, 1))
	if !strings.Contains(logged.String(), "paper") {
		t.Errorf("nothing is logged: %q", logged.String())
	}
	if len(got) != 1 || strings.Join(got[0].Keys, ",") != "layout" {
		t.Errorf("the changes told are %+v", got)
	}

	// On a state without an account too.
	dir = t.TempDir()
	write(t, dir, `{"layout":"1"}`)
	st = open(t, dir)
	if err := st.Patch("http", patch{"paper": other}); !errors.Is(err, ErrPaperNotOurs) {
		t.Errorf("a first account from http: %v", err)
	}
	st.Update("desktop", func(s *State) { s.Paper = other })
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	is(t, st, dir, `{"layout":"1"}`)

	// The paper engine is the writer.
	if err := st.Patch(PaperOrigin, patch{"paper": other}); err != nil {
		t.Fatal(err)
	}
	is(t, st, dir, `{"layout":"1","paper":`+string(other)+`}`)
}

func TestAnUnchangedPaperFromTheDesktopPasses(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	write(t, dir, paperState)
	st := open(t, dir)
	// The same account, spaced and ordered otherwise, beside a change.
	same := json.RawMessage(`{ "cash": 100000, "initial": 100000, "feePct": 0, "positions": {}, "orders": [], "history": [] }`)
	if err := st.Patch("desktop", patch{"paper": same, "layout": json.RawMessage(`"2"`)}); err != nil {
		t.Fatal(err)
	}
	is(t, st, dir, strings.Replace(paperState, `"layout":"1"`, `"layout":"2"`, 1))
	st.Update("desktop", func(s *State) {
		s.Paper = bytes.Clone(s.Paper)
		s.Layout = ptr("3")
	})
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	is(t, st, dir, strings.Replace(paperState, `"layout":"1"`, `"layout":"3"`, 1))
	// And no account where there was none.
	dir = t.TempDir()
	write(t, dir, `{"paper":null}`)
	st = open(t, dir)
	if err := st.Patch("http", patch{"paper": json.RawMessage(`null`), "layout": json.RawMessage(`"1"`)}); err != nil {
		t.Fatal(err)
	}
	is(t, st, dir, `{"paper":null,"layout":"1"}`)
}

// The flags and the screens are maps, written sorted, by a Patch as well. Ones that came in another order,
// from a page, are no change to tell when an Update leaves them as they are.
func TestMapsInAnotherOrderAreNoChange(t *testing.T) {
	delay(t, time.Hour)
	dir := t.TempDir()
	st := open(t, dir)
	mustPatch(t, st, `{"watchlistFlags":{"red":["A"],"blue":["B"]},"screens":{"z":{"n":1},"a":{"n":2}}}`)
	var got []Change
	st.Subscribe(func(c Change) { got = append(got, c) })
	st.Update("desktop", func(s *State) { s.Layout = ptr("1") })
	if len(got) != 1 || strings.Join(got[0].Keys, ",") != "layout" {
		t.Errorf("the changes told are %+v", got)
	}
	if raw := string(st.Get("watchlistFlags")); raw != `{"blue":["B"],"red":["A"]}` {
		t.Errorf("the flags are %s", raw)
	}
}

// The bar store's size is settings.barStoreGB in bytes: the default without it, and for a size that is
// none (zero, negative, not a number).
func TestBarStoreBytes(t *testing.T) {
	const def = 2 << 30
	gb := func(v float64) *State { return &State{Settings: &Settings{BarStoreGB: &v}} }
	for _, c := range []struct {
		st   *State
		want int64
	}{
		{&State{}, def}, {&State{Settings: &Settings{}}, def}, {gb(5), 5 << 30}, {gb(0.5), 1 << 29},
		{gb(0), def}, {gb(-1), def}, {gb(math.NaN()), def}, {gb(math.Inf(1)), def},
		// A size under the floor is the floor: a paired browser's 1e-9 would empty the store at its next write.
		{gb(1e-9), MinBarStoreBytes}, {gb(0.05), MinBarStoreBytes}, {gb(0.1), MinBarStoreBytes},
	} {
		if got := BarStoreBytes(c.st, def); got != c.want {
			t.Errorf("BarStoreBytes(%+v) = %d, want %d", c.st.Settings, got, c.want)
		}
	}
}
