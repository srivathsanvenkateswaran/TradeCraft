package shell

import (
	"context"
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/market"
	"tradecraft/internal/state"
)

// fakeSources is a SourcesData that answers from its fields and writes down what it was asked.
type fakeSources struct {
	mu       sync.Mutex
	rows     []market.SourceRow
	host     bool
	backend  string
	code     string
	expires  time.Time
	browsers []market.PairedBrowser
	noPair   bool // Pairing answers an error, as to a browser on another machine
	calls    []string
	set      func(id string, fields map[string]string) (market.SourceRow, error)
	test     func(id string) (market.SourceRow, error)
	login    func(id, paste string) (string, market.SourceRow, error)
}

func (f *fakeSources) note(format string, args ...any) {
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
}

// called is the calls so far that start with prefix.
func (f *fakeSources) called(prefix string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeSources) row(id string) *market.SourceRow {
	for i := range f.rows {
		if f.rows[i].ID == id {
			return &f.rows[i]
		}
	}
	return nil
}

// copyRow is r with fields of its own: the shell reads an answer while the fake changes its rows.
func copyRow(r market.SourceRow) market.SourceRow {
	r.Fields = slices.Clone(r.Fields)
	return r
}

func (f *fakeSources) Rows(context.Context) ([]market.SourceRow, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.note("rows")
	out := make([]market.SourceRow, len(f.rows))
	for i, r := range f.rows {
		out[i] = copyRow(r)
	}
	return out, f.host, nil
}

func (f *fakeSources) Backend(context.Context) (string, error) { return f.backend, nil }

func (f *fakeSources) Set(_ context.Context, id string, fields map[string]string) (market.SourceRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	names := make([]string, 0, len(fields))
	for k, v := range fields {
		names = append(names, k+"="+v)
	}
	slices.Sort(names)
	f.note("set %s %s", id, strings.Join(names, " "))
	if f.set != nil {
		r, err := f.set(id, fields)
		if err == nil {
			*f.row(id) = copyRow(r)
		}
		return r, err
	}
	r := f.row(id)
	r.State = "works"
	r.Fields = slices.Clone(r.Fields) // an answer the shell holds keeps its own
	for i := range r.Fields {
		if v, ok := fields[r.Fields[i].Name]; ok {
			r.Fields[i].Masked, r.Fields[i].From = "••••"+v[max(0, len(v)-4):], "store"
		}
	}
	return copyRow(*r), nil
}

func (f *fakeSources) Test(_ context.Context, id string) (market.SourceRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.note("test %s", id)
	if f.test != nil {
		r, err := f.test(id)
		if err == nil {
			*f.row(id) = copyRow(r)
		}
		return r, err
	}
	return copyRow(*f.row(id)), nil
}

func (f *fakeSources) Remove(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.note("remove %s", id)
	r := f.row(id)
	r.State = "not-set"
	r.Fields = slices.Clone(r.Fields) // an answer the shell holds keeps its own
	for i := range r.Fields {
		r.Fields[i].Masked, r.Fields[i].From = "", ""
	}
	return nil
}

func (f *fakeSources) Login(_ context.Context, id, paste string) (string, market.SourceRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.note("login %s %q", id, paste)
	if f.login != nil {
		return f.login(id, paste)
	}
	return "", copyRow(*f.row(id)), nil
}

func (f *fakeSources) SetContact(_ context.Context, contact string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.note("contact %q", contact)
	r := f.row("sec")
	r.Fields = slices.Clone(r.Fields) // an answer the shell holds keeps its own
	r.State, r.Fields[0].Masked, r.Fields[0].From = "works", contact, "store"
	if contact == "" {
		r.State, r.Fields[0].From = "not-set", ""
	}
	return nil
}

func (f *fakeSources) Pairing(context.Context) (string, time.Time, []market.PairedBrowser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.noPair {
		return "", time.Time{}, nil, errors.New("Pairing is managed on the host")
	}
	return f.code, f.expires, slices.Clone(f.browsers), nil
}

func (f *fakeSources) Revoke(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.note("revoke %s", id)
	f.browsers = slices.DeleteFunc(f.browsers, func(b market.PairedBrowser) bool { return b.ID == id })
	return nil
}

// fredNotice is the data design's sentence, which FRED's terms ask for as it is.
const fredNotice = "This product uses the FRED® API but is not endorsed or certified by the Federal Reserve Bank of St. Louis."

