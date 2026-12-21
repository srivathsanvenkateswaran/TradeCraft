package server_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func statePaper(t *testing.T, do func(method, path, body string) (int, []byte)) string {
	t.Helper()
	_, b := do("GET", "/api/state?keys=paper", "")
	var s map[string]json.RawMessage
	json.Unmarshal(b, &s)
	return string(s["paper"])
}

func TestARetriedPlaceIsOneOrderThroughTheRoute(t *testing.T) {
	_, do := testServer(t)
	body := `{"symbol":"US:AAPL","side":"buy","type":"limit","price":1,"qty":1,"cid":"c-1"}`
	st1, b1 := do("POST", "/api/paper/orders", body)
	st2, b2 := do("POST", "/api/paper/orders", body)
	if st1 != 200 || st2 != 200 {
		t.Fatalf("%d %s / %d %s", st1, b1, st2, b2)
	}
	if string(b1) != string(b2) {
		t.Errorf("the answers differ:\n%s\n%s", b1, b2)
	}
	var a struct{ Orders []map[string]any }
	json.Unmarshal(b2, &a)
	if len(a.Orders) != 1 || a.Orders[0]["cid"] != "c-1" {
		t.Errorf("orders %v", a.Orders)
	}
}

func TestPaperRoutes(t *testing.T) {
	_, do := testServer(t)
	if st, b := do("GET", "/api/paper", ""); st != 200 || !strings.Contains(string(b), `"balance":100000`) {
		t.Fatalf("%d %s", st, b)
	}
	st, b := do("POST", "/api/paper/orders", `{"symbol":"US:AAPL","side":"buy","type":"limit","price":1,"qty":1}`)
	var a struct {
		Orders    []struct{ ID string }
		Positions map[string]struct{ Qty float64 }
	}
	json.Unmarshal(b, &a)
	if st != 200 || len(a.Orders) != 1 {
		t.Fatalf("place: %d %s", st, b)
	}
	id := a.Orders[0].ID
	if st, b := do("PATCH", "/api/paper/orders/"+id, `{"price":2}`); st != 200 || !strings.Contains(string(b), `"price":2`) {
		t.Errorf("modify: %d %s", st, b)
	}
	// The order goes; the Activity log still names it, in TradingView's sentence.
	if st, b := do("DELETE", "/api/paper/orders/"+id, ""); st != 200 || !strings.Contains(string(b), `"orders":[]`) ||
		!strings.Contains(string(b), `"text":"Order `+id+` successfully cancelled"`) {
		t.Errorf("cancel: %d %s", st, b)
	}
	if st, b := do("DELETE", "/api/paper/orders/none", ""); st != 400 {
		t.Errorf("cancel of none: %d %s", st, b)
	}
	// The market orders are on a market without pre- and post-market hours: a US stock's waits for its session's
	// trade (engine.priceOf), which the offline fixtures, daily bars, never have.
	if st, b := do("POST", "/api/paper/orders", `{"symbol":"FX:EURUSD","side":"buy","type":"market","qty":1e9}`); st != 400 {
		t.Errorf("over the buying power: %d %s", st, b)
	}
	if st, b := do("POST", "/api/paper/orders", `{"symbol":"FX:EURUSD","side":"buy","type":"market","qty":2}`); st != 200 || !strings.Contains(string(b), `"FX:EURUSD":{"qty":2`) {
		t.Fatalf("market: %d %s", st, b)
	}
	// The position's exits, TradingView's modify_position: both set, one moved and the other cancelled, and
	// a level the price has reached refused. The test's price for every symbol is its source's last close.
	last := 0.0
	{
		var acct struct {
			History []struct{ Price float64 }
		}
		_, b := do("GET", "/api/paper", "")
		json.Unmarshal(b, &acct)
		last = acct.History[0].Price
	}
	if st, b := do("POST", "/api/paper/positions/FX:EURUSD/exits", fmt.Sprintf(`{"takeProfit":%v,"stopLoss":%v}`, last*2, last/2)); st != 200 ||
		!strings.Contains(string(b), `"note":"take profit"`) || !strings.Contains(string(b), `"note":"stop loss"`) ||
		!strings.Contains(string(b), "Modify position for symbol FX:EURUSD with SL ") {
		t.Fatalf("exits: %d %s", st, b)
	}
	if st, b := do("POST", "/api/paper/positions/FX:EURUSD/exits", fmt.Sprintf(`{"takeProfit":%v}`, last*3)); st != 200 ||
		strings.Contains(string(b), `"note":"stop loss"`) || !strings.Contains(string(b), fmt.Sprintf(`"price":%v`, last*3)) {
		t.Errorf("exits moved and cancelled: %d %s", st, b)
	}
	if st, b := do("POST", "/api/paper/positions/FX:EURUSD/exits", fmt.Sprintf(`{"takeProfit":%v}`, last/2)); st != 400 || !strings.Contains(string(b), "take profit must be above") {
		t.Errorf("a take profit under the price: %d %s", st, b)
	}
	if st, b := do("POST", "/api/paper/positions/US:MSFT/exits", `{"takeProfit":1}`); st != 400 {
		t.Errorf("exits of no position: %d %s", st, b)
	}
	if st, b := do("POST", "/api/paper/positions/FX:EURUSD/exits", `{}`); st != 200 || !strings.Contains(string(b), `"orders":[]`) {
		t.Errorf("exits taken off: %d %s", st, b)
	}
	// A group: the entry and its waiting brackets move by as much.
	st, b = do("POST", "/api/paper/orders", fmt.Sprintf(`{"symbol":"US:MSFT","side":"buy","type":"limit","price":%v,"qty":1,"takeProfit":%v,"stopLoss":%v}`, 10.0, 12.0, 9.0))
	var g struct{ Orders []struct{ ID string } }
	json.Unmarshal(b, &g)
	if st != 200 || len(g.Orders) != 3 {
		t.Fatalf("a bracketed limit: %d %s", st, b)
	}
	if st, b := do("POST", "/api/paper/orders/"+g.Orders[0].ID+"/group", `{"price":8}`); st != 200 || !strings.Contains(string(b), `"price":8,`) ||
		!strings.Contains(string(b), `"price":10,`) || !strings.Contains(string(b), `"price":7,`) {
		t.Errorf("group: %d %s", st, b)
	}
	if st, b := do("POST", "/api/paper/orders/none/group", `{"price":8}`); st != 400 {
		t.Errorf("group of none: %d %s", st, b)
	}
	do("DELETE", "/api/paper/orders/"+g.Orders[0].ID, "")
	if st, b := do("POST", "/api/paper/positions/FX:EURUSD/reverse", ""); st != 200 || !strings.Contains(string(b), `"FX:EURUSD":{"qty":-2`) {
		t.Errorf("reverse: %d %s", st, b)
	}
	if st, b := do("POST", "/api/paper/positions/FX:EURUSD/close", `{"qty":1}`); st != 200 || !strings.Contains(string(b), `"FX:EURUSD":{"qty":-1`) {
		t.Errorf("close 1: %d %s", st, b)
	}
	if st, b := do("POST", "/api/paper/positions/FX:EURUSD/close", `{}`); st != 200 || strings.Contains(string(b), `"FX:EURUSD":{`) {
		t.Errorf("close all: %d %s", st, b)
	}
	if st, b := do("POST", "/api/paper/reset", `{"initial":5000}`); st != 200 || !strings.Contains(string(b), `"balance":5000`) || strings.Contains(string(b), `"history":[{`) {
		t.Errorf("reset: %d %s", st, b)
	}
	if p := statePaper(t, do); !strings.Contains(p, `"initial":5000`) {
		t.Errorf("the state's paper: %s", p)
	}
}

