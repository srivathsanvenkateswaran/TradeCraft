// Package ptq is the PTQ connector. Port of quant-terminal/lib/ptq.js.
//
// If you run PTQ (part-timequant.com) on this computer, TradeCraft talks to it directly: it
// sends a strategy tester strategy to PTQ for its own backtest and luck checks, and shows
// what PTQ holds and has armed. PTQ keeps the licence, the engine and your exchange
// keys. TradeCraft never places a live order, never arms a strategy and never sees a key:
// arming happens inside PTQ, behind PTQ's own consent and risk checks. TradeCraft can only
// make PTQ do LESS (engage its stop, disarm a strategy).
package ptq

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/jsonx"
)

// URL is where PTQ answers: PTQ_URL, else http://127.0.0.1:8787, without trailing slashes.
var URL = func() string {
	u := os.Getenv("PTQ_URL")
	if u == "" {
		u = "http://127.0.0.1:8787"
	}
	return strings.TrimRight(u, "/")
}()

// Site is PTQ's web page.
const Site = "https://www.part-timequant.com/?utm_source=quant-terminal&utm_medium=app&utm_campaign=ptq-connector"

// DefaultTimeout is how long one PTQ call may take unless the caller says otherwise.
const DefaultTimeout = 20 * time.Second

// ---------- licence lease (written by `ptq activate` on this machine) ----------

// Lease is what license.json says: the lease token, when it expires, and whether a key was
// activated.
type Lease struct {
	Lease     *string  // nil when the file has no string lease
	Exp       *float64 // nil when there's no usable expiry
	Activated bool
}

// LeaseInfo reads license.json from PTQ_HOME, ~/.ptq or ~/.trading-os, the first that parses.
func LeaseInfo() Lease {
	var homes []string
	if h := os.Getenv("PTQ_HOME"); h != "" {
		homes = append(homes, h)
	}
	if home, err := os.UserHomeDir(); err == nil {
		homes = append(homes, filepath.Join(home, ".ptq"), filepath.Join(home, ".trading-os"))
	}
	for _, home := range homes {
		b, err := os.ReadFile(filepath.Join(home, "license.json"))
		if err != nil {
			continue
		}
		var f any
		if json.Unmarshal(b, &f) != nil || f == nil {
			continue // unreadable, or null (reading f.lease would throw): try the next home
		}
		var l Lease
		if m, ok := f.(map[string]any); ok {
			if s, ok := m["lease"].(string); ok {
				l.Lease = &s
			}
			if exp, ok := m["exp"]; ok {
				if n := toNumber(exp); n == n && n != 0 { // Number(f.exp) || null
					l.Exp = &n
				}
			}
			if key, ok := m["key"]; ok {
				l.Activated = truthy(key)
			}
		}
		return l
	}
	return Lease{}
}

// ---------- calls ----------

// Error is a PTQ failure with the HTTP status the terminal answers and a short code
// (not_running, timeout, licence, credits, ptq, instrument, translate). A translate error
// carries the reasons the strategy can't go to PTQ as written, and the translation notes.
type Error struct {
	Msg      string
	Status   int
	Code     string
	Problems []string
	Notes    []string
}

func (e *Error) Error() string { return e.Msg }

func fail(msg string, status int, code string) *Error {
	return &Error{Msg: msg, Status: status, Code: code}
}

// undefined marks a missing JSON field (JavaScript's undefined, as opposed to null).
type undefinedT struct{}

var undefined any = undefinedT{}

