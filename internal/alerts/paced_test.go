package alerts_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
)

// paired is whether a's saved copy has the mark of a paired browser.
func paired(m *alerts.Manager, a *backtest.Object) bool {
	for _, x := range m.List() {
		if id(x) == id(a) {
			return backtest.Prop(x, "pairedEdit") == true
		}
	}
	return false
}

// The alerts that a paired browser made or edited share a pace of their own for an address, so that they can't
// hold back the owner's alerts to it.
func TestAPairedBrowsersAlertsHaveTheirOwnPace(t *testing.T) {
	m := setup(t)
	now := time.Unix(1_800_000_000, 0)
	m.Now = func() time.Time { return now }
	var got atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got.Add(1) }))
	defer srv.Close()
	rule := `"symbol":"X","tf":"1D","left":"close","op":">","right":1,"trigger":"oncePerBar","webhook":"` + srv.URL + `/hook"`
	theirs := add(t, m, `{`+rule+`}`)
	if _, err := m.UpdateAs(id(theirs), obj(t, `{"message":"from the tablet"}`), alerts.Paired); err != nil {
		t.Fatal(err)
	}
	if !paired(m, theirs) {
		t.Fatal("a paired browser's edit has no mark")
	}
	if _, err := m.UpdateAs(id(theirs), obj(t, `{"pairedEdit":false,"message":"again"}`), alerts.Paired); err != nil || !paired(m, theirs) {
		t.Errorf("a paired browser took the mark off (%v)", err)
	}
	made, err := m.AddAs(obj(t, `{`+rule+`,"pairedEdit":false}`), alerts.Paired)
	if err != nil || !paired(m, made) {
		t.Errorf("a paired browser's new alert has no mark (%v)", err)
	}
	m.Remove(id(made))
	fire := func(a *backtest.Object) string {
		t.Helper()
		if _, err := m.UpdateAs(id(a), obj(t, `{"lastBar":null}`), alerts.Paired); err != nil {
			t.Fatal(err)
		}
		evaluate(t, m)
		v, _ := firedFor(m, a)[0].Get("webhook")
		return v.(string)
	}
	for range 160 {
		fire(theirs)
	}
	if v := fire(theirs); v != "held back" {
		t.Fatalf("the paired browser's alert wasn't held back: %q", v)
	}
	m.Update(id(theirs), obj(t, `{"active":false}`))
	mine := add(t, m, `{`+rule+`}`)
	evaluate(t, m)
	if v, _ := firedFor(m, mine)[0].Get("webhook"); v != "sent" {
		t.Errorf("the owner's alert: %q", v)
	}
	if got.Load() != 151 {
		t.Errorf("%d were sent", got.Load())
	}

	// The owner switching it on or off leaves the mark; another edit of the owner's takes it off.
	if m.Update(id(theirs), obj(t, `{"active":true,"lastBar":null,"lastBars":{}}`)); !paired(m, theirs) {
		t.Error("switching it on took the mark off")
	}
	if m.Update(id(theirs), obj(t, `{"message":"mine now"}`)); paired(m, theirs) {
		t.Error("the owner's edit left the mark")
	}
}