// someSources is the rows the server gives (internal/server/sources.go), in the data design's groups, with
// Alpaca's key set and working and the others not set.
func someSources() *fakeSources {
	secret := func(name, label string) market.SourceField {
		return market.SourceField{Name: name, Label: label, Secret: true, Env: "TC_KEY_X_" + strings.ToUpper(name)}
	}
	day := []market.SourceLimit{{N: 1000, Per: 86400, What: "requests"}}
	upstoxUntil := testStart.Add(-time.Hour)
	return &fakeSources{host: true, backend: "keychain", rows: []market.SourceRow{
		{ID: "alpaca", Name: "Alpaca", Group: "us-stock", Adds: "Live IEX prices, 1m history since 2016, options", SignUp: "https://alpaca.example/signup",
			State: "works", Fields: []market.SourceField{
				{Name: "keyId", Label: "API key ID", Masked: "PK••••••••3F2Q", From: "store"},
				{Name: "secretKey", Label: "Secret key", Secret: true, Masked: "ab••••••••wxyz", From: "store"},
				{Name: "feed", Label: "Feed (sip is Alpaca's paid plan)", Options: []string{"iex", "sip"}, Masked: "iex", From: "store"}}},
		{ID: "massive", Name: "Massive", Group: "us-stock", Adds: "End-of-day bars for every US stock", State: "not-set",
			Fields: []market.SourceField{secret("apiKey", "API key")}},
		{ID: "finnhub", Name: "Finnhub", Group: "us-stock", Adds: "Live quotes, news, earnings, fundamentals", SignUp: "https://finnhub.example/register",
			State: "not-set", PersonalOnly: true, PerKey: true, Fields: []market.SourceField{secret("key", "API key")}},
		{ID: "tiingo", Name: "Tiingo", Group: "us-stock", Adds: "30 years of daily bars, filled in the background", State: "works", PersonalOnly: true,
			Usage:  market.SourceUsage{Today: 312, Month: 4100, Limits: day},
			Fields: []market.SourceField{{Name: "token", Label: "API token", Secret: true, Masked: "ti••••••••9k2p", From: "store"}}},
		{ID: "upstox", Name: "Upstox", Group: "in-stock", Adds: "Live NSE/BSE, F&O, history since 2000", State: "expired", PersonalOnly: true,
			Message: "Log in to Upstox again: its login ends every day at 03:30",
			Login:   &market.SourceLogin{Kind: "browser", Redirect: "http://127.0.0.1:3790/oauth/upstox", Expires: &upstoxUntil},
			Fields: []market.SourceField{{Name: "api_key", Label: "API key", Masked: "up••••••••1234", From: "store"},
				{Name: "api_secret", Label: "API secret", Secret: true, Masked: "••••••••", From: "store"}}},
		{ID: "angelone", Name: "Angel One", Group: "in-stock", Adds: "Live NSE/BSE through your Angel One account", State: "expired", PersonalOnly: true,
			Login: &market.SourceLogin{Kind: "code"},
			Fields: []market.SourceField{{Name: "apiKey", Label: "API key", Secret: true, Masked: "an••••••••5678", From: "store"},
				{Name: "clientCode", Label: "Client code", Masked: "A1234567", From: "store"}}},
		{ID: "oanda", Name: "OANDA", Group: "forex", Adds: "Live forex and metals from your OANDA account", State: "not-set",
			Fields: []market.SourceField{secret("token", "Personal access token")}},
		{ID: "coingecko", Name: "CoinGecko", Group: "crypto", Adds: "Market caps, supply and the crypto heatmap", State: "not-set",
			Attribution: "Data provided by CoinGecko", Fields: []market.SourceField{secret("key", "Demo API key")}},
		{ID: "fred", Name: "FRED", Group: "economics", Adds: "US economic series and release dates", State: "not-set",
			Attribution: fredNotice, Fields: []market.SourceField{secret("key", "API key")}},
		{ID: "fmp", Name: "FMP", Group: "economics", Adds: "Fundamentals when the SEC has none", State: "not-set", PersonalOnly: true,
			Fields: []market.SourceField{secret("apiKey", "API key")}},
		{ID: "sec", Name: "SEC EDGAR", Group: "economics", Adds: "Company filings and financial statements", State: "not-set",
			Fields: []market.SourceField{{Name: "contact", Label: "Your contact for the SEC (an email address)"}}},
	}}
}

// dataShell is a shell with src for its sources and the Settings dialog open on Data, its rows read.
func dataShell(t *testing.T, src *fakeSources, setup func(*Config)) *testShell {
	t.Helper()
	ts := openTestShellWith(t, "", &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) {
		c.Sources = src
		if setup != nil {
			setup(c)
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.openSettingsOn(dataSection)
	ts.settleData(t)
	return ts
}

// settleData draws frames until the Data section waits for nothing it asked for.
func (ts *testShell) settleData(t *testing.T) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); ; {
		ts.w.Frame()
		if ts.sources.idle() {
			ts.w.Frame()
			return
		}
		if time.Now().After(end) {
			t.Fatal("the Data section is still waiting for an answer")
		}
		time.Sleep(time.Millisecond)
	}
}

// showRow scrolls the section to a provider's row and returns where the row is in the window.
func (ts *testShell) showRow(t *testing.T, id string) image.Rectangle {
	t.Helper()
	ts.openDataSettings(id)
	ts.w.Frame()
	ts.w.Frame()
	r, ok := ts.sources.rowRect(ts.Shell, id)
	if !ok {
		t.Fatalf("Settings › Data has no row for %s", id)
	}
	return r
}

