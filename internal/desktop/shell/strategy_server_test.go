//go:build !js

package shell

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"tradecraft/internal/backtest"
	"tradecraft/internal/httpx"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
)

// The server isn't built for a browser, so this comparison runs natively only.

// A strategy run in the shell gives the trades and the stats POST /api/backtest gives for the same bars and
// rules: each example, and one with the bar magnifier, a stop and a short side.
func TestTheShellsRunIsTheServers(t *testing.T) {
	httpx.Offline = true
	oldDir, oldFixtures := store.DataDir, providers.FixtureDir
	store.DataDir = t.TempDir()
	providers.FixtureDir = filepath.Join("..", "..", "..", "quant-terminal", "test", "fixtures")
	t.Cleanup(func() { httpx.Offline, store.DataDir, providers.FixtureDir = false, oldDir, oldFixtures })
	cases := map[string]string{}
	for _, name := range backtest.ExampleNames() {
		cases[name] = exampleJSON(t, name)
	}
	cases["Magnified"] = `{"indicators":{"fast":{"id":"ema","params":{"length":5}},"slow":{"id":"ema","params":{"length":20}}},` +
		`"entryLong":[{"left":"fast","op":"crossesAbove","right":"slow"}],"exitLong":[{"left":"fast","op":"crossesBelow","right":"slow"}],` +
		`"entryShort":[{"left":"fast","op":"crossesBelow","right":"slow"}],"exitShort":[{"left":"fast","op":"crossesAbove","right":"slow"}],` +
		`"stopLossPct":4,"takeProfitPct":9,"intrabar":"magnifier","feePct":0.2,"positionPct":50,"settingsVersion":2}`
	for name, params := range cases {
		t.Run(name, func(t *testing.T) {
			pane := strings.Replace(strategyPane(name, params), `"tf":"1h"`, `"tf":"1D"`, 1)
			ts := strategyShell(t, pane, func(f *fakeData, _ *Config) {
				f.answer = func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
					ch, err := providers.GetCandles(ctx, symbol, tf, limit)
					return ch.Candles, false, err
				}
			})
			run := ts.slot.strat.run
			if run == nil || run.Err != nil || run.Result == nil {
				t.Fatalf("the shell's run is %+v", run)
			}
			body, err := backtest.Decode([]byte(`{"symbol":"BINANCE:BTCUSDT","tf":"1D","limit":` + asJSON(t, len(run.Bars)) + `,"strategy":` + params + `}`))
			if err != nil {
				t.Fatal(err)
			}
			reply, err := server.Backtest(context.Background(), body.(*backtest.Object))
			if err != nil {
				t.Fatal(err)
			}
			var want struct {
				Bars   int             `json:"bars"`
				Stats  json.RawMessage `json:"stats"`
				Trades json.RawMessage `json:"trades"`
			}
			if err := json.Unmarshal([]byte(asJSON(t, reply)), &want); err != nil {
				t.Fatal(err)
			}
			if want.Bars != len(run.Bars) || want.Bars < 500 {
				t.Fatalf("the server tested %d bars and the shell %d", want.Bars, len(run.Bars))
			}
			if got := asJSON(t, run.Result.Stats); got != string(want.Stats) {
				t.Errorf("the shell's stats are\n%s\nthe server's\n%s", got, want.Stats)
			}
			if got := asJSON(t, run.Result.Trades); got != string(want.Trades) {
				t.Errorf("the shell's %d trades aren't the server's", len(run.Result.Trades))
			}
			if len(run.Result.Trades) == 0 {
				t.Error("the strategy made no trade on the fixture: the comparison says nothing")
			}
		})
	}
}
