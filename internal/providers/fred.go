package providers

// FRED, the Federal Reserve Bank of St. Louis's economic data, with the user's free key: its series as chart
// symbols (FRED:GDP), in symbol search, and the dates of US releases with the figures published on them.
//
// FRED takes the key in the URL and nowhere else, so every URL here passes Redact before anybody sees it, and
// ask never repeats one (keyask.go).

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"tradecraft/internal/httpx"

	"tradecraft/internal/series"
)

const fredURL = "https://api.stlouisfed.org/fred"

func init() {
	published := series.Freshness{Kind: series.EndOfDay, Reason: "FRED publishes each figure on its release day"}
	Register(&source{
		id: "fred",
		declare: func(Plan) Declaration {
			return Declaration{
				Name: "FRED",
				Serves: []Capability{
					{Class: Economic, Kind: Bars, Fresh: published},
					{Class: Economic, Kind: Catalogue},
					{Class: Economic, Kind: Calendar, Fresh: published},
				},
				Limits:      []Limit{{Per: time.Minute, N: 90, Burst: 30, PerKey: true}}, // 120
				Terms:       Terms{Attribution: "This product uses the FRED® API but is not endorsed or certified by the Federal Reserve Bank of St. Louis."},
				Interactive: true,
				Rank:        60, // after Forex Factory's calendar, which has forecasts
				Hosts:       []string{"api.stlouisfed.org"},
				SignUp:      "https://fredaccount.stlouisfed.org/apikeys",
				Adds:        "US economic series as charts (FRED:GDP), and US release dates with their figures",
			}
		},
		fields: []KeyField{{Name: "key", Label: "API key", Secret: true}},
		keySet: hasKey("fred"),
		probe:  func(ctx context.Context) error { return fred(ctx, nil, "/series", "series_id", "GDP") },
		bars: func(a barsAsk) []link {
			if a.s.Exchange != "FRED" {
				return nil
			}
			return []link{{name: "FRED", fn: func() ([]series.Candle, error) { return fredCandles(a) }}}
		},
	})
}

// fred asks path with its parameters and the key.
func fred(ctx context.Context, out any, path string, kv ...string) error {
	kv = append(kv, "api_key", keyOf("fred", "key"), "file_type", "json")
	return askNew(ctx, keyAsk{id: "fred", name: "FRED", url: fredURL + path + "?" + queryOf(kv...),
		// A wrong key is a 400 that names the parameter.
		says: func(status int, body []byte) int {
			if status == 400 && bytes.Contains(body, []byte("api_key")) {
				return 401
			}
			return 0
		}}, out)
}

// fredCandles is a chart of a series: all of it, as FRED sends it at once.
func fredCandles(a barsAsk) ([]series.Candle, error) {
	if series.IsIntraday(a.tf) {
		return nil, fmt.Errorf("FRED's series are daily or slower, so there is no %s chart", a.tf)
	}
	bars, err := fredSeries(a.ctx, a.s.Ticker, time.Time{})
	if err != nil {
		return nil, err
	}
	if a.end > 0 {
		bars = bars[:barsBefore(bars, a.end)]
	}
	ranOut(a.ctx)
	return finishTf(bars, "1D", a.tf, a.limit), nil
}

// fredSeries is a series' figures from a day on (its first for none), each as a bar without a range. A period
// without a figure is left out. It is kept an hour: a figure changes on its release day.
func fredSeries(ctx context.Context, id string, from time.Time) ([]series.Candle, error) {
	id = strings.ToUpper(id)
	return cached("fred:series:"+id+":"+ymdOf(from), time.Hour, func() ([]series.Candle, error) {
		var j fredObservations
		if err := fred(ctx, &j, "/series/observations", "series_id", id, "observation_start", ymdOf(from)); err != nil {
			return nil, err
		}
		out := make([]series.Candle, 0, len(j.Observations))
		for _, o := range j.Observations {
			v, err := strconv.ParseFloat(o.Value, 64)
			t, terr := time.Parse("2006-01-02", o.Date)
			if err == nil && terr == nil {
				out = append(out, series.Candle{Time: t.Unix(), Open: v, High: v, Low: v, Close: v})
			}
		}
		return dedupe(out), nil
	})
}

type fredObservations struct {
	Observations []struct{ Date, Value string }
}

// fredSeriesInfo is a series that FRED's search found.
type fredSeriesInfo struct{ ID, Title, Frequency string }

func fredFind(ctx context.Context, q string) ([]fredSeriesInfo, error) {
	return cached("fred:search:"+strings.ToLower(strings.TrimSpace(q)), time.Hour, func() ([]fredSeriesInfo, error) {
		var j struct{ Seriess []fredSeriesInfo }
		err := fred(ctx, &j, "/series/search", "search_text", q, "limit", "8", "order_by", "popularity", "sort_order", "desc")
		return j.Seriess, err
	})
}