func TestAMixedPatchKeepsItsOtherKeys(t *testing.T) {
	_, do := testServer(t)
	do("POST", "/api/paper/reset", `{"initial":1000}`)
	before := statePaper(t, do)
	st, b := do("PATCH", "/api/state", `{"watchlists":{"Main":["US:AAPL"]},"paper":{"initial":1,"cash":1,"feePct":0,"positions":{},"orders":[],"history":[]}}`)
	if st != 200 || !strings.Contains(string(b), `"ignored":["paper"]`) {
		t.Fatalf("%d %s", st, b)
	}
	if p := statePaper(t, do); p != before {
		t.Errorf("paper changed: %s", p)
	}
	if _, b := do("GET", "/api/state?keys=watchlists", ""); !strings.Contains(string(b), `"Main":["US:AAPL"]`) {
		t.Errorf("watchlists: %s", b)
	}
}

func TestAnUnchangedPaperPasses(t *testing.T) {
	_, do := testServer(t)
	do("POST", "/api/paper/reset", `{"initial":1000}`)
	p := statePaper(t, do)
	if st, b := do("PATCH", "/api/state", `{"paper":`+p+`}`); st != 200 || strings.Contains(string(b), "ignored") {
		t.Errorf("%d %s", st, b)
	}
	if st, b := do("PUT", "/api/state", `{"settings":{"theme":"light"},"paper":`+p+`}`); st != 200 || strings.Contains(string(b), "ignored") {
		t.Errorf("%d %s", st, b)
	}
}