// Why a webhook is held back is in the server's log as well, once each time it begins to be.
func TestAHeldBackWebhookIsLogged(t *testing.T) {
	out := logged(t)
	m := setup(t)
	now := time.Unix(1_800_000_000, 0)
	m.Now = func() time.Time { return now }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	a := add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"trigger":"oncePerBar","webhook":"`+srv.URL+`/secret-path"}`)
	flood := func() {
		for range 170 {
			m.Update(id(a), obj(t, `{"lastBar":null}`))
			evaluate(t, m)
		}
	}
	flood()
	if n := strings.Count(out.String(), "held back"); n != 1 {
		t.Errorf("logged %d times: %s", n, out)
	}
	if strings.Contains(out.String(), "secret-path") || !strings.Contains(out.String(), "127.0.0.1") {
		t.Errorf("the log names the address's path, or not its host: %s", out)
	}
	now = now.Add(time.Hour)
	flood()
	if n := strings.Count(out.String(), "held back"); n != 2 {
		t.Errorf("the second stretch: logged %d times in all", n)
	}
}

// An alert is up to 64 KB when it is made or edited. A saved one that is larger loads, runs, and can be stopped,
// shortened and deleted.
func TestAnAlertHasASize(t *testing.T) {
	m := setup(t)
	big := strings.Repeat("x", 70_000)
	if _, err := m.Add(obj(t, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"indicators":{"x":{"id":"sma","note":"`+big+`"}}}`)); err == nil || !strings.Contains(err.Error(), "KB") {
		t.Errorf("a new one: %.80v", err)
	}
	a := add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"indicators":{"x":{"id":"sma","note":"`+big[:60_000]+`"}}}`)
	if _, err := m.Update(id(a), obj(t, `{"more":"`+big[:10_000]+`"}`)); err == nil || !strings.Contains(err.Error(), "KB") {
		t.Errorf("an edit past it: %.80v", err)
	}
	saved := `[{"id":"a","symbol":"X","tf":"1D","left":"close","op":">","right":1,"trigger":"oncePerBar","active":true,"extra":"` + big + `"}]`
	if err := os.WriteFile(store.Path("alerts"), []byte(saved), 0o600); err != nil {
		t.Fatal(err)
	}
	m.Load()
	evaluate(t, m)
	if len(m.History()) != 1 {
		t.Error("the saved one didn't run")
	}
	if _, err := m.Update("a", obj(t, `{"active":false,"lastBar":null,"lastBars":{}}`)); err != nil {
		t.Errorf("stopping it: %.80v", err)
	}
	if _, err := m.Update("a", obj(t, `{"active":false,"lastBars":{"X":"`+big[:5000]+`"}}`)); err == nil {
		t.Error("growing it along with stopping it")
	}
	if _, err := m.Update("a", obj(t, `{"extra":"`+big[:66_000]+`"}`)); err != nil {
		t.Errorf("shortening it: %.80v", err)
	}
	if _, err := m.Update("a", obj(t, `{"extra":"`+big+`"}`)); err == nil {
		t.Error("making it larger again")
	}
	if err := m.Remove("a"); err != nil || len(m.List()) != 0 {
		t.Errorf("deleting it: %v", err)
	}
}

// Discord takes up to 2,000 characters, which a cut at a character's edge keeps to. hooks.slack-gov.com is Slack.
func TestWhereAMessageGoes(t *testing.T) {
	for _, text := range []string{strings.Repeat("ä", 2500), strings.Repeat("😀", 1500), "a" + strings.Repeat("😀", 1000)} {
		body, err := alerts.WebhookBody("https://discord.com/api/webhooks/1/x", text, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		c := backtest.String(backtest.Prop(body, "content"))
		if n := len(utf16.Encode([]rune(c))); n > 2000 || n < 1990 || !utf8.ValidString(c) || !strings.HasSuffix(c, "…") {
			t.Errorf("%d units, valid %v: %.20q…", n, utf8.ValidString(c), c[max(0, len(c)-12):])
		}
	}
	if body, _ := alerts.WebhookBody("https://discord.com/api/webhooks/1/x", "short", nil, nil); backtest.Prop(body, "content") != "short" {
		t.Error("a short message changed")
	}
	body, _ := alerts.WebhookBody("https://hooks.slack-gov.com/services/T/B/x", "<b> & @here", nil, nil)
	if got, _ := backtest.Marshal(body); string(got) != `{"text":"&lt;b&gt; &amp; @here"}` {
		t.Errorf("Slack for government: %s", got)
	}
}

// A watchlist that grows, which a paired browser can make it do through the saved state, doesn't hold back the
// owner's other alerts to the same address: watchlist alerts have a pace of their own.
func TestAWatchlistCantHoldBackOtherAlerts(t *testing.T) {
	m := setup(t)
	now := time.Unix(1_800_000_000, 0)
	m.Now = func() time.Time { return now }
	st, err := state.Open(store.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	m.UseState(st)
	var got atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got.Add(1) }))
	defer srv.Close()
	hook := `"trigger":"oncePerBar","webhook":"` + srv.URL + `/hook"`
	add(t, m, `{"watchlist":"Long","tf":"1D","left":"close","op":">","right":1,`+hook+`}`)
	mine := add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,`+hook+`}`)
	var symbols []string
	for i := range 200 {
		symbols = append(symbols, fmt.Sprintf("%q", fmt.Sprint("S", i)))
	}
	saveLists(t, st, `{"Long":[`+strings.Join(symbols, ",")+`]}`)
	evaluate(t, m)
	if v, _ := firedFor(m, mine)[0].Get("webhook"); v != "sent" {
		t.Errorf("the owner's alert beside a long watchlist: %q", v)
	}
	if got.Load() != 151 {
		t.Errorf("%d were sent, %d fired", got.Load(), len(m.History()))
	}
}