// pressIn clicks the button called name inside r.
func pressIn(t *testing.T, ts *testShell, r image.Rectangle, name string) {
	t.Helper()
	b, ok := ts.w.FindButtonIn(name, r)
	if !ok {
		t.Fatalf("there is no button %q in %v", name, r)
	}
	ts.w.Click(float32(b.Min.X+b.Max.X)/2, float32(b.Min.Y+b.Max.Y)/2)
}

// typeAt types text into the field of the row r's line called label: the field ends at the row's right edge.
func typeAt(t *testing.T, ts *testShell, r image.Rectangle, label, text string) {
	t.Helper()
	l, ok := findIn(ts.w, r, label)
	if !ok {
		t.Fatalf("no line %q in %v among %v", label, r, textsIn(ts.w, r))
	}
	ts.w.Click(float32(r.Max.X-30), float32(l.Min.Y+l.Max.Y)/2)
	ts.w.Frame()
	ts.w.Press("A", key.ModShortcut)
	ts.w.Type(text)
	ts.w.Frame()
}

func textsIn(w *kittest.Window, r image.Rectangle) (out []string) {
	for _, x := range w.Texts() {
		if x.Bounds.In(r) {
			out = append(out, x.Text)
		}
	}
	return out
}

// has is whether r holds a text that is exactly text, and hasPart one that contains it.
func has(w *kittest.Window, r image.Rectangle, text string) bool {
	return slices.Contains(textsIn(w, r), text)
}

func hasPart(w *kittest.Window, r image.Rectangle, part string) bool {
	return slices.ContainsFunc(textsIn(w, r), func(s string) bool { return strings.Contains(s, part) })
}

// The Data section is listed after every other section when the binary wires the sources, and not at all
// when it doesn't.
func TestTheDataSectionIsLast(t *testing.T) {
	ts := dataShell(t, someSources(), nil)
	labels := ts.chartSettings.tabs.Labels
	if len(labels) < 4 || labels[len(labels)-1] != "Data" {
		t.Fatalf("the sections are %q, want Data last", labels)
	}
	if ts.chartSettings.tabs.Selected != len(labels)-1 {
		t.Errorf("openSettingsOn(%q) selected section %d of %q", dataSection, ts.chartSettings.tabs.Selected, labels)
	}
	without := settingsShell(t, "")
	if slices.Contains(without.chartSettings.tabs.Labels, "Data") {
		t.Errorf("a shell without sources lists %q", without.chartSettings.tabs.Labels)
	}
}

// The rows are grouped by asset class, in the data design's order, each provider under its heading.
func TestRowsByClass(t *testing.T) {
	ts := dataShell(t, someSources(), nil)
	want := []struct {
		heading string
		ids     []string
	}{
		{"US STOCKS", []string{"alpaca", "massive", "finnhub", "tiingo"}},
		{"INDIA", []string{"upstox", "angelone"}},
		{"FOREX", []string{"oanda"}},
		{"CRYPTO", []string{"coingecko"}},
		{"FUNDAMENTALS AND ECONOMICS", []string{"fred", "fmp", "sec"}},
	}
	d := &ts.sources
	var got []string
	for _, p := range d.parts {
		ids := []string{}
		for _, r := range p.rows {
			ids = append(ids, r.row.ID)
		}
		got = append(got, p.heading+": "+strings.Join(ids, " "))
	}
	var wanted []string
	for _, w := range want {
		wanted = append(wanted, w.heading+": "+strings.Join(w.ids, " "))
	}
	if !slices.Equal(got, wanted) {
		t.Fatalf("the parts are\n%q, want\n%q", got, wanted)
	}
	// On screen: the first heading, its first row's name and what its key adds, and the row's state.
	card := ts.chartSettings.dialog.Rect()
	r := ts.showRow(t, "alpaca")
	h, ok := ts.w.Find("US STOCKS")
	if !ok || h.Max.Y > r.Min.Y+1 || h.Min.Y < r.Min.Y-40 {
		t.Errorf("the heading is at %v (%v) and Alpaca's row at %v", h, ok, r)
	}
	for _, text := range []string{"Alpaca", "Live IEX prices, 1m history since 2016, options", "Works"} {
		if !has(ts.w, r, text) {
			t.Errorf("Alpaca's row lacks %q: %q", text, textsIn(ts.w, r))
		}
	}
	// The foot says where keys go and where they are kept.
	ts.showRow(t, "sec")
	if _, ok := findIn(ts.w, card, "Keys stay on this computer and go only to their own provider."); !ok {
		t.Error("the section doesn't say that keys stay on this computer")
	}
	if !hasPart(ts.w, card, "login keychain") {
		t.Error("the section doesn't say where the keys are kept")
	}
}