// Call sends one request to PTQ's API (path is under /api) and returns its JSON reply.
// body nil sends no body. Failures come back as *Error with the status to answer.
func Call(ctx context.Context, method, path string, body any, timeout time.Duration) (json.RawMessage, error) {
	lease := LeaseInfo().Lease
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, URL+"/api"+path, rd)
	if err != nil {
		return nil, fail("PTQ isn't running on this computer. Start it with `ptq serve`, then try again.", 503, "not_running")
	}
	req.Header.Set("Accept", "*/*")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if lease != nil && *lease != "" {
		req.Header.Set("Authorization", "Bearer "+*lease)
	}
	res, err := httpx.Client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fail("PTQ took too long to answer. It may still be working: check PTQ itself.", 504, "timeout")
		}
		return nil, fail("PTQ isn't running on this computer. Start it with `ptq serve`, then try again.", 503, "not_running")
	}
	defer res.Body.Close()

	// res.json().catch(() => ({})): a body that can't be read or parsed reads as {}.
	raw := json.RawMessage("{}")
	var j any = map[string]any{}
	if b, err := io.ReadAll(io.LimitReader(res.Body, 256<<20)); err == nil {
		b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
		var v any
		if json.Unmarshal(b, &v) == nil {
			raw, j = b, v
		}
	}
	if res.StatusCode >= 200 && res.StatusCode <= 299 {
		return raw, nil
	}
	if j == nil {
		return nil, errors.New("Cannot read properties of null (reading 'error')")
	}
	errVal := undefined
	if m, ok := j.(map[string]any); ok {
		if v, ok := m["error"]; ok {
			errVal = v
		}
	}
	errText := "" // j.error || ""
	if truthy(errVal) {
		errText = toString(errVal)
	}
	switch {
	case res.StatusCode == 401:
		if strings.Contains(errText, "expired") {
			return nil, fail("Your PTQ licence lease has run out. Open PTQ or run `ptq status` to refresh it, then try again.", 401, "licence")
		}
		return nil, fail("PTQ needs your licence on this computer. Run `ptq activate <your key>`, then try again.", 401, "licence")
	case res.StatusCode == 402 && !containsFold(errText, "refused", "not found", "unavailable"):
		why := "out of credits"
		if errText != "" {
			why = errText
		}
		return nil, fail("PTQ couldn't charge this run: "+why, 402, "credits")
	case res.StatusCode == 402:
		msg := toString(errVal)
		if i := strings.Index(msg, "engine 422: "); i >= 0 {
			msg = msg[:i] + "its engine can't run these settings."
		}
		return nil, fail(msg, 400, "ptq")
	}
	msg := errText
	if msg == "" {
		msg = "PTQ answered HTTP " + strconv.Itoa(res.StatusCode)
	}
	status := 400
	if res.StatusCode >= 500 {
		status = 502
	}
	return nil, fail(msg, status, "ptq")
}

// containsFold reports whether s contains any of words, ignoring ASCII case like a /i regex.
func containsFold(s string, words ...string) bool {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	for _, w := range words {
		if bytes.Contains(b, []byte(w)) {
			return true
		}
	}
	return false
}

// ---------- status ----------

// StatusReply is GET /api/ptq/status.
type StatusReply struct {
	URL          string          `json:"url"`
	Site         string          `json:"site"`
	Licensed     bool            `json:"licensed"`
	LeaseExpires *jsonx.F        `json:"leaseExpires"`
	Connected    bool            `json:"connected"`
	Version      json.RawMessage `json:"version,omitempty"`
	Engine       json.RawMessage `json:"engine,omitempty"`
	Reason       string          `json:"reason,omitempty"`
}

// Status says whether PTQ is reachable and licensed on this computer.
func Status(ctx context.Context) StatusReply {
	lic := LeaseInfo()
	s := StatusReply{URL: URL, Site: Site, Licensed: lic.Lease != nil && *lic.Lease != ""}
	if lic.Exp != nil {
		f := jsonx.F(*lic.Exp)
		s.LeaseExpires = &f
	}
	h, err := Call(ctx, "GET", "/health", nil, 2500*time.Millisecond)
	if err == nil && string(h) == "null" {
		err = errors.New("Cannot read properties of null (reading 'version')")
	}
	if err != nil {
		s.Reason = err.Error()
		return s
	}
	s.Connected = true
	var fields map[string]json.RawMessage
	if json.Unmarshal(h, &fields) == nil {
		s.Version, s.Engine = fields["version"], fields["engine"]
	}
	return s
}

// ---------- overview ----------

// Links are PTQ's own pages.
type Links struct {
	App          string `json:"app"`
	Autopilot    string `json:"autopilot"`
	Integrations string `json:"integrations"`
	Journal      string `json:"journal"`
}

// OverviewReply is GET /api/ptq/overview: each part is PTQ's reply, or {error, code}.
type OverviewReply struct {
	Portfolio  json.RawMessage `json:"portfolio"`
	Arms       json.RawMessage `json:"arms"`
	Autopilot  json.RawMessage `json:"autopilot"`
	KillSwitch json.RawMessage `json:"killSwitch"`
	Journal    json.RawMessage `json:"journal"`
	Links      Links           `json:"links"`
}

// Overview gathers PTQ's portfolio, arms, autopilot, kill switch and the latest 50 journal entries.
func Overview(ctx context.Context) OverviewReply {
	paths := []string{"/portfolio", "/execution/strategy-arms", "/autopilot", "/execution/kill-switch", "/journal"}
	got := make([]json.RawMessage, len(paths))
	var wg sync.WaitGroup
	for i, p := range paths {
		wg.Add(1)
		go func() {
			defer wg.Done()
			raw, err := Call(ctx, "GET", p, nil, DefaultTimeout)
			if err != nil {
				e := struct {
					Error string `json:"error"`
					Code  string `json:"code,omitempty"`
				}{Error: err.Error()}
				var pe *Error
				if errors.As(err, &pe) {
					e.Code = pe.Code
				}
				raw, _ = json.Marshal(e)
			}
			got[i] = raw
		}()
	}
	wg.Wait()
	journal := got[4]
	var entries []json.RawMessage
	if json.Unmarshal(journal, &entries) == nil && entries != nil && len(entries) > 50 {
		journal, _ = json.Marshal(entries[:50])
	}
	return OverviewReply{
		Portfolio: got[0], Arms: got[1], Autopilot: got[2], KillSwitch: got[3], Journal: journal,
		Links: Links{App: URL, Autopilot: URL + "/autopilot", Integrations: URL + "/integrations", Journal: URL + "/journal"},
	}
}

