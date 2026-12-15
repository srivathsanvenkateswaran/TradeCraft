package providers

// The catalogues of the providers whose keys are set: what each lists, for symbol search, refreshed daily into
// data/cache/ref/<id>.json.

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/httpx"
)

// Instrument is one symbol a provider lists.
type Instrument struct {
	Symbol string `json:"s"` // TradeCraft's id: NSE:RELIANCE
	Name   string `json:"n"`
	Type   string `json:"t"`
	Key    string `json:"k,omitempty"` // the provider's own name for it
}

// InstrumentList is a provider's catalogue: its instruments, as they were last fetched.
type InstrumentList struct {
	id    string
	keyed bool // the list is what the user's account has, and is asked for with the key
	fetch func(ctx context.Context) ([]Instrument, error)
	now   func() time.Time

	mu      sync.Mutex // never held during a fetch
	list    []Instrument
	byID    map[string]*Instrument
	at      time.Time // when list was fetched
	old     bool      // the key has changed since: the list serves until there is a new one
	retry   time.Time // a fetch that failed isn't tried again before
	loading *fetching // nil when there is no fetch under way

	saving sync.Mutex // one change of the file at a time; taken before mu
}

// fetching is one fetch of a catalogue, done once it has ended.
type fetching struct {
	done   chan struct{}
	since  time.Time
	cancel context.CancelFunc
}

const (
	catalogueAge   = 24 * time.Hour
	catalogueRetry = 10 * time.Minute
	catalogueTime  = 5 * time.Minute // for one file: Angel One's has 37 MB
	catalogueHits  = 10              // of one catalogue in a search
)

// How long after a catalogue's first fetch began a search, a chart and a watchlist wait for it. What comes later
// finds no list, and the next source serves until it is there.
var (
	searchWait = 4 * time.Second
	chartWait  = 4 * time.Second
	quotesWait = 2 * time.Second
)

// catalogueIDs is the order catalogues are searched in.
var catalogueIDs = []string{"upstox", "angelone", "oanda", "alpaca"}

var catalogues = map[string]*InstrumentList{}

// Set in init, since the fetches reach the registry, which reaches the catalogues.
func init() {
	for id, fetch := range map[string]func(context.Context) ([]Instrument, error){
		"upstox": upstoxInstruments, "angelone": angelInstruments, "oanda": oandaInstruments, "alpaca": alpacaAssets,
	} {
		catalogues[id] = &InstrumentList{id: id, keyed: id == "oanda" || id == "alpaca", fetch: fetch, now: time.Now}
	}
	OnForget(func(provider string) error {
		if c := catalogues[provider]; c != nil {
			return c.forget()
		}
		return nil
	})
}

// refCache is the folder the catalogues are kept in, and whether this process may write it.
var refCache struct {
	sync.Mutex
	dir      string
	writable bool
}

// SetRefCache keeps the catalogues in dir ("" in memory only). Only the process that holds the data folder's
// lock writes there.
func SetRefCache(dir string, writable bool) {
	refCache.Lock()
	refCache.dir, refCache.writable = dir, writable
	refCache.Unlock()
}

func (c *InstrumentList) file() (path string, writable bool) {
	refCache.Lock()
	defer refCache.Unlock()
	if refCache.dir == "" {
		return "", false
	}
	return filepath.Join(refCache.dir, c.id+".json"), refCache.writable
}

// RefCache is what SetRefCache set.
func RefCache() (dir string, writable bool) {
	refCache.Lock()
	defer refCache.Unlock()
	return refCache.dir, refCache.writable
}

// Catalogues is the catalogues of the providers whose keys are set. One whose daily login is over is among
// them: its charts have another source.
func Catalogues() []*InstrumentList {
	var out []*InstrumentList
	for _, id := range catalogueIDs {
		if p := lookup(id); p != nil && catalogues[id] != nil && keyPresent(p) {
			out = append(out, catalogues[id])
		}
	}
	return out
}

// catalogueFile is a catalogue on the disk.
type catalogueFile struct {
	At   time.Time    `json:"at"`
	List []Instrument `json:"list"`
}

