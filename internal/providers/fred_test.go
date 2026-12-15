package providers

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

func withFred(t *testing.T) {
	t.Helper()
	withKeys(t, testKeys{"fred/key": madeUpKey})
	serve(t, map[string]string{
		"/fred/series/observations": "fred/observations.json",
		"/fred/series/search":       "fred/search.json",
		"/fred/releases/dates":      "fred/releases.json",
	})
}

func TestFredSeriesAsBars(t *testing.T) {
	withFred(t)
	bars, err := fredSeries(context.Background(), "GDP", time.Time{})
	if err != nil || len(bars) != 3 { // "." is a period without a figure
		t.Fatalf("%v, %v", bars, err)
	}
	if b := bars[0]; b.Time != ymd("2024-10-01").Unix() || b.Open != 29825.182 || b.High != b.Open || b.Low != b.Open || b.Close != b.Open || b.Volume != 0 {
		t.Errorf("%+v", b)
	}
	// As a chart: its own class, its freshness, and the chart's timeframe.
	ch, err := GetCandles(context.Background(), "FRED:GDP", "1D", 100)
	if err != nil || ch.Provider != "FRED" || len(ch.Candles) != 3 || ch.Freshness.Kind != series.EndOfDay {
		t.Errorf("the chart: %+v, %v", ch, err)
	}
	if ch, err := CandlesBefore(context.Background(), "FRED:GDP", "1D", ymd("2025-06-01").Unix(), 100); err != nil || len(ch.Candles) != 2 || !ch.Reached {
		t.Errorf("before June: %+v, %v", ch, err)
	}
	if _, err := GetCandles(context.Background(), "FRED:GDP", "5m", 100); err == nil || !strings.Contains(err.Error(), "daily") {
		t.Errorf("5m: %v", err)
	}
	noKeyAnywhere(t, madeUpKey, "", err)
}

// The key is in FRED's URL, the one place FRED takes it: it is in no error, no cache key and no log.
func TestFredKeyIsRedacted(t *testing.T) {
	withFred(t)
	fredSeries(context.Background(), "GDP", time.Time{})
	u := callList()[0].url
	if !strings.Contains(u, "api_key="+madeUpKey) {
		t.Fatalf("asked %s", u)
	}
	if r := Redact(u); strings.Contains(r, madeUpKey) || !strings.Contains(r, "api_key=REDACTED") || !strings.Contains(r, "series_id=GDP") {
		t.Errorf("redacted: %s", r)
	}
	for _, h := range []func(r *http.Request) (*http.Response, error){
		drop,
		func(r *http.Request) (*http.Response, error) {
			return nil, &http.ProtocolError{ErrorString: r.URL.String()}
		},
		func(r *http.Request) (*http.Response, error) { return status(r, 500, r.URL.String()), nil },
		func(r *http.Request) (*http.Response, error) { return status(r, 200, r.URL.String()), nil },
	} {
		KeyChanged("fred")
		setHandler(h)
		var errs []error
		out := logs(func() {
			_, err := fredSeries(context.Background(), "GDP", time.Time{})
			_, err2 := GetCandles(context.Background(), "FRED:GDP", "1D", 10)
			_, err3 := fredSearch(context.Background(), "gdp")
			errs = []error{err, err2, err3, ProbeKey(context.Background(), "fred")}
		})
		if errs[0] == nil {
			t.Error("no error")
		}
		noKeyAnywhere(t, madeUpKey, out, errs...)
	}
}

// FRED answers a wrong key with a 400.
func TestFredsRefusal(t *testing.T) {
	withFred(t)
	KeyChanged("fred")
	setHandler(func(r *http.Request) (*http.Response, error) {
		return status(r, 400, `{"error_message":"Bad Request.  The value for variable api_key is not registered."}`), nil
	})
	ProbeKey(context.Background(), "fred")
	if st := KeyStateOf(Lookup("fred")); st.State != StateRefused {
		t.Errorf("%+v", st)
	}
	// A 400 about something else isn't the key's.
	KeyChanged("fred")
	setHandler(func(r *http.Request) (*http.Response, error) {
		return status(r, 400, `{"error_message":"Bad Request.  The series does not exist."}`), nil
	})
	fredSeries(context.Background(), "NOSUCH", time.Time{})
	if st := KeyStateOf(Lookup("fred")); st.State == StateRefused {
		t.Errorf("%+v", st)
	}
}

