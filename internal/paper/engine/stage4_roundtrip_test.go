package engine_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tradecraft/internal/hub"
	"tradecraft/internal/paper"
	"tradecraft/internal/series"
)

// The browser open and the server running, on one account: the order today's browser placed
// (web/test/stage4-roundtrip.test.mjs wrote its request to internal/state/testdata/stage4-from-browser.json),
// sent twice as a retry does, and an unpatched browser's write of a whole account that filled it itself. One
// crossing of the price is one execution, on the server, whatever repeats.
func TestNothingFillsTwice(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "state", "testdata", "stage4-from-browser.json"))
	if err != nil {
		t.Fatal(err)
	}
	var sent struct {
		PaperOrder json.RawMessage `json:"paperOrder"`
	}
	if err := json.Unmarshal(b, &sent); err != nil {
		t.Fatal(err)
	}
	var o paper.Order
	if err := json.Unmarshal(sent.PaperOrder, &o); err != nil {
		t.Fatal(err)
	}
	if o.Symbol != "NASDAQ:MSFT" || o.Type != paper.Limit || o.CID == "" {
		t.Fatalf("the browser's order: %+v", o)
	}
	r := newRig(t)
	r.src.set(o.Symbol, flat(t0, 400))
	for range 2 { // the browser's retry, with the same cid
		if _, err := r.e.Place(o); err != nil {
			t.Fatal(err)
		}
	}
	if a := r.saved(t); len(a.Orders) != 1 || a.Orders[0].CID != o.CID {
		t.Fatalf("the account's orders after a retried place: %+v", a.Orders)
	}

	// An unpatched browser filled the order itself and writes the whole account: refused.
	filled := `{"initial":100000,"cash":98815,"feePct":0,"positions":{"NASDAQ:MSFT":{"qty":3,"avg":395}},"orders":[],` +
		`"history":[{"time":1800000000,"symbol":"NASDAQ:MSFT","side":"buy","qty":3,"price":395,"fee":0,"realized":0,"note":"limit"}]}`
	if err := r.st.PatchFrom("http:page", "", map[string]json.RawMessage{"paper": json.RawMessage(filled)}); err == nil {
		t.Error("the unpatched browser's account was taken")
	}

	cross := bar(t0, 400, 400, 394, 396)
	r.feed.send(o.Symbol, hub.Update{Bars: []series.Candle{flat(t0, 400)}})
	r.feed.send(o.Symbol, hub.Update{Bars: []series.Candle{cross}})
	r.feed.send(o.Symbol, hub.Update{Bars: []series.Candle{cross}}) // the same update again
	r.feed.send(o.Symbol, hub.Update{Bars: []series.Candle{bar(t0, 400, 400, 390, 391)}})
	if ex := r.executions(); len(ex) != 1 || ex[0].Price != 395 || ex[0].Qty != 3 {
		t.Fatalf("executions %+v", ex)
	}
	a := r.saved(t)
	if len(a.History) != 1 || a.Positions[o.Symbol].Qty != 3 || len(a.Orders) != 0 {
		t.Errorf("the account: %d executions, %v held, %d orders", len(a.History), a.Positions[o.Symbol].Qty, len(a.Orders))
	}
}
