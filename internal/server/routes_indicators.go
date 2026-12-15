package server

import (
	"encoding/json"
	"math"
	"net/http"
	"slices"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// GET /api/indicators: every indicator as { id, name, inputs: [{ key, type, default, options? }],
// outputs: [key] }, as server.js maps INDICATORS: the built-ins first, then the custom indicators in the
// order they were loaded (routes_custom.go registers them). The PTQ translator and the strategy builder
// read it.
//
// The web version has the built-in indicators in the page. Custom ones are the user's JavaScript, which
// only the server runs:
//
//	GET  /api/indicators/custom   [ta.Def]: their whole definitions, without calc
//	POST /api/indicators/compute  { id, params, tf, bars: [[time, open, high, low, close, volume]] }: the
//	                              result as calc returns it, with null for a value there isn't
//
// A price or volume that is null is a missing value (NaN), as in the bars an indicator gets when it is
// computed on another one's line.
func init() {
	register(func(s *Server) {
		s.api("GET /api/indicators", func(r *http.Request) (any, error) {
			return ta.Summaries(), nil
		})

		s.api("GET /api/indicators/custom", func(r *http.Request) (any, error) {
			return ta.Custom(), nil
		})

		s.api("POST /api/indicators/compute", func(r *http.Request) (any, error) {
			var body struct {
				ID     string         `json:"id"`
				Params map[string]any `json:"params"`
				Symbol string         `json:"symbol"` // whose bars they are
				Tf     string         `json:"tf"`     // the bars' interval
				Bars   [][]*float64   `json:"bars"`
			}
			// The longest chart, series.MaxBars bars of at most about 137 bytes each, is under 7 MB.
			if err := ReadBody(r, 8e6, &body); err != nil {
				return nil, err
			}
			// Only custom ones: a built-in one has no limit on its time or on what its settings make it
			// allocate, and the page has it.
			if !slices.ContainsFunc(ta.Custom(), func(d ta.Def) bool { return d.ID == body.ID }) {
				return nil, Errorf(404, "Unknown custom indicator: %s", body.ID)
			}
			bars, err := barsOf(body.Bars)
			if err != nil {
				return nil, err
			}
			if err := r.Context().Err(); err != nil {
				return nil, err // the page has left, or started a newer run: nobody reads this
			}
			res, err := ta.ComputeOn(body.ID, bars, body.Params, ta.On{Symbol: body.Symbol, Tf: body.Tf})
			if err != nil {
				return nil, err
			}
			return sendable(res), nil
		})
	})
}

// barsOf reads bars sent as [time, open, high, low, close, volume], as many as a chart has at most.
func barsOf(rows [][]*float64) ([]series.Candle, error) {
	if len(rows) > series.MaxBars {
		return nil, Errorf(400, "An indicator is computed on at most %d bars", series.MaxBars)
	}
	bars := make([]series.Candle, len(rows))
	for i, r := range rows {
		if len(r) != 6 || r[0] == nil {
			return nil, Errorf(400, "Bar %d must be [time, open, high, low, close, volume]", i+1)
		}
		bars[i] = series.Candle{Time: int64(*r[0]), Open: orNaN(r[1]), High: orNaN(r[2]), Low: orNaN(r[3]), Close: orNaN(r[4]), Volume: orNaN(r[5])}
	}
	return bars, nil
}

func orNaN(v *float64) float64 {
	if v == nil {
		return math.NaN()
	}
	return *v
}

// sendable is res without those of its extra keys that JSON can't hold: a function, a NaN inside an
// object, an object that contains itself. A custom indicator may return any of them beside its lines.
func sendable(res *ta.Result) *ta.Result {
	if len(res.Extra) == 0 {
		return res
	}
	out := *res
	out.Extra = make(map[string]any, len(res.Extra))
	for k, v := range res.Extra {
		if _, err := json.Marshal(v); err == nil {
			out.Extra[k] = v
		}
	}
	return &out
}