// fredSearch is the series whose id or title matches q, the most used first.
func fredSearch(ctx context.Context, q string) ([]Symbol, error) {
	found, err := fredFind(ctx, q)
	out := make([]Symbol, len(found))
	for i, s := range found {
		out[i] = sym("FRED", s.ID)
	}
	return out, err
}

// fredLookup is FRED's part of symbol search.
func fredLookup(ctx context.Context, q string) []SearchResult {
	found, _ := fredFind(ctx, q)
	out := make([]SearchResult, len(found))
	for i, s := range found {
		out[i] = SearchResult{"FRED:" + s.ID, s.Title + " (" + s.Frequency + ")", "economic", "FRED"}
	}
	return out
}

// ReleaseDate is a US release on its day, with the figure it published when it has one that people follow.
type ReleaseDate struct {
	Date   time.Time
	ID     int
	Name   string
	Series string   // the series of the figure, "" for a release without one
	Actual *float64 // as published that day, nil before it and without a series
}

// fredHeadlines are the releases' figures that people follow, by release id.
var fredHeadlines = map[int]string{
	9:   "RSAFS",           // Advance Monthly Sales for Retail and Food Services
	10:  "CPIAUCSL",        // Consumer Price Index
	13:  "INDPRO",          // Industrial Production and Capacity Utilization
	46:  "PPIFIS",          // Producer Price Index
	50:  "UNRATE",          // Employment Situation
	53:  "A191RL1Q225SBEA", // Gross Domestic Product, the quarter's growth
	54:  "PCEPI",           // Personal Income and Outlays
	180: "ICSA",            // Unemployment Insurance Weekly Claims
}

// fredReleaseDates is the releases between two days, without their figures.
func fredReleaseDates(ctx context.Context, from, to time.Time) ([]ReleaseDate, error) {
	var j struct {
		Dates []struct {
			ID   int    `json:"release_id"`
			Name string `json:"release_name"`
			Date string
		} `json:"release_dates"`
	}
	if err := fred(ctx, &j, "/releases/dates", "realtime_start", ymdOf(from), "realtime_end", ymdOf(to),
		"include_release_dates_with_no_data", "true", "sort_order", "asc", "limit", "1000"); err != nil {
		return nil, err
	}
	out := make([]ReleaseDate, 0, len(j.Dates))
	for _, d := range j.Dates {
		if t, err := time.Parse("2006-01-02", d.Date); err == nil {
			out = append(out, ReleaseDate{Date: t, ID: d.ID, Name: d.Name, Series: fredHeadlines[d.ID]})
		}
	}
	return out, nil
}

// fredReleases is the releases between two days, with what those already out published.
func fredReleases(ctx context.Context, from, to time.Time) ([]ReleaseDate, error) {
	out, err := fredReleaseDates(ctx, from, to)
	if err != nil {
		return nil, err
	}
	var wg sync.WaitGroup
	now := time.Now()
	for i := range out {
		r := &out[i]
		if r.Series == "" || r.Date.After(now) {
			continue
		}
		wg.Go(func() {
			if v, err := fredActual(ctx, r.Series, r.Date); err == nil {
				r.Actual = v
			}
		})
	}
	wg.Wait()
	return out, nil
}

// fredMissAge is how long a release day without its figure yet is kept before FRED is asked again.
const fredMissAge = 5 * time.Minute

// fredActual is the figure series published on day, as FRED had it that day; nil before FRED has the day's
// release. Until then, the day's vintage is the one before it, whose newest figure is the previous one, and the
// observation can't tell: FRED clips its realtime_start to the window asked. So the figure counts only when day
// is one of the series' vintage dates. A figure is kept a day, a miss a few minutes.
func fredActual(ctx context.Context, series string, day time.Time) (*float64, error) {
	on := ymdOf(day)
	return cached("fred:asked:"+series+":"+on, fredMissAge, func() (*float64, error) {
		key := "fred:actual:" + series + ":" + on
		v, err := cached(key, 24*time.Hour, func() (*float64, error) {
			var vintages struct {
				Dates []string `json:"vintage_dates"`
			}
			if err := fred(ctx, &vintages, "/series/vintagedates", "series_id", series, "realtime_start", on, "realtime_end", on); err != nil ||
				!slices.Contains(vintages.Dates, on) {
				return nil, err
			}
			var j struct {
				Observations []struct{ Value string }
			}
			err := fred(ctx, &j, "/series/observations", "series_id", series, "realtime_start", on, "realtime_end", on,
				"sort_order", "desc", "limit", "1")
			if err != nil || len(j.Observations) == 0 {
				return nil, err
			}
			v, err := strconv.ParseFloat(j.Observations[0].Value, 64)
			if err != nil {
				return nil, nil // "."
			}
			return &v, nil
		})
		if v == nil {
			httpx.Shared.ForgetPrefix(key) // not kept for the day
		}
		return v, err
	})
}
