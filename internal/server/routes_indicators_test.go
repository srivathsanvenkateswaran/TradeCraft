package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// registerCustom registers def for the length of the test.
func registerCustom(t *testing.T, def ta.Def) {
	t.Helper()
	if _, err := ta.Register(def); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ta.Unregister(def.ID) })
}

// A page lists the custom indicators with all that their settings and lines need, and has the server run
// them.
func TestCustomIndicatorRoutes(t *testing.T) {
	srv, do := testServer(t)
	if st, b := do("GET", "/api/indicators/custom", ""); st != 200 || string(b) != "[]" {
		t.Fatalf("without custom indicators: %d %s", st, b)
	}
	lowest := 1.0
	registerCustom(t, ta.Def{
		ID: "custom:double", Name: "Double", Overlay: true,
		Inputs:  []ta.Input{{Key: "times", Label: "Times", Type: "float", Default: 2.0, Min: &lowest}},
		Outputs: []ta.Output{{Key: "value", Label: "Doubled", Kind: "line", Color: "#ff9800", LineWidth: 2}},
		Calc: func(bars []series.Candle, p ta.Params) (*ta.Result, error) {
			out := make([]float64, len(bars))
			for i, b := range bars {
				out[i] = b.Close * p.Float("times")
			}
			return ta.NewResult().Set("value", out), nil
		},
	})

	_, b := do("GET", "/api/indicators/custom", "")
	var defs []ta.Def
	if err := json.Unmarshal(b, &defs); err != nil || len(defs) != 1 {
		t.Fatalf("%v: %s", err, b)
	}
	d := defs[0]
	if d.ID != "custom:double" || d.Name != "Double" || d.Group != "Custom" || !d.Overlay {
		t.Errorf("%+v", d)
	}
	if len(d.Inputs) != 1 || d.Inputs[0].Label != "Times" || d.Inputs[0].Default != 2.0 || d.Inputs[0].Min == nil || *d.Inputs[0].Min != 1 {
		t.Errorf("inputs: %+v", d.Inputs)
	}
	if len(d.Outputs) != 1 || d.Outputs[0] != (ta.Output{Key: "value", Label: "Doubled", Kind: "line", Color: "#ff9800", LineWidth: 2}) {
		t.Errorf("outputs: %+v", d.Outputs)
	}

	const bars = `[[60,1,1,1,1,0],[120,2,2,2,2,0],[180,3,3,3,3,0]]`
	for _, tc := range []struct {
		name, body string
		status     int
		want       string // the body, or the error
	}{
		{"defaults", `{"id":"custom:double","bars":` + bars + `}`, 200, `{"value":[2,4,6]}`},
		{"params", `{"id":"custom:double","params":{"times":3},"bars":` + bars + `}`, 200, `{"value":[3,6,9]}`},
		// The warm-up of the indicator that this one is computed on.
		{"missing prices", `{"id":"custom:double","bars":[[60,null,null,null,null,0],[120,2,2,2,2,0]]}`, 200, `{"value":[null,4]}`},
		{"no bars", `{"id":"custom:double"}`, 200, `{"value":[]}`},
		{"unknown", `{"id":"custom:gone","bars":` + bars + `}`, 404, "Unknown custom indicator: custom:gone"},
		// The page computes these itself. Here a large length would take all the memory there is.
		{"built in", `{"id":"ema","bars":` + bars + `}`, 404, "Unknown custom indicator: ema"},
		{"short bar", `{"id":"custom:double","bars":[[60,1,1,1,1,0],[120,1]]}`, 400, "Bar 2 must be [time, open, high, low, close, volume]"},
		{"no time", `{"id":"custom:double","bars":[[null,1,1,1,1,0]]}`, 400, "Bar 1 must be [time, open, high, low, close, volume]"},
	} {
		st, b := do("POST", "/api/indicators/compute", tc.body)
		got := string(b)
		if tc.status != 200 {
			got = errorOf(b)
		}
		if st != tc.status || got != tc.want {
			t.Errorf("%s: %d %s, want %d %s", tc.name, st, b, tc.status, tc.want)
		}
	}

	// Without the header that another website can't send.
	res, err := http.Post(srv.URL+"/api/indicators/compute", "application/json", strings.NewReader(`{"id":"custom:double","bars":`+bars+`}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Errorf("without x-qt: %d", res.StatusCode)
	}
}

// The longest chart there is fits in a request, and nothing longer is computed.
func TestComputeTakesTheLongestChart(t *testing.T) {
	_, do := testServer(t)
	registerCustom(t, ta.Def{ID: "custom:count", Name: "Count", Calc: func(bars []series.Candle, _ ta.Params) (*ta.Result, error) {
		return ta.NewResult().Set("value", make([]float64, len(bars))), nil
	}})
	var body strings.Builder
	body.WriteString(`{"id":"custom:count","bars":[`)
	for i := range series.MaxBars {
		if i > 0 {
			body.WriteByte(',')
		}
		fmt.Fprintf(&body, "[%d,%v,%v,%v,%v,%v]", 1_700_000_000+60*i, 64123.123456789, 64123.123456789, 64123.123456789, 64123.123456789, 1234.123456789)
	}
	st, b := do("POST", "/api/indicators/compute", body.String()+"]}")
	var got struct{ Value []float64 }
	if err := json.Unmarshal(b, &got); st != 200 || err != nil || len(got.Value) != series.MaxBars {
		t.Errorf("%d, %d values, %v", st, len(got.Value), err)
	}
	// One bar more doesn't.
	if st, b := do("POST", "/api/indicators/compute", body.String()+",[2000000000,1,1,1,1,0]]}"); st != 400 || errorOf(b) != "An indicator is computed on at most 50000 bars" {
		t.Errorf("a bar too many: %d %.200s", st, b)
	}
}

// A custom indicator can return more than its lines. What JSON can't hold of that is left out, so that
// the lines still arrive.
func TestComputeLeavesOutWhatJSONCantHold(t *testing.T) {
	_, do := testServer(t)
	loop := map[string]any{}
	loop["self"] = loop
	registerCustom(t, ta.Def{ID: "custom:extra", Name: "Extra", Calc: func(bars []series.Candle, _ ta.Params) (*ta.Result, error) {
		r := ta.NewResult().Set("value", make([]float64, len(bars)))
		r.Extra = map[string]any{"note": "kept", "last": math.NaN(), "fn": func() {}, "loop": loop}
		return r, nil
	}})
	if st, b := do("POST", "/api/indicators/compute", `{"id":"custom:extra","bars":[[60,1,1,1,1,0]]}`); st != 200 || string(b) != `{"value":[0],"note":"kept"}` {
		t.Errorf("%d %s", st, b)
	}
}

// A live chart cancels its run when it starts the next, so a request whose page has left is common. It
// doesn't take one of the runtimes that the others wait for.
func TestComputeLeavesOutARequestNobodyWaitsFor(t *testing.T) {
	srv, _ := testServer(t)
	var runs atomic.Int32
	registerCustom(t, ta.Def{ID: "custom:runs", Name: "Runs", Calc: func(bars []series.Candle, _ ta.Params) (*ta.Result, error) {
		runs.Add(1)
		return ta.NewResult().Set("value", make([]float64, len(bars))), nil
	}})
	runs.Store(0) // the trial run
	ask := func(ctx context.Context) {
		r := httptest.NewRequestWithContext(ctx, "POST", srv.URL+"/api/indicators/compute", strings.NewReader(`{"id":"custom:runs","bars":[[60,1,1,1,1,0]]}`))
		r.Header.Set("x-qt", "1")
		r.RemoteAddr = "127.0.0.1:50000" // the host itself: another machine has to pair first
		srv.Config.Handler.ServeHTTP(httptest.NewRecorder(), r)
	}
	ask(context.Background())
	if n := runs.Load(); n != 1 {
		t.Fatalf("computed %d times", n)
	}
	gone, leave := context.WithCancel(context.Background())
	leave()
	ask(gone)
	if n := runs.Load(); n != 1 {
		t.Error("computed for a page that had left")
	}
}