// Save sends the typed fields once, and the row shows the state of the answer, whose test the server ran.
func TestSaveTestsTheKey(t *testing.T) {
	src := someSources()
	ts := dataShell(t, src, nil)
	r := ts.showRow(t, "finnhub")
	if !has(ts.w, r, "Not set") {
		t.Fatalf("Finnhub's row doesn't say Not set: %q", textsIn(ts.w, r))
	}
	typeAt(t, ts, r, "API key", "fk-secret-123456")
	pressIn(t, ts, r, "Save")
	ts.settleData(t)
	if got, want := src.called("set"), []string{"set finnhub key=fk-secret-123456"}; !slices.Equal(got, want) {
		t.Fatalf("Save called %q, want %q", got, want)
	}
	r = ts.showRow(t, "finnhub")
	if !has(ts.w, r, "Works") || has(ts.w, r, "Not set") {
		t.Errorf("after Save the row says %q", textsIn(ts.w, r))
	}
	// The typed key is gone from the field, and no text of the window has it.
	if f := ts.sources.byID["finnhub"].fields[0]; f.text.Text() != "" {
		t.Errorf("the field still holds %q", f.text.Text())
	}
	for _, x := range ts.w.Texts() {
		if strings.Contains(x.Text, "fk-secret") {
			t.Errorf("the key is on screen: %q", x.Text)
		}
	}
	// A key that is set has Test and Remove in place of Save.
	if _, ok := ts.w.FindButtonIn("Test", r); !ok {
		t.Error("a set key has no Test button")
	}
	if _, ok := ts.w.FindButtonIn("Save", r); ok {
		t.Error("a set key with nothing typed has a Save button")
	}
}

// A key saved while the provider can't be reached is kept: the row says that the test didn't get through,
// not that the key is wrong, and a later Test that succeeds says Works.
func TestATestThatCantConnectKeepsTheKey(t *testing.T) {
	src := someSources()
	down := true
	answer := func(id string) (market.SourceRow, error) {
		r := *src.row(id)
		r.Fields = slices.Clone(r.Fields)
		r.Fields[0].Masked, r.Fields[0].From = "fk••••••••3456", "store"
		r.State, r.Message = "not-tested", "Get https://finnhub.example/quote: dial tcp: no route to host"
		if !down {
			r.State, r.Message = "works", ""
		}
		return r, nil
	}
	src.set = func(id string, _ map[string]string) (market.SourceRow, error) { return answer(id) }
	src.test = answer
	ts := dataShell(t, src, nil)
	r := ts.showRow(t, "finnhub")
	typeAt(t, ts, r, "API key", "fk-secret-123456")
	pressIn(t, ts, r, "Save")
	ts.settleData(t)
	r = ts.showRow(t, "finnhub")
	if !hasPart(ts.w, r, "Finnhub didn't answer the test") || !hasPart(ts.w, r, "The key is saved") {
		t.Fatalf("the row doesn't say that the test couldn't reach Finnhub: %q", textsIn(ts.w, r))
	}
	if has(ts.w, r, "Refused") || has(ts.w, r, "Not set") {
		t.Errorf("the row calls a key that couldn't be tested wrong or missing: %q", textsIn(ts.w, r))
	}
	if !has(ts.w, r, "fk••••••••3456") && ts.sources.byID["finnhub"].fields[0].text.Placeholder != "fk••••••••3456" {
		t.Error("the stored key isn't shown masked")
	}
	down = false
	pressIn(t, ts, r, "Test")
	ts.settleData(t)
	r = ts.showRow(t, "finnhub")
	if !has(ts.w, r, "Works") || hasPart(ts.w, r, "didn't answer") {
		t.Errorf("after a test that got through the row says %q", textsIn(ts.w, r))
	}
	if n := len(src.called("set")); n != 1 {
		t.Errorf("the key was set %d times", n)
	}
}

// Remove asks first, and removes once when the answer is yes.
func TestRemoveAsksAndForgets(t *testing.T) {
	src := someSources()
	ts := dataShell(t, src, nil)
	r := ts.showRow(t, "tiingo")
	pressIn(t, ts, r, "Remove")
	ts.settleData(t)
	r = ts.showRow(t, "tiingo")
	if n := len(src.called("remove")); n != 0 {
		t.Fatalf("Remove removed without asking (%d calls)", n)
	}
	if !hasPart(ts.w, r, "Remove Tiingo's key") {
		t.Fatalf("Remove doesn't ask: %q", textsIn(ts.w, r))
	}
	pressIn(t, ts, r, "Keep")
	ts.settleData(t)
	r = ts.showRow(t, "tiingo")
	if len(src.called("remove")) != 0 || hasPart(ts.w, r, "Remove Tiingo's key") {
		t.Fatal("Keep didn't keep the key and close the question")
	}
	pressIn(t, ts, r, "Remove")
	ts.w.Frame()
	r = ts.showRow(t, "tiingo")
	pressIn(t, ts, r, "Remove")
	ts.settleData(t)
	if got, want := src.called("remove"), []string{"remove tiingo"}; !slices.Equal(got, want) {
		t.Fatalf("the answer yes called %q, want %q", got, want)
	}
	r = ts.showRow(t, "tiingo")
	if !has(ts.w, r, "Not set") {
		t.Errorf("after the removal the row says %q", textsIn(ts.w, r))
	}
}

