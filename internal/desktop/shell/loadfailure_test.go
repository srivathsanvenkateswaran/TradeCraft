package shell

import (
	"errors"
	"image"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// triedErr is a load's error with the sources it tried, as the providers' chain and the page's client give it.
type triedErr struct {
	error
	tried []series.Tried
}

func (e triedErr) Tried() []series.Tried { return e.tried }

// failedShell is a shell whose chart asked for symbol on 1D and got err.
func failedShell(t *testing.T, symbol string, err error) *testShell {
	t.Helper()
	quiet(t)
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.data.mu.Lock()
	ts.data.err = err
	ts.data.mu.Unlock()
	ts.load(symbol, "1D", defaultBars)
	for end := time.Now().Add(5 * time.Second); ts.loadErr == nil; time.Sleep(time.Millisecond) {
		ts.w.Frame()
		if time.Now().After(end) {
			t.Fatal("the load didn't fail")
		}
	}
	ts.w.Frame()
	return ts
}

// A chart that no source could load names each source it tried and how that went, in plain words, in the
// chart's message card (measurements 14.2). An error that names no sources is said as it is.
func TestAFailedLoadNamesWhatItTried(t *testing.T) {
	tried := []series.Tried{{Source: "Upstox", ID: "upstox", Why: "not set", NoKey: true}, {Source: "Yahoo", ID: "yahoo", Why: "no such symbol"}}
	ts := failedShell(t, "NSE:XYZ", triedErr{errors.New("No source could load this chart. Yahoo: query1.finance.yahoo.com returned HTTP 404"), tried})
	title, detail, another := ts.message()
	if title != "Couldn't load NSE:XYZ on 1D." || detail != "Upstox (not set), Yahoo (no such symbol)" || !another {
		t.Errorf("the message is %q, %q, with the button: %v", title, detail, another)
	}
	var said []string
	for _, x := range ts.chartTexts() {
		said = append(said, x.Text)
	}
	for _, want := range []string{title, detail, changeSymbol} {
		found := false
		for _, s := range said {
			found = found || s == want
		}
		if !found {
			t.Errorf("the chart doesn't say %q: %q", want, said)
		}
	}
	for _, s := range said {
		if s == "No source could load this chart. Yahoo: query1.finance.yahoo.com returned HTTP 404" {
			t.Error("the chart shows the error's own text beside the sources")
		}
	}

	plain := failedShell(t, "NSE:XYZ", errors.New("offline"))
	if _, detail, _ := plain.message(); detail != "offline" {
		t.Errorf("an error that names no sources is said as %q", detail)
	}
}

// When a source that would serve the symbol only lacks its key, the card offers the key: a link that opens
// Settings › Data at that provider.
func TestAMissingSourceOffersTheKey(t *testing.T) {
	tried := []series.Tried{{Source: "Upstox", ID: "upstox", Why: "not set", NoKey: true},
		{Source: "Angel One", ID: "angelone", Why: "not set", NoKey: true}, {Source: "Yahoo", ID: "yahoo", Why: "no such symbol"}}
	ts := failedShell(t, "NSE:XYZ", triedErr{errors.New("No source could load this chart."), tried})
	const link = "Add a key for Upstox in Settings"
	r, ok := ts.w.FindButton(link)
	if !ok {
		t.Fatalf("the card has no link %q: %v", link, ts.w.Texts())
	}
	text, _ := ts.w.Find("Upstox (not set), Angel One (not set), Yahoo (no such symbol)")
	button, _ := ts.w.FindButton(changeSymbol)
	if !(text.Max.Y <= r.Min.Y && r.Max.Y <= button.Min.Y) || !r.In(ts.regions.chart) {
		t.Errorf("the link is at %v, the text at %v and the button at %v: want it between them, on the chart", r, text, button)
	}
	press(t, ts.w, link)
	ts.w.Frame()
	ts.w.Frame()
	if ts.dataFocus != "upstox" || !ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Fatalf("the link opened Settings: %v, at %q", ts.chartSettings.dialog.IsOpen(&ts.host), ts.dataFocus)
	}

	// No source lacks a key: no link.
	none := failedShell(t, "NSE:XYZ", triedErr{errors.New("No source could load this chart."), tried[2:]})
	for _, x := range none.w.Texts() {
		if x.Text == link {
			t.Error("a load whose sources all have their keys offers one")
		}
	}
}

// On a browser on another machine keys aren't added (they are typed on the host only): the card names the
// source that lacks its key and says where its key is added, with no link to Settings.
func TestAPairedBrowsersCardSaysKeysAreAddedOnTheHost(t *testing.T) {
	tried := []series.Tried{{Source: "Upstox", ID: "upstox", Why: "not set", NoKey: true, KeyOnHost: true},
		{Source: "Yahoo", ID: "yahoo", Why: "no such symbol"}}
	ts := failedShell(t, "NSE:XYZ", triedErr{errors.New("No source could load this chart."), tried})
	const want = "Upstox (not set), Yahoo (no such symbol). A key for Upstox is added on the computer TradeCraft runs on."
	if _, detail, _ := ts.message(); detail != want {
		t.Errorf("the card says %q, want %q", detail, want)
	}
	if _, ok := ts.w.FindButton("Add a key for Upstox in Settings"); ok {
		t.Error("the card offers a key this browser can't add")
	}
}
