package webclient

import (
	"context"
	"strings"
	"testing"
)

// askedOf is a client whose requests are recorded and answered by answer.
func askedOf(answer func(r Request) (int, string)) (*Client, *[]Request) {
	var asked []Request
	c := &Client{Fetch: fetchFunc(func(_ context.Context, r Request) (int, []byte, error) {
		asked = append(asked, r)
		status, body := answer(r)
		return status, []byte(body), nil
	})}
	return c, &asked
}

// Each method of the page's PTQ is today's route of /api/ptq, and a check that PTQ refuses is an error with
// the server's sentence and PTQ's problems.
func TestPTQOverHTTP(t *testing.T) {
	c, asked := askedOf(func(r Request) (int, string) {
		switch r.Path {
		case "/api/ptq/status":
			return 200, `{"connected":true,"version":"1.2"}`
		case "/api/ptq/overview":
			return 200, `{"connected":true,"arms":[]}`
		case "/api/ptq/check":
			if strings.Contains(string(r.Body), `"bad"`) {
				return 422, `{"error":"PTQ can't test this strategy as written.","code":"translate","problems":["No entry rule","Unknown indicator vwap"],"notes":[]}`
			}
			return 200, `{"instrument":"BTC-USDT","metrics":{"trades":3}}`
		case "/api/ptq/kill-switch", "/api/ptq/arms/a%2F1/disarm":
			return 200, `{"ok":true}`
		}
		return 404, `{"error":"Unknown endpoint"}`
	})
	p, ctx := c.PTQ(), context.Background()
	if raw, err := p.Status(ctx); err != nil || string(raw) != `{"connected":true,"version":"1.2"}` {
		t.Errorf("Status is %s, %v", raw, err)
	}
	if raw, err := p.Overview(ctx); err != nil || string(raw) != `{"connected":true,"arms":[]}` {
		t.Errorf("Overview is %s, %v", raw, err)
	}
	body := `{"strategy":{"entryLong":[]},"symbol":"BINANCE:BTCUSDT","tf":"1h","name":"Mine"}`
	if raw, err := p.Check(ctx, []byte(body)); err != nil || string(raw) != `{"instrument":"BTC-USDT","metrics":{"trades":3}}` {
		t.Errorf("Check is %s, %v", raw, err)
	}
	_, err := p.Check(ctx, []byte(`{"strategy":"bad"}`))
	if err == nil || !strings.Contains(err.Error(), "PTQ can't test this strategy as written.") || !strings.Contains(err.Error(), "No entry rule") || !strings.Contains(err.Error(), "Unknown indicator vwap") {
		t.Errorf("a refused check's error is %v", err)
	}
	if err := p.KillSwitch(ctx); err != nil {
		t.Errorf("KillSwitch: %v", err)
	}
	if err := p.Disarm(ctx, "a/1"); err != nil {
		t.Errorf("Disarm: %v", err)
	}
	want := []Request{
		{Method: "GET", Path: "/api/ptq/status"}, {Method: "GET", Path: "/api/ptq/overview"},
		{Method: "POST", Path: "/api/ptq/check", Body: []byte(body)}, {Method: "POST", Path: "/api/ptq/check", Body: []byte(`{"strategy":"bad"}`)},
		{Method: "POST", Path: "/api/ptq/kill-switch", Body: []byte(`{}`)}, {Method: "POST", Path: "/api/ptq/arms/a%2F1/disarm", Body: []byte(`{}`)},
	}
	if len(*asked) != len(want) {
		t.Fatalf("%d requests, want %d: %+v", len(*asked), len(want), *asked)
	}
	for i, w := range want {
		if g := (*asked)[i]; g.Method != w.Method || g.Path != w.Path || string(g.Body) != string(w.Body) {
			t.Errorf("request %d is %s %s %s, want %s %s %s", i, g.Method, g.Path, g.Body, w.Method, w.Path, w.Body)
		}
	}
}

// A signal file goes to today's import route under its name, and the answer's strategy is the rules; bars
// go to theirs, and the answer's symbol is what they chart as. The live spread is GET /api/spread.
func TestImportsAndSpreadOverHTTP(t *testing.T) {
	c, asked := askedOf(func(r Request) (int, string) {
		switch {
		case strings.HasPrefix(r.Path, "/api/import/signal?"):
			return 200, `{"ok":true,"name":"MINE","id":"custom:signal-mine","file":"signal-mine.js","rows":2,"changes":1,"from":1,"to":2,"strategy":{"indicators":{"signal":{"id":"custom:signal-mine"}},"entryLong":[{"left":"signal","op":">","right":0}]}}`
		case strings.HasPrefix(r.Path, "/api/import/bars?"):
			return 200, `{"symbol":"CSV:MINE","tf":"1h","bars":2}`
		case strings.HasPrefix(r.Path, "/api/spread?"):
			return 200, `{"symbol":"BINANCE:BTCUSDT","bid":100,"ask":100.5,"spreadPct":0.4987,"source":"Binance"}`
		}
		return 403, `{"error":"Only the host can import a signal file, which becomes a custom indicator"}`
	})
	imp, ctx := c.Imports(), context.Background()
	rules, err := imp.Signal(ctx, "my file.csv", []byte("time,position\n1,1\n"))
	if err != nil || string(rules) != `{"indicators":{"signal":{"id":"custom:signal-mine"}},"entryLong":[{"left":"signal","op":">","right":0}]}` {
		t.Errorf("Signal is %s, %v", rules, err)
	}
	if symbol, err := imp.Bars(ctx, "mine.csv", []byte("time,close\n1,2\n")); err != nil || symbol != "CSV:MINE" {
		t.Errorf("Bars is %q, %v", symbol, err)
	}
	sp, err := c.Spread(ctx, "BINANCE:BTCUSDT")
	if err != nil || sp.Bid != 100 || sp.Ask != 100.5 || sp.SpreadPct != 0.4987 || sp.Source != "Binance" {
		t.Errorf("Spread is %+v, %v", sp, err)
	}
	got := *asked
	if len(got) != 3 || got[0].Method != "POST" || got[0].Path != "/api/import/signal?name=my+file.csv" || string(got[0].Body) != "time,position\n1,1\n" ||
		got[1].Path != "/api/import/bars?name=mine.csv" || got[2].Method != "GET" || got[2].Path != "/api/spread?symbol=BINANCE%3ABTCUSDT" {
		t.Errorf("the requests are %+v", got)
	}
}

// Several books are one GET /api/spread with symbols, answered by symbol, each with its error.
func TestSpreadsOfIsOneRequest(t *testing.T) {
	c, asked := askedOf(func(r Request) (int, string) {
		return 200, `{"BINANCE:BTCUSDT":{"symbol":"BINANCE:BTCUSDT","bid":100,"ask":100.5,"spreadPct":0.4987,"source":"Binance"},"US:AAPL":{"symbol":"","bid":0,"ask":0,"spreadPct":0,"source":"","error":"A live spread is only published for crypto"}}`
	})
	got, err := c.SpreadsOf(context.Background(), []string{"BINANCE:BTCUSDT", "US:AAPL"})
	if err != nil || got["BINANCE:BTCUSDT"].Ask != 100.5 || got["US:AAPL"].Err == "" {
		t.Errorf("SpreadsOf is %+v, %v", got, err)
	}
	if a := *asked; len(a) != 1 || a[0].Path != "/api/spread?symbols=BINANCE%3ABTCUSDT%2CUS%3AAAPL" {
		t.Errorf("the requests are %+v", a)
	}
}