// A row shows what was asked of its source today against the day's limit.
func TestTheQuotaShows(t *testing.T) {
	ts := dataShell(t, someSources(), nil)
	r := ts.showRow(t, "tiingo")
	if !has(ts.w, r, "312 of 1,000 today") {
		t.Errorf("Tiingo's row has no quota: %q", textsIn(ts.w, r))
	}
	// A source nothing was asked of says nothing.
	r = ts.showRow(t, "alpaca")
	if hasPart(ts.w, r, "today") {
		t.Errorf("Alpaca's row has a quota: %q", textsIn(ts.w, r))
	}
}

// A provider whose limits are its key's says that another install on the same key shares them.
func TestSharedQuotaNote(t *testing.T) {
	ts := dataShell(t, someSources(), nil)
	r := ts.showRow(t, "finnhub")
	if !has(ts.w, r, sharedKeyNote) {
		t.Errorf("Finnhub's row lacks the note: %q", textsIn(ts.w, r))
	}
	r = ts.showRow(t, "tiingo")
	if has(ts.w, r, sharedKeyNote) {
		t.Error("Tiingo's row has the note, and its limits aren't its key's")
	}
}

// The personal-use keys say so.
func TestPersonalUseNoteForFinnhubTiingoUpstox(t *testing.T) {
	ts := dataShell(t, someSources(), nil)
	for _, id := range []string{"finnhub", "tiingo", "upstox"} {
		if r := ts.showRow(t, id); !has(ts.w, r, personalUseNote) {
			t.Errorf("%s's row lacks the personal-use note: %q", id, textsIn(ts.w, r))
		}
	}
	if r := ts.showRow(t, "alpaca"); has(ts.w, r, personalUseNote) {
		t.Error("Alpaca's row has the personal-use note")
	}
}

// FRED's row shows the notice its terms ask for, word for word.
func TestFREDsNoticeIsShown(t *testing.T) {
	ts := dataShell(t, someSources(), nil)
	r := ts.showRow(t, "fred")
	if !has(ts.w, r, fredNotice) {
		t.Errorf("FRED's row lacks its notice: %q", textsIn(ts.w, r))
	}
	if r := ts.showRow(t, "coingecko"); !has(ts.w, r, "Data provided by CoinGecko") {
		t.Errorf("CoinGecko's row lacks its attribution: %q", textsIn(ts.w, r))
	}
}

// Angel One's row takes the day's code: one login with it, and the field is empty after.
func TestAngelOneTakesTheDaysCode(t *testing.T) {
	src := someSources()
	until := testStart.Add(6 * time.Hour)
	src.login = func(id, _ string) (string, market.SourceRow, error) {
		r := *src.row(id)
		r.State, r.Login = "works", &market.SourceLogin{Kind: "code", Expires: &until}
		*src.row(id) = r
		return "", r, nil
	}
	ts := dataShell(t, src, nil)
	r := ts.showRow(t, "angelone")
	typeAt(t, ts, r, "Today's code", "123456")
	pressIn(t, ts, r, "Log in")
	ts.settleData(t)
	if got, want := src.called("login"), []string{`login angelone "123456"`}; !slices.Equal(got, want) {
		t.Fatalf("the code called %q, want %q", got, want)
	}
	row := ts.sources.byID["angelone"]
	if row.code.Text() != "" {
		t.Errorf("the code's field still holds %q", row.code.Text())
	}
	r = ts.showRow(t, "angelone")
	if want := "Logged in until " + until.Local().Format("15:04"); !has(ts.w, r, want) {
		t.Errorf("the row doesn't say %q: %q", want, textsIn(ts.w, r))
	}
}

// Upstox's Log in opens the provider's page in the browser and the row waits; when the login has come
// back to the host's listener the row says until when it holds.
func TestUpstoxLogInOpensTheBrowser(t *testing.T) {
	src := someSources()
	src.login = func(id, paste string) (string, market.SourceRow, error) {
		return "https://upstox.example/login?client_id=up", market.SourceRow{}, nil
	}
	var opened []string
	ts := dataShell(t, src, func(c *Config) { c.OpenURL = func(u string) { opened = append(opened, u) } })
	r := ts.showRow(t, "upstox")
	if !has(ts.w, r, "Expired") || !hasPart(ts.w, r, "http://127.0.0.1:3790/oauth/upstox") {
		t.Fatalf("Upstox's row lacks its state or the address to register: %q", textsIn(ts.w, r))
	}
	pressIn(t, ts, r, "Log in again")
	ts.settleData(t)
	if want := []string{"https://upstox.example/login?client_id=up"}; !slices.Equal(opened, want) {
		t.Fatalf("Log in opened %q, want %q", opened, want)
	}
	if got, want := src.called("login"), []string{`login upstox ""`}; !slices.Equal(got, want) {
		t.Fatalf("Log in called %q, want %q", got, want)
	}
	r = ts.showRow(t, "upstox")
	if !hasPart(ts.w, r, "Waiting for the login") {
		t.Fatalf("the row doesn't wait: %q", textsIn(ts.w, r))
	}
	// The browser came back to the host: the rows are asked again while the row waits, and it then says so.
	until := testStart.Add(9 * time.Hour)
	src.mu.Lock()
	up := src.row("upstox")
	up.State, up.Message, up.Login = "works", "", &market.SourceLogin{Kind: "browser", Redirect: up.Login.Redirect, Expires: &until}
	src.mu.Unlock()
	ts.w.Advance(dataPoll + time.Second)
	ts.settleData(t)
	r = ts.showRow(t, "upstox")
	if want := "Logged in until " + until.Local().Format("15:04"); !has(ts.w, r, want) || hasPart(ts.w, r, "Waiting for the login") {
		t.Errorf("after the login the row says %q, want %q", textsIn(ts.w, r), want)
	}
}