func TestAnUnpatchedBrowsersPaperWriteIsRefused(t *testing.T) {
	_, do := testServer(t)
	do("POST", "/api/paper/reset", `{"initial":1000}`)
	before := statePaper(t, do)
	for _, method := range []string{"PATCH", "PUT"} {
		st, b := do(method, "/api/state", `{"paper":{"initial":100000,"cash":90000,"feePct":0.05,"positions":{"X":{"qty":1,"avg":10000}},"orders":[],"history":[]}}`)
		var e struct {
			Error string
			Paper bool
		}
		json.Unmarshal(b, &e)
		if st != 409 || !e.Paper || e.Error == "" {
			t.Errorf("%s: %d %s", method, st, b)
		}
	}
	if p := statePaper(t, do); p != before {
		t.Errorf("paper changed: %s", p)
	}
}

func TestOtherKeysStillPatch(t *testing.T) {
	_, do := testServer(t)
	if st, b := do("PATCH", "/api/state", `{"watchlists":{"Main":["US:MSFT"]}}`); st != 200 || string(b) != `{"ok":true}` {
		t.Errorf("%d %s", st, b)
	}
	if st, b := do("PATCH", "/api/state", `{"replayPaper":{"cash":3}}`); st != 200 {
		t.Errorf("the replay account stays the browser's: %d %s", st, b)
	}
}

func TestThePaperEventCarriesTheExecution(t *testing.T) {
	srv, do := testServer(t)
	res, err := http.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := make(chan string, 64)
	go func() {
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()
	if st, b := do("POST", "/api/paper/orders", `{"symbol":"FX:EURUSD","side":"buy","type":"market","qty":1,"cid":"ev"}`); st != 200 {
		t.Fatalf("%d %s", st, b)
	}
	var typ string
	for {
		select {
		case l := <-lines:
			if strings.HasPrefix(l, "event: ") {
				typ = strings.TrimPrefix(l, "event: ")
			}
			if typ == "paper" && strings.HasPrefix(l, "data: ") {
				if !strings.Contains(l, `"symbol":"FX:EURUSD"`) || !strings.Contains(l, `"cid":"ev"`) || !strings.Contains(l, `"qty":1`) {
					t.Errorf("the event: %s", l)
				}
				return
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no paper event")
		}
	}
}

// Commission Settings over HTTP: set, refused when it isn't one, and taken away with none.
func TestThePaperCommissionRoute(t *testing.T) {
	_, do := testServer(t)
	if st, b := do("POST", "/api/paper/commission", `{"kind":"fixed","value":1.5}`); st != 200 || !strings.Contains(string(b), `"commission":{"kind":"fixed","value":1.5}`) {
		t.Fatalf("set: %d %s", st, b)
	}
	if st, b := do("POST", "/api/paper/commission", `{"kind":"tips","value":1}`); st != 400 {
		t.Errorf("an unknown kind: %d %s", st, b)
	}
	if st, b := do("POST", "/api/paper/commission", `{"kind":"none"}`); st != 200 || strings.Contains(string(b), `"commission"`) {
		t.Errorf("none: %d %s", st, b)
	}
}