// ---------- fail-safe controls ----------
// These only ever reduce what PTQ does: engage the stop, or disarm one strategy. There is
// deliberately nothing here that arms a strategy, releases the stop or places an order.

// EngageKillSwitch engages PTQ's kill switch.
func EngageKillSwitch(ctx context.Context) (json.RawMessage, error) {
	return Call(ctx, "POST", "/execution/kill-switch", map[string]bool{"engaged": true}, DefaultTimeout)
}

// Disarm disarms one armed strategy.
func Disarm(ctx context.Context, id string) (json.RawMessage, error) {
	return Call(ctx, "POST", "/execution/strategy-arms/"+EncodeURIComponent(id)+"/disarm", map[string]any{}, DefaultTimeout)
}

// ---------- instruments ----------

// Instrument is a PTQ market id and its asset class.
type Instrument struct {
	ID         string `json:"id"`
	AssetClass string `json:"assetClass"`
}

// ResolveInstrument maps a terminal symbol to a PTQ market id, checked against PTQ's own
// catalogue: crypto pairs to Bitget spot USDT pairs, US stocks and forex pairs to Yahoo.
func ResolveInstrument(ctx context.Context, symbolID string) (Instrument, error) {
	parts := strings.Split(symbolID, ":")
	ex, ticker, hasTicker := parts[0], "undefined", len(parts) > 1
	if hasTicker {
		ticker = parts[1]
	}
	var assetClass, candidate, q string
	switch ex {
	case "BINANCE", "COINBASE", "KRAKEN", "BYBIT", "BLOFIN":
		if !hasTicker {
			return Instrument{}, errors.New("Cannot read properties of undefined (reading 'replace')")
		}
		base := strings.ReplaceAll(strings.TrimSuffix(ticker, ".P"), "-", "")
		for _, quote := range []string{"FDUSD", "USDT", "USDC", "USD"} { // the leftmost match of (USDT|USDC|FDUSD|USD)$
			if strings.HasSuffix(base, quote) {
				base = strings.TrimSuffix(base, quote)
				break
			}
		}
		if base == "XBT" {
			base = "BTC"
		}
		assetClass, q, candidate = "crypto", base+"USDT", "BITGET:SPOT:"+base+"USDT"
	case "US":
		assetClass, q, candidate = "equities", ticker, "YAHOO:STOCKS:"+ticker
	case "FX":
		assetClass, q, candidate = "fx", ticker, "YAHOO:FX:"+ticker+"=X"
	default:
		return Instrument{}, fail("PTQ can't test "+symbolID+" from here. Use a crypto pair, a US stock or a forex pair.", 422, "instrument")
	}
	raw, err := Call(ctx, "GET", "/markets?q="+EncodeURIComponent(q)+"&assetClass="+assetClass+"&limit=50", nil, DefaultTimeout)
	if err != nil {
		return Instrument{}, err
	}
	var found any
	json.Unmarshal(raw, &found)
	if found == nil {
		return Instrument{}, errors.New("Cannot read properties of null (reading 'items')")
	}
	var items []any
	if m, ok := found.(map[string]any); ok && truthy(m["items"]) {
		arr, ok := m["items"].([]any)
		if !ok {
			return Instrument{}, errors.New("(found.items || []).find is not a function")
		}
		items = arr
	}
	var item map[string]any
	for _, x := range items {
		if x == nil {
			return Instrument{}, errors.New("Cannot read properties of null (reading 'id')")
		}
		if m, ok := x.(map[string]any); ok && m["id"] == candidate {
			item = m
			break
		}
	}
	if item == nil {
		return Instrument{}, fail("PTQ's market list has no "+candidate+", so it can't test this symbol.", 422, "instrument")
	}
	var history map[string]any // item.history || {}
	if h, ok := item["history"].(map[string]any); ok {
		history = h
	}
	if history["status"] != "available" {
		reason := "unavailable"
		if r, ok := history["reason"]; ok && truthy(r) {
			reason = toString(r)
		}
		return Instrument{}, fail("PTQ has no price history for "+candidate+" ("+reason+").", 422, "instrument")
	}
	return Instrument{ID: candidate, AssetClass: assetClass}, nil
}