// On a host without a browser of its own the redirect lands nowhere: the row has a field for the address
// the browser was sent to, and exchanges it.
func TestUpstoxLoginOnAHeadlessHost(t *testing.T) {
	src := someSources()
	until := testStart.Add(9 * time.Hour)
	src.login = func(id, paste string) (string, market.SourceRow, error) {
		if paste == "" {
			return "https://upstox.example/login?client_id=up", market.SourceRow{}, nil
		}
		r := *src.row(id)
		r.State, r.Message, r.Login = "works", "", &market.SourceLogin{Kind: "browser", Redirect: r.Login.Redirect, Expires: &until}
		*src.row(id) = r
		return "", r, nil
	}
	ts := dataShell(t, src, func(c *Config) { c.OpenURL = func(string) {} })
	r := ts.showRow(t, "upstox")
	pressIn(t, ts, r, "Log in again")
	ts.settleData(t)
	r = ts.showRow(t, "upstox")
	const pasted = "http://127.0.0.1:3790/oauth/upstox?code=one-time"
	typeAt(t, ts, r, pasteLabel, pasted)
	pressIn(t, ts, r, "Finish login")
	ts.settleData(t)
	if got, want := src.called("login"), []string{`login upstox ""`, fmt.Sprintf("login upstox %q", pasted)}; !slices.Equal(got, want) {
		t.Fatalf("the paste called %q, want %q", got, want)
	}
	r = ts.showRow(t, "upstox")
	if want := "Logged in until " + until.Local().Format("15:04"); !has(ts.w, r, want) {
		t.Errorf("after the paste the row says %q, want %q", textsIn(ts.w, r), want)
	}
	if ts.sources.byID["upstox"].code.Text() != "" {
		t.Error("the pasted address is still in its field")
	}
}

// A page on another machine sees which keys are set, masked, and can't type, test, remove or log in:
// it has no field and no button for it, and no Network part.
func TestAPairedPageCantTypeKeys(t *testing.T) {
	src := someSources()
	src.host, src.noPair = false, true
	ts := dataShell(t, src, nil)
	card := ts.chartSettings.dialog.Rect()
	if _, ok := findIn(ts.w, card, keysOnHostNote); !ok {
		t.Errorf("the section doesn't say that keys are added on the host: %q", textsIn(ts.w, card))
	}
	for id, row := range ts.sources.byID {
		r := ts.showRow(t, id)
		for _, name := range []string{"Save", "Test", "Remove", "Log in", "Log in again", "Finish login"} {
			if _, ok := ts.w.FindButtonIn(name, r); ok {
				t.Errorf("%s's row has a %s button on a paired page", id, name)
			}
		}
		if row.editable() {
			t.Errorf("%s's row lays out its fields on a paired page", id)
		}
	}
	r := ts.showRow(t, "alpaca")
	if !has(ts.w, r, "PK••••••••3F2Q") || !has(ts.w, r, "Works") {
		t.Errorf("Alpaca's row doesn't show its masked key and state: %q", textsIn(ts.w, r))
	}
	// Typing with the section open reaches no field of it.
	ts.w.Click(float32(r.Max.X-30), float32(r.Min.Y+r.Dy()/2))
	ts.w.Type("abc")
	ts.settleData(t)
	if n := len(src.called("set")) + len(src.called("login")) + len(src.called("remove")) + len(src.called("contact")); n != 0 {
		t.Errorf("a paired page made %d writes", n)
	}
	if ts.sources.pair.shown {
		t.Error("a paired page shows the Network part")
	}
}

