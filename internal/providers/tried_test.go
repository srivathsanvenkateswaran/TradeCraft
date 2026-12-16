package providers

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// A chart that no source could load says which it asked and how each went, in plain words, and names the
// sources of its class that only lack a key, in the chain's order. The 502's text is what it was.
func TestAFailedChartNamesWhatItTried(t *testing.T) {
	resetState()
	writeFeeds(t, nil)
	setHandler(func(r *http.Request) (*http.Response, error) { return status(r, 404, "{}"), nil })
	_, err := loadCandles(context.Background(), sym("NSE", "XYZ"), "1D", 10, 0)
	if err == nil || !strings.HasPrefix(err.Error(), "No source could load this chart. ") || errStatus(err) != 502 {
		t.Fatalf("the error is %v (%d)", err, errStatus(err))
	}
	want := []series.Tried{
		{Source: "Upstox", ID: "upstox", Why: "not set", NoKey: true},
		{Source: "Angel One", ID: "angelone", Why: "not set", NoKey: true},
		{Source: "Yahoo", ID: "yahoo", Why: "no such symbol"},
	}
	if got := series.TriedOf(err); !slices.Equal(got, want) {
		t.Errorf("tried %+v\n want %+v", got, want)
	}

}

// A symbol whose one source has no key says so in the same way, with the 400 it was.
func TestAChartThatNeedsAKeyNamesIt(t *testing.T) {
	resetState()
	writeFeeds(t, nil)
	for id, s := range map[string]Symbol{"fred": sym("FRED", "GDP"), "oanda": sym("OANDA", "EUR_USD")} {
		_, err := loadCandles(context.Background(), s, "1D", 10, 0)
		got := series.TriedOf(err)
		if errStatus(err) != 400 || len(got) != 1 || got[0].ID != id || !got[0].NoKey || got[0].Why != "not set" || got[0].Source != NameOf(id) {
			t.Errorf("%s: %v (%d), tried %+v", s.ID, err, errStatus(err), got)
		}
	}
}

func TestPlainWhy(t *testing.T) {
	for want, err := range map[string]error{
		"no data":             nil,
		"no such symbol":      httpx.Upstream(404, "x returned HTTP 404"),
		"too many requests":   httpx.Upstream(429, "x returned HTTP 429"),
		"refused the request": httpx.Upstream(403, "x returned HTTP 403"),
		"its server failed":   httpx.Upstream(503, "x returned HTTP 503"),
		"no answer":           httpx.Upstream(0, "x couldn't be reached (timeout)"),
		"no older bars":       ErrNoHistory,
	} {
		if got := plainWhy(err); got != want {
			t.Errorf("%v: %q, want %q", err, got, want)
		}
	}
	if got := plainWhy(badInput("asking https://x.example/a?apikey=%s", "TOPSECRET42")); strings.Contains(got, "TOPSECRET42") {
		t.Errorf("a key is in %q", got)
	}
}

// A source without its key is named only for a symbol it would serve: one of its class on an exchange it
// serves, not every source of the class.
func TestAFailedChartNamesOnlyTheSourcesOfItsExchange(t *testing.T) {
	resetState()
	writeFeeds(t, nil)
	Register(&source{id: "bseonly", fields: []KeyField{{Name: "key", Secret: true}}, keySet: func() bool { return false },
		declare: func(Plan) Declaration {
			return Declaration{Name: "BSE Only", Interactive: true, Rank: 5,
				Serves: []Capability{{Class: INStock, Kind: Bars, Exchanges: []string{"BSE"}}}}
		}})
	defer unregister("bseonly")
	setHandler(func(r *http.Request) (*http.Response, error) { return status(r, 404, "{}"), nil })
	names := func(s Symbol) []string {
		_, err := loadCandles(context.Background(), s, "1D", 10, 0)
		var out []string
		for _, tr := range series.TriedOf(err) {
			out = append(out, tr.ID)
		}
		return out
	}
	if got := names(sym("NSE", "XYZ")); slices.Contains(got, "bseonly") {
		t.Errorf("an NSE symbol names a source of BSE's only: %v", got)
	}
	if got := names(sym("BSE", "XYZ")); !slices.Contains(got, "bseonly") || !slices.Contains(got, "upstox") {
		t.Errorf("a BSE symbol names %v, want BSE Only and Upstox among them", got)
	}
}
