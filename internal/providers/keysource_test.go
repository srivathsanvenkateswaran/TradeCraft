package providers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/httpx"
)

// testKeys is a KeySource of made-up values, by "provider/field".
type testKeys map[string]string

func (k testKeys) Get(provider, field string) (string, string, bool) {
	v, ok := k[provider+"/"+field]
	return v, "store", ok
}

// withKeys has every provider read ks for a test, on a network that forgot everything.
func withKeys(t *testing.T, ks testKeys) {
	t.Helper()
	resetState()
	writeFeeds(t, nil)
	SetKeys(ks)
	t.Cleanup(func() { SetKeys(nil); resetState() })
}

// What was imported from feeds.json does in the store what it did in the file: the SIP feed, the live OANDA
// account, and Massive's free plan out of charts.
func TestImportKeepsFeedAndAccount(t *testing.T) {
	withKeys(t, testKeys{"alpaca/keyId": "id", "alpaca/secretKey": "made-up", "alpaca/feed": "sip",
		"massive/apiKey": "made-up", "massive/plan": "stocks-basic", "oanda/token": "made-up", "oanda/account": "live"})
	if got := alpacaName(feedConfig().alpaca); got != "Alpaca (SIP)" {
		t.Errorf("Alpaca is %q", got)
	}
	if got := oandaHost(feedConfig().oanda); got != oandaHosts["live"] {
		t.Errorf("OANDA's host is %q", got)
	}
	chain := ids(ChainFor(USStock, Bars, true))
	if chain[0] != "alpaca" || slices.Contains(chain, "massive") {
		t.Errorf("US stocks' chain is %v", chain)
	}
}

func TestAFeedsFileStillWorksAfterTheImport(t *testing.T) {
	withKeys(t, testKeys{"oanda/token": "stored"})
	writeFeeds(t, map[string]any{"oanda": map[string]string{"token": "in-the-file", "account": "live"},
		"alpaca": map[string]string{"keyId": "file-id", "secretKey": "file-secret"}})
	defer writeFeeds(t, nil)
	c := feedConfig()
	if c.oanda.Token != "stored" || c.oanda.Account != "" {
		t.Errorf("OANDA uses %+v, not the stored key and its own settings", c.oanda)
	}
	if c.alpaca == nil || c.alpaca.KeyID != "file-id" {
		t.Errorf("Alpaca doesn't use the file")
	}
	if v, from, ok := KeyValue("alpaca", "keyId"); v != "file-id" || from != "feeds.json" || !ok {
		t.Errorf("KeyValue: %q %q %v", v, from, ok)
	}
	if _, from, _ := KeyValue("oanda", "token"); from != "store" {
		t.Errorf("OANDA's token is from %q", from)
	}
}

// A key set since the last request is used by the next one, without a restart and whatever rested or was kept
// in memory because of the old one.
func TestANewKeyIsUsedAtOnce(t *testing.T) {
	ks := testKeys{}
	withKeys(t, ks)
	if hasOanda() {
		t.Fatal("OANDA counts as set")
	}
	restFor("oanda", "", time.Now().Add(time.Minute), "OANDA refused your key", 401)
	httpx.Cached(httpx.Shared, "candles:FX:EURUSD:1D:10", time.Hour, func() (int, error) { return 1, nil })
	ks["oanda/token"] = "made-up"
	KeyChanged("oanda")
	if !hasOanda() {
		t.Error("OANDA isn't used")
	}
	if _, resting := restOf("oanda", ""); resting {
		t.Error("the new key waits for the old one's rest")
	}
	if len(httpx.Shared.Keys()) != 0 {
		t.Errorf("still in memory: %v", httpx.Shared.Keys())
	}
}

func TestForgetRunsEveryHook(t *testing.T) {
	var ran []string
	undo := OnForget(func(p string) error { ran = append(ran, "a:"+p); return errors.New("disk full") })
	defer undo()
	undo2 := OnForget(func(p string) error { ran = append(ran, "b:"+p); return nil })
	defer undo2()
	if err := Forget("tiingo"); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Errorf("Forget: %v", err)
	}
	if !slices.Equal(ran, []string{"a:tiingo", "b:tiingo"}) {
		t.Errorf("ran %v", ran)
	}
}

// KeyState follows what the source answered, and what it says never has the key.
func TestKeyState(t *testing.T) {
	ks := testKeys{}
	withKeys(t, ks)
	state := func() string { return KeyStateOf(Lookup("oanda")).State }
	if state() != StateNotSet {
		t.Errorf("without a key: %s", state())
	}
	ks["oanda/token"] = "made-up-token-value"
	if state() != StateNotTested {
		t.Errorf("with a new key: %s", state())
	}
	code := 200
	setHandler(func(r *http.Request) (*http.Response, error) {
		return jsonResp(r, code, map[string]string{"errorMessage": "made-up-token-value isn't valid"}), nil
	})
	for _, c := range []struct {
		code int
		want string
	}{{200, StateWorks}, {401, StateRefused}, {429, StateResting}, {500, StateNotTested}} {
		code = c.code
		KeyChanged("oanda")
		err := ProbeKey(context.Background(), "oanda")
		if (err == nil) != (c.code == 200) {
			t.Errorf("%d: the probe said %v", c.code, err)
		}
		st := KeyStateOf(Lookup("oanda"))
		if st.State != c.want || (st.Message == "") != (c.code == 200) {
			t.Errorf("%d: %+v, want %s", c.code, st, c.want)
		}
		if b, _ := json.Marshal(st); strings.Contains(string(b), "made-up") {
			t.Errorf("%d: the state has the key: %s", c.code, b)
		}
	}
}