// The host's section ends with the Network part: the pairing code with its expiry, the paired browsers
// with when each was last seen, and Revoke, which is one call.
func TestThePairingPartOnTheHost(t *testing.T) {
	src := someSources()
	src.code, src.expires = "ABCD-EFGH", testStart.Add(10*time.Minute)
	seen := testStart.Add(-5 * time.Minute)
	src.browsers = []market.PairedBrowser{{ID: "b1", Name: "Chrome on Windows", LastSeen: seen}, {ID: "b2", Name: "Safari on iPhone"}}
	ts := dataShell(t, src, nil)
	r := ts.showNetwork(t)
	for _, text := range []string{"NETWORK", "ABCD-EFGH", "until " + src.expires.Local().Format("15:04"), "Chrome on Windows",
		"last seen " + seen.Local().Format("15:04"), "Safari on iPhone", "not seen yet"} {
		if !has(ts.w, r, text) {
			t.Errorf("the Network part lacks %q: %q", text, textsIn(ts.w, r))
		}
	}
	b, ok := ts.w.FindButtonIn("Revoke", r)
	if !ok {
		t.Fatal("a paired browser has no Revoke button")
	}
	ts.w.Click(float32(b.Min.X+b.Max.X)/2, float32(b.Min.Y+b.Max.Y)/2)
	ts.settleData(t)
	if got, want := src.called("revoke"), []string{"revoke b1"}; !slices.Equal(got, want) {
		t.Fatalf("Revoke called %q, want %q", got, want)
	}
	r = ts.showNetwork(t)
	if has(ts.w, r, "Chrome on Windows") || !has(ts.w, r, "Safari on iPhone") {
		t.Errorf("after Revoke the browsers are %q", textsIn(ts.w, r))
	}
}

// While a browser on another machine is paired the Network part warns about personal-use keys and Binance
// Vision's bars; with none paired it doesn't.
func TestTheWarningWhileBrowsersArePaired(t *testing.T) {
	src := someSources()
	src.code, src.expires = "ABCD-EFGH", testStart.Add(10*time.Minute)
	ts := dataShell(t, src, nil)
	r := ts.showNetwork(t)
	if hasPart(ts.w, r, "Binance Vision") {
		t.Fatalf("the warning shows with no browser paired: %q", textsIn(ts.w, r))
	}
	if !has(ts.w, r, "No browser is paired.") {
		t.Errorf("the part doesn't say that no browser is paired: %q", textsIn(ts.w, r))
	}
	src.mu.Lock()
	src.browsers = []market.PairedBrowser{{ID: "b1", Name: "Chrome on Windows"}}
	src.mu.Unlock()
	ts.SourcesChanged()
	ts.settleData(t)
	r = ts.showNetwork(t)
	var warning string
	for _, x := range textsIn(ts.w, r) {
		if strings.Contains(x, "Binance Vision") {
			warning = x
		}
	}
	// Tiingo and Upstox have keys; Finnhub and FMP have none and aren't named.
	for _, part := range []string{"personal use", "Tiingo", "Upstox", "Angel One", "Binance Vision", "may break"} {
		if !strings.Contains(warning, part) {
			t.Errorf("the warning %q lacks %q", warning, part)
		}
	}
	if strings.Contains(warning, "Finnhub") || strings.Contains(warning, "FMP") {
		t.Errorf("the warning names a provider without a key: %q", warning)
	}
}

// A link elsewhere opens the section on a provider's row: the row is scrolled into the card, and the focus
// is taken once.
func TestTheSectionScrollsToTheProvider(t *testing.T) {
	ts := dataShell(t, someSources(), nil)
	card := ts.chartSettings.dialog.Rect()
	if r, _ := ts.sources.rowRect(ts.Shell, "sec"); r.Min.Y < card.Max.Y {
		t.Fatalf("the SEC's row is in the card before it is asked for: %v in %v", r, card)
	}
	r := ts.showRow(t, "sec")
	if r.Min.Y < card.Min.Y || r.Min.Y > card.Max.Y-100 {
		t.Errorf("the SEC's row is at %v in the card %v", r, card)
	}
	if ts.dataFocus != "" {
		t.Errorf("the focus %q wasn't taken", ts.dataFocus)
	}
}

// The SEC's contact is saved through its own call, and an empty one removes it.
func TestTheSECContact(t *testing.T) {
	src := someSources()
	ts := dataShell(t, src, nil)
	r := ts.showRow(t, "sec")
	if !has(ts.w, r, secNote) {
		t.Errorf("the SEC's row lacks its sentence: %q", textsIn(ts.w, r))
	}
	typeAt(t, ts, r, "Your contact for the SEC (an email address)", "me@example.org")
	pressIn(t, ts, r, "Save")
	ts.settleData(t)
	if got, want := src.called("contact"), []string{`contact "me@example.org"`}; !slices.Equal(got, want) {
		t.Fatalf("Save called %q, want %q", got, want)
	}
	if n := len(src.called("set")); n != 0 {
		t.Errorf("the contact went through Set %d times", n)
	}
}

