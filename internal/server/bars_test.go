package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/barstore"
	"tradecraft/internal/httpx"
	"tradecraft/internal/instance"
	"tradecraft/internal/keys"
	"tradecraft/internal/market"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
)

// barsServer is sourcesServer with the bar store open in the data folder, which the test holds.
func barsServer(t *testing.T) (*Server, *barstore.Store) {
	t.Helper()
	s := sourcesServer(t, fine)
	w, err := instance.Acquire(store.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	bars := OpenBars(w, filepath.Join(store.DataDir, "cache"))
	if bars == nil {
		t.Fatal("the bar store didn't open")
	}
	s2 := New(Config{Keys: s.cfg.Keys, Bars: bars, Host: "0.0.0.0", Web: fstest.MapFS{"index.html": {Data: []byte("ok")}},
		CustomDir: t.TempDir(), HostNames: []string{"pi.local"}, ShowCode: func(string, time.Time) {}})
	alerts.Default().Stop()
	<-s2.bars.ready // what the start does in the background doesn't run into the test's own changes
	t.Cleanup(func() {
		s2.stopBars()
		if s2.State() != nil {
			s2.State().Close()
		}
		w.Release()
	})
	return s2, bars
}

// keepSome stores a few daily bars of AAPL under source.
func keepSome(t *testing.T, bars *barstore.Store, source string) {
	t.Helper()
	k := barstore.Key{Source: source, Symbol: "AAPL", Interval: "1D"}
	f, err := bars.Read(k, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	var cs []series.Candle
	for d := int64(1700006400); d < 1700006400+30*86400; d += 86400 {
		cs = append(cs, series.Candle{Time: d, Open: 1, High: 2, Low: 0.5, Close: 1.5, Volume: 10})
	}
	if err := bars.Keep(k, barstore.Answer{Ticket: f.Ticket, From: cs[0].Time, To: cs[len(cs)-1].Time + 86400, Bars: cs, Newest: cs[len(cs)-1].Time + 86400}); err != nil {
		t.Fatal(err)
	}
}

func TestRemovingAKeyForgetsItsBars(t *testing.T) {
	s, bars := barsServer(t)
	if w := host.do(s, "PUT", "/api/sources/tiingo", `{"fields":{"token":"`+madeUp+`"}}`, "x-qt", "1"); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	// The new key clears where tiingo's symbols begin on the store's goroutine, which voids the tickets of
	// Reads from before it: the bars below are kept after it.
	providers.FlushStore()
	keepSome(t, bars, "tiingo")
	keepSome(t, bars, "yahoo")
	dir := filepath.Join(store.DataDir, "cache", "bars", "tiingo")
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
	if w := host.do(s, "DELETE", "/api/sources/tiingo", "", "x-qt", "1"); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s is still there: %v", dir, err)
	}
	if _, err := os.Stat(filepath.Join(store.DataDir, "cache", "bars", "yahoo")); err != nil {
		t.Fatalf("another source's bars went too: %v", err)
	}
}

// Bars of a source whose key was removed while the store couldn't delete them go at the next start.
func TestTheNextStartForgetsWhatAKeyLeft(t *testing.T) {
	_, bars := barsServer(t)
	keepSome(t, bars, "tiingo") // as if the removal on Windows had left them, and tiingo has no key
	keepSome(t, bars, "yahoo")
	forgetUnkeyed(bars, nil)
	if bars.Has("tiingo") || !bars.Has("yahoo") {
		t.Fatalf("tiingo's bars kept %v, yahoo's %v", bars.Has("tiingo"), bars.Has("yahoo"))
	}
}

type wantList struct {
	mu   sync.Mutex
	list []string
}

func (w *wantList) Want(symbol, reason string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.list = append(w.list, symbol+" "+reason)
}

// A chart's symbol is wanted by the background fill.
func TestAChartIsWantedForTheFill(t *testing.T) {
	s, _ := barsServer(t)
	now := time.Now().Unix() / 86400 * 86400
	httpx.Client.Transport = upstream(func(r *http.Request) (int, string) {
		if !strings.HasPrefix(r.URL.Path, "/v8/finance/chart/") {
			return 404, "{}"
		}
		return 200, fmt.Sprintf(`{"chart":{"result":[{"meta":{"gmtoffset":0},"timestamp":[%d,%d],"indicators":{"quote":[{"open":[1,1],"high":[2,2],"low":[0.5,0.5],"close":[1.5,1.5],"volume":[1,1]}]}}]}}`, now-86400, now)
	})
	w := &wantList{}
	providers.SetFiller(w)
	defer providers.SetFiller(nil)
	// A paired page's charts are no work for the fill: they would spend the host's Tiingo symbols.
	if r := pairedLaptop(t, s).do(s, "GET", "/api/candles?symbol=US:MSFT&tf=1D", ""); r.Code != 200 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	if r := host.do(s, "GET", "/api/candles?symbol=US:AAPL&tf=1D", ""); r.Code != 200 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if !slices.Equal(w.list, []string{"AAPL chart"}) {
		t.Fatalf("wanted %v", w.list)
	}
}

// slowKeychain is a credential store that may take two seconds to answer, as a locked keychain or one asking
// the user to allow a new build does.
type slowKeychain struct {
	mu   sync.Mutex
	m    map[string]string
	hang atomic.Bool
}

func (k *slowKeychain) Get(service, user string) (string, error) {
	if k.hang.Load() {
		time.Sleep(2 * time.Second)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.m[service+"/"+user]
	if !ok {
		return "", errors.New("not found")
	}
	return v, nil
}

func (k *slowKeychain) Set(service, user, value string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.m[service+"/"+user] = value
	return nil
}

func (k *slowKeychain) Delete(service, user string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.m, service+"/"+user)
	return nil
}

// A start whose keychain answers late keeps the bars of a key that is still set.
func TestASlowKeychainAtStartKeepsTheBars(t *testing.T) {
	kc := &slowKeychain{m: map[string]string{}}
	defer keys.StoreInTests(kc, 200*time.Millisecond)()
	_, bars := barsServer(t)
	k1, err := keys.Open(keys.Options{DataDir: store.DataDir, ID: "slow"})
	if err != nil {
		t.Fatal(err)
	}
	if err := k1.Set("tiingo", map[string]string{"token": madeUp}); err != nil {
		t.Fatal(err)
	}
	k1.Close()
	keepSome(t, bars, "tiingo")
	kc.hang.Store(true)
	k2, _ := keys.Open(keys.Options{DataDir: store.DataDir, ID: "slow"})
	defer k2.Close()
	providers.SetKeys(k2)
	forgetUnkeyed(bars, k2)
	if !bars.Has("tiingo") {
		t.Fatal("the bars of a key that is still set were deleted at start")
	}
}

// What the fill is loading names a symbol the host charted: a paired browser doesn't see it.
func TestThePairedPageDoesntSeeTheFill(t *testing.T) {
	s, _ := barsServer(t)
	bars := func(c *caller) map[string]any {
		w := c.do(s, "GET", "/api/health", "")
		var h map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &h); err != nil || w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		b, _ := h["bars"].(map[string]any)
		return b
	}
	if b := bars(&host); b == nil || !hasKey(b, "fill") {
		t.Fatalf("the host's health: bars %v", b)
	}
	if b := bars(pairedLaptop(t, s)); b == nil || hasKey(b, "fill") {
		t.Fatalf("a paired page's health: bars %v", b)
	}
}