func TestFredSymbolsResolve(t *testing.T) {
	withFred(t)
	s, err := Resolve(context.Background(), "fred:gdp")
	if err != nil || s.ID != "FRED:GDP" || classOf(s) != Economic {
		t.Errorf("%+v, %v", s, err)
	}
	if got := ids(ChainFor(Economic, Bars, true)); !slices.Equal(got, []string{"fred"}) {
		t.Errorf("the chain is %v", got)
	}
	// Without a key it says what to do, and Yahoo isn't asked for it.
	withKeys(t, testKeys{})
	if _, err := GetCandles(context.Background(), "FRED:GDP", "1D", 10); err == nil || !strings.Contains(err.Error(), "keys set fred") {
		t.Errorf("without a key: %v", err)
	}
	if len(callList()) != 0 {
		t.Errorf("asked %v", callList())
	}
}

func TestFredSearch(t *testing.T) {
	withFred(t)
	syms, err := fredSearch(context.Background(), "gross domestic")
	if err != nil || len(syms) != 2 || syms[0].ID != "FRED:GDP" {
		t.Fatalf("%v, %v", syms, err)
	}
	found := false
	for _, r := range Search(context.Background(), "gross domestic") {
		found = found || r == SearchResult{"FRED:GDPC1", "Real Gross Domestic Product (Quarterly)", "economic", "FRED"}
	}
	if !found {
		t.Errorf("the search has %+v", Search(context.Background(), "gross domestic"))
	}
	withKeys(t, testKeys{})
	Search(context.Background(), "gross domestic")
	for _, c := range callList() {
		if strings.Contains(c.host, "stlouisfed") {
			t.Errorf("without a key FRED was asked: %s", c.url)
		}
	}
}

func TestFredReleasesWithActuals(t *testing.T) {
	withFred(t)
	old := httpx.Client.Transport
	defer func() { httpx.Client.Transport = old }()
	serve(t, map[string]string{"/fred/releases/dates": "fred/releases.json", "/fred/series/observations": "fred/cpi.json", "/fred/series/vintagedates": "fred/vintagedates.json"})
	rows, err := fredReleases(context.Background(), ymd("2025-11-01"), ymd("2099-02-01"))
	if err != nil || len(rows) != 3 {
		t.Fatalf("%+v, %v", rows, err)
	}
	if r := rows[0]; r.Name != "Consumer Price Index" || r.Series != "CPIAUCSL" || r.Actual == nil || *r.Actual != 324.368 || !r.Date.Equal(ymd("2025-11-13")) {
		t.Errorf("%+v", r)
	}
	if rows[1].Actual != nil || rows[2].Actual != nil {
		t.Errorf("an actual for a release without a headline series, or one to come: %+v", rows[1:])
	}
	// As it was on the day: later revisions aren't what was announced.
	for _, c := range callList() {
		if strings.Contains(c.url, "observations") && !strings.Contains(c.url, "realtime_end=2025-11-13") {
			t.Errorf("asked %s", Redact(c.url))
		}
	}
}

func TestFredsNotice(t *testing.T) {
	if got := Declared(Lookup("fred")).Terms.Attribution; got != "This product uses the FRED® API but is not endorsed or certified by the Federal Reserve Bank of St. Louis." {
		t.Errorf("the notice is %q", got)
	}
}

// Before FRED has the day's release, the day's vintage is the one before it: its newest figure is last month's,
// which mustn't show as the new actual. FRED clips each observation's realtime_start to the window asked, so the
// observation can't say which vintage it is from; the series' vintage dates do. A miss is asked again within
// minutes, not kept for the day.
func TestFredActualIsTheDaysOwnVintage(t *testing.T) {
	withFred(t)
	published, value := false, "4.4"
	setHandler(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/fred/series/vintagedates":
			dates := []string{}
			if published {
				dates = append(dates, "2026-12-04")
			}
			return jsonResp(r, 200, map[string]any{"vintage_dates": dates}), nil
		case "/fred/series/observations":
			// As FRED sends it: the window asked, whichever vintage the figure is from.
			return jsonResp(r, 200, map[string]any{"observations": []map[string]string{
				{"realtime_start": "2026-12-04", "realtime_end": "2026-12-04", "date": "2026-10-01", "value": value}}}), nil
		}
		return status(r, 404, ""), nil
	})
	v, err := FREDActual(context.Background(), "UNRATE", ymd("2026-12-04"))
	if err != nil || v != nil {
		t.Fatalf("before the release: %v, %v", v, err)
	}
	asked := len(callList())
	FREDActual(context.Background(), "UNRATE", ymd("2026-12-04"))
	if n := len(callList()); n != asked {
		t.Errorf("a miss asked again at once: %d requests, %d before", n, asked)
	}
	// Once it is published, the next ask after the few minutes a miss is kept finds it.
	httpx.Shared.ForgetPrefix("fred:asked:")
	published, value = true, "4.5"
	v, err = FREDActual(context.Background(), "UNRATE", ymd("2026-12-04"))
	if err != nil || v == nil || *v != 4.5 {
		t.Errorf("published: %v, %v", v, err)
	}
}
