package webclient

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"tradecraft/internal/paper"
)

// The page's paper account is the server's /api/paper routes: each call is one request with the route's
// method, path and body, answered with the account, and a refusal comes back in the server's words.
func TestTradingOverHTTP(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	c := serveFunc(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		asked = append(asked, r.Method+" "+r.URL.Path+" "+string(b))
		mu.Unlock()
		if strings.Contains(string(b), `"qty":0`) && r.URL.Path == "/api/paper/orders" {
			w.WriteHeader(400)
			io.WriteString(w, `{"error":"invalid order: the quantity must be more than 0"}`)
			return
		}
		io.WriteString(w, `{"initial":100000,"cash":99000,"feePct":0,"positions":{"US:AAPL":{"qty":10,"avg":100}},"orders":[],"history":[]}`)
	})
	tr := c.Trading()
	if c.Trading() != tr {
		t.Fatal("a client has one trading")
	}
	ctx := context.Background()
	px := 101.5
	a, err := tr.Account(ctx)
	if err != nil || a.Balance != 100000 || a.Positions["US:AAPL"].Qty != 10 {
		t.Fatalf("the account is %+v, %v", a, err)
	}
	tp, sl := 110.0, 95.0
	tr.Place(ctx, paper.Order{Symbol: "US:AAPL", Side: paper.Buy, Type: paper.Limit, Price: &px, Qty: 2, CID: "c1", Bracket: paper.Bracket{TakeProfit: &tp, StopLoss: &sl}})
	tr.Modify(ctx, "o 1", paper.Order{Price: &px})
	tr.Cancel(ctx, "o 1")
	tr.Close(ctx, "US:AAPL", 3)
	tr.Reverse(ctx, "US:AAPL")
	tr.Reset(ctx, 5000)
	tr.SetCommission(ctx, &paper.Commission{Kind: "percent", Value: 0.1})
	tr.SetCommission(ctx, nil)
	if _, err := tr.Place(ctx, paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Market}); err == nil || !strings.Contains(err.Error(), "the quantity must be more than 0") {
		t.Errorf("a refusal is answered %v", err)
	}
	want := []string{
		"GET /api/paper ",
		`POST /api/paper/orders {"id":"","symbol":"US:AAPL","side":"buy","type":"limit","price":101.5,"qty":2,"cid":"c1","takeProfit":110,"stopLoss":95}`,
		`PATCH /api/paper/orders/o 1 {"price":101.5}`,
		"DELETE /api/paper/orders/o 1 ",
		`POST /api/paper/positions/US:AAPL/close {"qty":3}`,
		"POST /api/paper/positions/US:AAPL/reverse ",
		`POST /api/paper/reset {"initial":5000}`,
		`POST /api/paper/commission {"kind":"percent","value":0.1}`,
		`POST /api/paper/commission {"kind":"none","value":0}`,
		`POST /api/paper/orders {"id":"","symbol":"X","side":"buy","type":"market","qty":0}`,
	}
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != len(want) {
		t.Fatalf("asked %q", asked)
	}
	for i := range want {
		if asked[i] != want[i] {
			t.Errorf("request %d was %q, want %q", i, asked[i], want[i])
		}
	}
}

// A "paper" event of the stream is a fill: everybody who listens gets the account as it is now with that
// execution. A change without a fill (an order cancelled on another surface) comes as the state's change
// of "paper", and tells the account with no execution.
func TestThePaperEventUpdates(t *testing.T) {
	c := serveFunc(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"initial":100000,"cash":98985,"feePct":0,"positions":{"US:AAPL":{"qty":10,"avg":101.5}},"orders":[],"history":[]}`)
	})
	tr := c.Trading()
	type told struct {
		cash float64
		ex   []paper.Execution
	}
	var got []told
	stop := tr.Changed(func(a paper.Account, ex []paper.Execution) { got = append(got, told{a.Balance, ex}) })
	c.PaperEvent([]byte(`{"time":1800000005000,"symbol":"US:AAPL","side":"buy","qty":10,"price":101.5,"fee":0,"realized":0,"note":"","delayed":true,"fresh":{"kind":"delayed","delay":900}}`))
	c.PaperEvent([]byte(`not json`))
	c.PaperChanged()
	stop()
	c.PaperChanged()
	if len(got) != 2 {
		t.Fatalf("told %d times: %+v", len(got), got)
	}
	if g := got[0]; g.cash != 100000 || len(g.ex) != 1 || g.ex[0].Symbol != "US:AAPL" || g.ex[0].Price != 101.5 || !g.ex[0].Delayed() {
		t.Errorf("the fill told %+v", g)
	}
	if g := got[1]; g.cash != 100000 || len(g.ex) != 0 {
		t.Errorf("the change told %+v", g)
	}
}