func hasKey(m map[string]any, k string) bool { _, ok := m[k]; return ok }

// The screener reads the store's daily bars while it is open, and not after Stop.
func TestTheScreenerReadsTheStore(t *testing.T) {
	s, bars := barsServer(t)
	keepSome(t, bars, "tiingo")
	if got := (providers.StoredDaily{}).Daily("US:AAPL"); len(got) == 0 {
		t.Fatal("no daily bars from the store")
	}
	// Screen's columns follow SetDailyStore: a screen of a market the store keeps has the technical ones.
	page, err := s.Market().Screen(t.Context(), market.ScreenQuery{Market: "us"})
	if err == nil && !slices.ContainsFunc(page.Columns, func(c market.Column) bool { return c.ID == "rsi" }) {
		t.Fatalf("the screen's columns are %v, without the technical ones", page.Columns)
	}
	s.stopBars()
	if got := (providers.StoredDaily{}).Daily("US:AAPL"); len(got) != 0 {
		t.Fatal("the screener reads a closed store")
	}
}

// The bar store is kept to the size the state's settings give it, at the start and when they change.
func TestTheBarStoresSizeIsTheSettings(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, state.File), []byte(`{"settings":{"barStoreGB":3}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	b, err := barstore.Open(filepath.Join(dir, "bars"), barstore.DefaultCap, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	s := &Server{cfg: Config{Bars: b}, state: st}
	s.capBars()
	if got := b.Cap(); got != 3<<30 {
		t.Fatalf("at the start the cap is %d, want 3 GB", got)
	}
	stop := st.Subscribe(func(c state.Change) {
		if slices.Contains(c.Keys, "settings") {
			s.capBars()
		}
	})
	defer stop()
	if err := st.PatchFrom("http", "", map[string]json.RawMessage{"settings": json.RawMessage(`{"barStoreGB":1}`)}); err != nil {
		t.Fatal(err)
	}
	if got := b.Cap(); got != 1<<30 {
		t.Errorf("after the setting changed the cap is %d, want 1 GB", got)
	}
}