// A paired browser that only stops or restarts the owner's alert doesn't move it into the paired browsers' pace.
func TestAPairedStopLeavesTheOwnersAlert(t *testing.T) {
	m := setup(t)
	a := add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1}`)
	for _, patch := range []string{`{"active":false,"lastBar":null,"lastBars":{}}`, `{"active":true}`} {
		if _, err := m.UpdateAs(id(a), obj(t, patch), alerts.Paired); err != nil || paired(m, a) {
			t.Errorf("%s: marked %v (%v)", patch, paired(m, a), err)
		}
	}
	m.UpdateAs(id(a), obj(t, `{"message":"theirs"}`), alerts.Paired)
	if m.UpdateAs(id(a), obj(t, `{"active":false}`), alerts.Paired); !paired(m, a) {
		t.Error("a paired browser's stop took the mark off")
	}
}

// lastBars, which the server writes itself, one key for each symbol of a watchlist, doesn't count towards the
// size; a patch can only empty it.
func TestLastBarsAreTheServers(t *testing.T) {
	m := setup(t)
	var last []string
	for i := range 4000 {
		last = append(last, fmt.Sprintf(`"SYMBOL%d":1800000000`, i))
	}
	saved := `[{"id":"a","watchlist":"Long","tf":"1D","left":"close","op":">","right":1,"trigger":"oncePerBarClose","active":true,"lastBars":{` + strings.Join(last, ",") + `}}]`
	if err := os.WriteFile(store.Path("alerts"), []byte(saved), 0o600); err != nil {
		t.Fatal(err)
	}
	m.Load()
	if _, err := m.Update("a", obj(t, `{"message":"long list"}`)); err != nil {
		t.Errorf("an edit of an alert with a long lastBars: %.80v", err)
	}
	big := strings.Repeat("x", 100_000)
	for _, by := range []alerts.Sender{alerts.Host, alerts.Paired} {
		for _, v := range []string{`{"X":1}`, `"` + big + `"`, `["` + big + `"]`, `1e300`, `true`} {
			if _, err := m.UpdateAs("a", obj(t, `{"lastBars":`+v+`}`), by); err == nil {
				t.Errorf("%v set lastBars to %.20s", by, v)
			}
		}
	}
	for _, v := range []string{`{}`, `null`} {
		if _, err := m.Update("a", obj(t, `{"lastBars":`+v+`}`)); err != nil {
			t.Errorf("lastBars %s: %v", v, err)
		}
	}
}

type answer func(*http.Request) (*http.Response, error)

func (f answer) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The server's log names a webhook by its scheme and the last two labels of its host: some services have the
// secret in the rest.
func TestTheLogNamesOnlyTheDomain(t *testing.T) {
	out := logged(t)
	m := setup(t)
	m.Client = &http.Client{Transport: answer(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: http.NoBody, Request: r}, nil
	})}
	a := add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"trigger":"oncePerBar","webhook":"https://eo1a2b3c4secret.m.pipedream.net/p"}`)
	for range 152 {
		m.Update(id(a), obj(t, `{"lastBar":null}`))
		evaluate(t, m)
	}
	if s := out.String(); strings.Contains(s, "eo1a2b3c4secret") || !strings.Contains(s, "pipedream.net") {
		t.Errorf("the log: %s", s)
	}
}