// The bar store's size is a setting of the state: Ok writes it in the dialog's one write, Cancel doesn't.
func TestTheBarStoresSizeRow(t *testing.T) {
	ts := dataShell(t, someSources(), nil)
	ts.openDataSettings(storeFocus)
	ts.w.Frame()
	ts.w.Frame()
	card := ts.chartSettings.dialog.Rect()
	l, ok := findIn(ts.w, card, storeLabel)
	if !ok {
		t.Fatalf("the section has no row %q", storeLabel)
	}
	if got := ts.sources.storeGB.Text(); got != "2" {
		t.Errorf("the field starts at %q, want the default 2", got)
	}
	unitAt, ok := findIn(ts.w, card, "GB")
	if !ok {
		t.Fatal("the row has no unit")
	}
	ts.w.Click(float32(unitAt.Min.X-40), float32(l.Min.Y+l.Max.Y)/2)
	ts.w.Frame()
	ts.w.Press("A", key.ModShortcut)
	ts.w.Type("3.5")
	ts.w.Frame()
	writes := 0
	cancel := ts.store.Subscribe(func(state.Change) { writes++ })
	defer cancel()
	press(t, ts.w, "Ok")
	ts.w.Frame()
	var gb *float64
	ts.store.View(func(st *state.State) {
		if st.Settings != nil {
			gb = st.Settings.BarStoreGB
		}
	})
	if writes != 1 || gb == nil || *gb != 3.5 {
		t.Errorf("Ok made %d writes and the state has %v, want one write of 3.5", writes, gb)
	}
}

// showNetwork scrolls the section to its Network part and returns where it is.
func (ts *testShell) showNetwork(t *testing.T) image.Rectangle {
	t.Helper()
	ts.openDataSettings(networkFocus)
	ts.w.Frame()
	ts.w.Frame()
	r, ok := ts.sources.rowRect(ts.Shell, networkFocus)
	if !ok {
		t.Fatal("Settings › Data has no Network part")
	}
	return r
}

// The sections' column stays where it is while a long section scrolls, as TradingView's does: only the
// section scrolls inside the card.
func TestTheSectionsStayWhileDataScrolls(t *testing.T) {
	ts := dataShell(t, someSources(), nil)
	card := ts.chartSettings.dialog.Rect()
	before, ok := ts.w.FindButtonIn("Canvas", card)
	if !ok {
		t.Fatal("the dialog has no Canvas section")
	}
	ts.showRow(t, "sec")
	after, ok := ts.w.FindButtonIn("Canvas", card)
	if !ok || after != before {
		t.Fatalf("the Canvas section's tab moved from %v to %v (%v) when Data scrolled", before, after, ok)
	}
	// And it still works there.
	ts.w.Click(float32(after.Min.X+after.Max.X)/2, float32(after.Min.Y+after.Max.Y)/2)
	ts.w.Frame()
	if ts.chartSettings.tabs.Selected != sectionCanvas {
		t.Error("a click on the Canvas tab of a scrolled dialog didn't select it")
	}
}

// localSources is sources of an app whose server answers its own machine only, as the desktop app's.
type localSources struct{ *fakeSources }

func (localSources) LocalOnly() bool { return true }

// The desktop app's server answers its own machine only: its Network part says so in place of the sentence
// about other machines, and still lists the browsers paired with the data folder, with Revoke.
func TestTheNetworkPartOfAnAppThatAnswersItsOwnMachine(t *testing.T) {
	src := someSources()
	src.code, src.expires = "ABCD-EFGH", testStart.Add(10*time.Minute)
	src.browsers = []market.PairedBrowser{{ID: "b1", Name: "Chrome on Windows"}}
	ts := openTestShellWith(t, "", &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Sources = localSources{src} })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.openSettingsOn(dataSection)
	ts.settleData(t)
	r := ts.showNetwork(t)
	if !has(ts.w, r, localOnlyNote) || has(ts.w, r, pairingNote) {
		t.Errorf("the Network part of an app that answers its own machine says %q", textsIn(ts.w, r))
	}
	if !has(ts.w, r, "ABCD-EFGH") || !has(ts.w, r, "Chrome on Windows") {
		t.Errorf("the part lacks the code or the browser: %q", textsIn(ts.w, r))
	}
	if _, ok := ts.w.FindButtonIn("Revoke", r); !ok {
		t.Error("the browser has no Revoke button")
	}
}

// A key that was typed and not saved doesn't wait in its field for the next time the dialog opens.
func TestATypedKeyIsForgottenWhenTheDialogCloses(t *testing.T) {
	src := someSources()
	ts := dataShell(t, src, nil)
	r := ts.showRow(t, "finnhub")
	typeAt(t, ts, r, "API key", "fk-secret-123456")
	if got := ts.sources.byID["finnhub"].fields[0].text.Text(); got != "fk-secret-123456" {
		t.Fatalf("the field holds %q", got)
	}
	press(t, ts.w, "Cancel")
	ts.w.Frame()
	if got := ts.sources.byID["finnhub"].fields[0].text.Text(); got != "" {
		t.Errorf("after Cancel the field still holds %q", got)
	}
	ts.openSettingsOn(dataSection)
	ts.settleData(t)
	if got := ts.sources.byID["finnhub"].fields[0].text.Text(); got != "" {
		t.Errorf("the dialog opened again with %q in the field", got)
	}
	if n := len(src.called("set")); n != 0 {
		t.Errorf("a key that wasn't saved was set %d times", n)
	}
}