// ready is c's instruments by symbol and as a list. One older than a day serves while a new one is fetched; the
// first is waited for until wait after its fetch began. Without one the error says whether it is still coming.
func (c *InstrumentList) ready(ctx context.Context, wait time.Duration) (map[string]*Instrument, []Instrument, error) {
	c.mu.Lock()
	if c.list == nil {
		if file, _ := c.file(); file != "" {
			var f catalogueFile
			if b, err := os.ReadFile(file); err == nil && json.Unmarshal(b, &f) == nil && len(f.List) > 0 {
				c.set(f.List, f.At)
			}
		}
	}
	if (c.list == nil || c.old || c.now().Sub(c.at) >= catalogueAge) && c.loading == nil && !c.now().Before(c.retry) {
		// Not the caller's: the chart that asked first may be closed before the list is there.
		run, cancel := context.WithCancel(httpx.WithTimeout(context.WithoutCancel(ctx), catalogueTime))
		c.loading = &fetching{make(chan struct{}), time.Now(), cancel}
		go c.load(run, c.loading)
	}
	byID, list, f := c.byID, c.list, c.loading
	c.mu.Unlock()
	if list == nil && f != nil {
		t := time.NewTimer(time.Until(f.since.Add(wait)))
		defer t.Stop()
		select {
		case <-f.done:
		case <-t.C:
			return nil, nil, fmt.Errorf("%s's list of symbols is still loading", c.name())
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
		c.mu.Lock()
		byID, list = c.byID, c.list
		c.mu.Unlock()
	}
	if list == nil {
		return nil, nil, fmt.Errorf("%s's list of symbols couldn't be loaded", c.name())
	}
	return byID, list, nil
}

func (c *InstrumentList) name() string { return lookup(c.id).Declare(nil).Name }

// load is the fetch f.
func (c *InstrumentList) load(ctx context.Context, f *fetching) {
	defer close(f.done)
	defer f.cancel()
	list, err := c.fetch(ctx)
	if err == nil && len(list) == 0 {
		err = errors.New("it is empty")
	}
	c.saving.Lock()
	defer c.saving.Unlock()
	c.mu.Lock()
	if c.loading != f { // the key was changed or removed meanwhile
		c.mu.Unlock()
		return
	}
	c.loading = nil
	if err != nil {
		c.retry = c.now().Add(catalogueRetry)
		c.mu.Unlock()
		mark(c.id+" catalogue", false, err)
		return
	}
	at := c.now()
	c.set(list, at)
	c.mu.Unlock()
	// Asked again: a fetch may end after the process has stopped writing the folder, and then nothing is. The
	// lock is held meanwhile, so that a stop waits for a write under way.
	refCache.Lock()
	defer refCache.Unlock()
	if refCache.dir != "" && refCache.writable {
		if err := writeCatalogue(filepath.Join(refCache.dir, c.id+".json"), catalogueFile{at, list}); err != nil {
			log.Printf("couldn't keep %s's catalogue: %v", c.id, err)
		}
	}
}

func (c *InstrumentList) set(list []Instrument, at time.Time) {
	c.old = false
	c.list, c.at, c.byID = list, at, make(map[string]*Instrument, len(list))
	for i := range list {
		if c.byID[list[i].Symbol] == nil {
			c.byID[list[i].Symbol] = &list[i]
		}
	}
}

func writeCatalogue(file string, f catalogueFile) error {
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	tmp := usageTemp(file)
	if err = os.WriteFile(tmp, b, 0o644); err == nil {
		err = os.Rename(tmp, file)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// find is the instrument with a symbol, nil when the provider doesn't list it. An error is the list's, not the
// symbol's.
func (c *InstrumentList) find(ctx context.Context, symbol string, wait time.Duration) (*Instrument, error) {
	byID, _, err := c.ready(ctx, wait)
	return byID[symbol], err
}

// search is the instruments that match q: by ticker first, then by name.
func (c *InstrumentList) search(ctx context.Context, q string) []SearchResult {
	q = strings.ToUpper(strings.TrimSpace(q))
	if ex, t, ok := strings.Cut(q, ":"); ok && ex != "" {
		q = t
	}
	if jsLen(q) < 2 {
		return nil
	}
	_, list, err := c.ready(ctx, searchWait)
	if err != nil {
		return nil
	}
	pair := strings.NewReplacer("/", "", "_", "").Replace(q) // EURUSD finds EUR_USD
	type hit struct {
		in    *Instrument
		score int
	}
	var hits []hit
	for i := range list {
		in := &list[i]
		_, ticker, _ := strings.Cut(in.Symbol, ":")
		name := " " + strings.ToUpper(in.Name)
		switch {
		case ticker == q, strings.ReplaceAll(ticker, "_", "") == pair:
			hits = append(hits, hit{in, 0})
		case strings.HasPrefix(ticker, q):
			hits = append(hits, hit{in, 1})
		case strings.Contains(name, " "+q):
			hits = append(hits, hit{in, 2})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return a.score - b.score })
	out := make([]SearchResult, 0, catalogueHits)
	for _, h := range hits[:min(catalogueHits, len(hits))] {
		ex, _, _ := strings.Cut(h.in.Symbol, ":")
		out = append(out, SearchResult{h.in.Symbol, h.in.Name, h.in.Type, ex})
	}
	return out
}

// forgetMemory has the next use read the file, or fetch. A fetch under way is dropped.
func (c *InstrumentList) forgetMemory() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.drop()
	c.list, c.byID, c.at = nil, nil, time.Time{}
}

// drop stops the fetch under way, and lets the next one start at once (caller holds mu).
func (c *InstrumentList) drop() {
	if c.loading != nil {
		c.loading.cancel()
		c.loading = nil
	}
	c.retry = time.Time{}
}

// keyChanged has c fetched again when its list depends on the key: OANDA's is the account's. The file goes, so that
// the next process doesn't take the old account's for today's; the list in memory serves until the new one is there.
func (c *InstrumentList) keyChanged() {
	c.keyArrived()
	if !c.keyed {
		return
	}
	c.mu.Lock()
	c.drop()
	c.old = true
	c.mu.Unlock()
	if err := c.removeFile(); err != nil {
		log.Printf("couldn't delete %s's old list of symbols: %v", c.id, err)
	}
}

// keyArrived has a fetch that failed, maybe for want of the key, tried again at once.
func (c *InstrumentList) keyArrived() {
	c.mu.Lock()
	c.retry = time.Time{}
	c.mu.Unlock()
}

// forget deletes the catalogue.
func (c *InstrumentList) forget() error {
	c.forgetMemory()
	return c.removeFile()
}

func (c *InstrumentList) removeFile() error {
	c.saving.Lock() // after a write under way
	defer c.saving.Unlock()
	if file, writable := c.file(); file != "" && writable {
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// gunzip is b unpacked, or b when it isn't packed.
func gunzip(b []byte) ([]byte, error) {
	if len(b) < 2 || b[0] != 0x1f || b[1] != 0x8b {
		return b, nil
	}
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(r, 256<<20))
}

// oandaInstruments is what the user's OANDA account can trade.
func oandaInstruments(ctx context.Context) ([]Instrument, error) {
	k := feedConfig().oanda
	if k == nil {
		return nil, errors.New("No OANDA token is set")
	}
	headers := map[string]string{"Authorization": "Bearer " + k.Token}
	var accounts struct{ Accounts []struct{ ID string } }
	if err := getFeed(ctx, "OANDA", oandaHost(k)+"/v3/accounts", headers, &accounts); err != nil {
		return nil, err
	}
	if len(accounts.Accounts) == 0 {
		return nil, errors.New("the OANDA token has no account")
	}
	var j struct {
		Instruments []struct{ Name, Type, DisplayName string }
	}
	if err := getFeed(ctx, "OANDA", oandaHost(k)+"/v3/accounts/"+encodeURIComponent(accounts.Accounts[0].ID)+"/instruments", headers, &j); err != nil {
		return nil, err
	}
	out := make([]Instrument, len(j.Instruments))
	for i, r := range j.Instruments {
		typ := map[string]string{"CURRENCY": "forex", "METAL": "commodity"}[r.Type]
		out[i] = Instrument{Symbol: "OANDA:" + r.Name, Name: r.DisplayName, Type: cmp.Or(typ, "cfd")}
	}
	return out, nil
}

var etfName = regexp.MustCompile(`\b(ETF|ETN)s?\b`)

// alpacaAssets is the US stocks and ETFs Alpaca lists. A paper account's key and a live one's each work on
// their own host of Alpaca's, and nothing in a key says which it is.
func alpacaAssets(ctx context.Context) ([]Instrument, error) {
	k := feedConfig().alpaca
	if k == nil {
		return nil, errors.New("No Alpaca key is set")
	}
	var rows []struct {
		Symbol, Name string
		Tradable     bool
	}
	var err error
	for _, host := range []string{"https://paper-api.alpaca.markets", "https://api.alpaca.markets"} {
		err = ask(ctx, keyAsk{id: "alpaca", name: "Alpaca", url: host + "/v2/assets?status=active&asset_class=us_equity", once: true,
			headers: map[string]string{"APCA-API-KEY-ID": k.KeyID, "APCA-API-SECRET-KEY": k.SecretKey}}, &rows)
		if st := errStatus(err); st != 401 && st != 403 {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	out := make([]Instrument, 0, len(rows))
	for _, r := range rows {
		if r.Tradable {
			typ := "stock"
			if etfName.MatchString(r.Name) { // Alpaca says it nowhere else
				typ = "etf"
			}
			out = append(out, Instrument{Symbol: "US:" + r.Symbol, Name: r.Name, Type: typ})
		}
	}
	return out, nil
}
