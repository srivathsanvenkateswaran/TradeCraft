// Package alerts is a Go port of quant-terminal/lib/alerts.js. Alerts run on the server, so they keep
// firing while the browser tab is closed. An alert is a condition in the strategy tester's format:
//
//	{ symbol: 'BINANCE:BTCUSDT', tf: '1h', left: 'close', op: 'crossesAbove', right: 100000,
//	  indicators: {}, trigger: 'once' | 'oncePerBar' | 'oncePerBarClose', webhook: 'https://...',
//	  message: 'BTC broke 100k' }
//
// Give watchlist: 'Main' instead of a symbol and the alert checks every symbol on that list (read
// fresh from the state each time, so edits to the list count). "Only once" then means once
// per symbol. Up to five conditions can be given as conditions: [...] with match 'all' or 'any'.
//
// Alerts are kept as the JSON objects the Node app keeps (backtest.Object, keys in order), so
// data/alerts.json and data/alert-log.json load from and save to the same files, byte for byte.
package alerts

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"tradecraft/internal/backtest"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
)

// Error is a refused request with its HTTP status.
type Error struct {
	Status int
	Msg    string
}

func (e *Error) Error() string { return e.Msg }

func bad(format string, a ...any) error { return &Error{Status: 400, Msg: fmt.Sprintf(format, a...)} }

// typeError is a JS TypeError: no status, so the server answers 500.
func typeError(msg string) error { return &Error{Status: 500, Msg: msg} }

// Triggers are how often an alert may fire.
var Triggers = []string{"once", "oncePerBar", "oncePerBarClose"}

// TriggerOncePerMinute fires an alert at most once a minute while its condition holds: TradingView's Once Per
// Minute, and its Every Time for a price alert.
const TriggerOncePerMinute = "oncePerMinute"

// Ops are the operators an alert condition can use.
var Ops = backtest.Ops

// maxLog is how many fired alerts the log keeps.
const maxLog = 500

// Probe is a short synthetic series, enough to check that every operand and indicator in a rule exists.
var Probe = func() []series.Candle {
	out := make([]series.Candle, 300)
	for t := range out {
		c := 100 + float64(10*math.Sin(float64(t)/7))
		out[t] = series.Candle{Time: int64(t) * 60, Open: c - 1, High: c + 2, Low: c - 2, Close: c, Volume: float64(1000 + t)}
	}
	return out
}()

// Manager holds the alerts, the log of fired ones and the evaluation loop.
type Manager struct {
	mu        sync.Mutex
	alerts    []*backtest.Object
	log       []*backtest.Object
	listeners map[int]func(*backtest.Object)
	nextID    int
	paces     map[string]*pace // by webhook
	state     *state.Store     // has the watchlists

	flightMu sync.Mutex
	flight   *flight
	edits    uint64           // with m.mu: how often an alert was added, edited or deleted, or all loaded
	kept     map[string]*kept // by symbol and timeframe; only a check, one at a time, uses it

	streamState
	from string // the data folder that Load read

	loopMu sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}

	// Candles loads bars to evaluate on; providers.GetCandles when nil.
	Candles func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, error)
	// Now is the clock; time.Now when nil.
	Now func() time.Time
	// Client sends webhooks, without following redirects; one with the app's transport and a 10 s timeout
	// when nil.
	Client *http.Client
}

type flight struct {
	done chan struct{}
	err  error
}

var (
	defaultOnce sync.Once
	defaultMgr  *Manager
)

// Default is the app's alert manager, loaded from the data folder on first use.
func Default() *Manager {
	defaultOnce.Do(func() {
		defaultMgr = New()
		defaultMgr.Load()
	})
	return defaultMgr
}

// New returns an empty manager; call Load to read the saved alerts.
func New() *Manager {
	m := &Manager{listeners: map[int]func(*backtest.Object){}, paces: map[string]*pace{}}
	m.hookCtx, m.hookCancel = context.WithCancel(context.Background())
	return m
}

// Load (re)reads data/alerts.json and data/alert-log.json, as the Node app does when it starts.
// A webhook that was pending when the last process stopped is marked NotSent, and never sent.
func (m *Manager) Load() {
	defer m.moved()
	a, l := readList("alerts"), readList("alert-log")
	pending := false
	for _, e := range l {
		if backtest.Prop(e, "webhook") == "pending" {
			e.Set("webhook", NotSent)
			pending = true
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.alerts {
		x.Set("active", false) // a check that is running may still have it
	}
	m.alerts, m.log = a, l
	m.from = store.DataDir
	m.edits++
	m.gen++ // a webhook under way doesn't write its outcome into this log
	if pending {
		if err := writeList("alert-log", l); err != nil {
			log.Printf("couldn't mark the alert webhooks that weren't sent in alert-log.json: %v", err)
		}
	}
}

// LoadIfMoved is Load when the data folder isn't the one the alerts were read from: a server made on another
// folder (the tests make many) doesn't check the alerts of the last one.
func (m *Manager) LoadIfMoved() {
	m.mu.Lock()
	moved := m.from != store.DataDir
	m.mu.Unlock()
	if moved {
		m.Load()
	}
}

// Files that were there and gave no list when they were read, by their paths. writeList moves a damaged one
// out of the way before it saves the list that takes its place, and saves nothing over one that couldn't be
// read at all.
var (
	damaged = map[string]bool{}
	unread  = map[string]error{}
)

// readList reads a list of objects. A file that can't be used is said in the log and stays as it is: the
// next save keeps it as <file>.bad-<unix seconds>, as state.json's does.
func readList(name string) []*backtest.Object {
	fileMu.Lock()
	defer fileMu.Unlock()
	out := []*backtest.Object{}
	file := store.Path(name)
	raw, err := os.ReadFile(file)
	delete(damaged, file)
	delete(unread, file)
	if errors.Is(err, fs.ErrNotExist) {
		return out
	}
	if err != nil {
		unread[file] = err
		log.Printf("couldn't read %s: %v. The file stays as it is, and nothing is saved there until TradeCraft is started again and can read it", file, err)
		return out
	}
	raw = bytes.TrimSpace(bytes.TrimPrefix(raw, []byte("\ufeff")))
	if len(raw) == 0 {
		log.Printf("%s is empty", file)
		return out
	}
	v, err := backtest.Decode(raw)
	list, ok := v.([]any)
	if err == nil && !ok {
		err = errors.New("it isn't a list")
	}
	if err != nil {
		damaged[file] = true
		log.Printf("%s can't be used: %v. TradeCraft starts without what it has. The next save keeps the file as %s.bad-<time>", file, err, filepath.Base(file))
		return out
	}
	for _, e := range list {
		if o, ok := e.(*backtest.Object); ok {
			out = append(out, o)
		}
	}
	return out
}

// keepDamaged renames a file that readList couldn't use to a name that is free. The caller holds fileMu.
func keepDamaged(file string) error {
	if unread[file] != nil {
		return fmt.Errorf("%s couldn't be read when TradeCraft started, so nothing is saved there", filepath.Base(file))
	}
	if !damaged[file] {
		return nil
	}
	for at := time.Now().Unix(); ; at++ {
		to := fmt.Sprintf("%s.bad-%d", file, at)
		if _, err := os.Lstat(to); err == nil {
			continue
		}
		if err := os.Rename(file, to); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("couldn't keep the %s that can't be read, so nothing is saved over it: %w", filepath.Base(file), err)
		}
		os.Chmod(to, 0o600)
		delete(damaged, file)
		log.Printf("the %s that couldn't be read is now %s", filepath.Base(file), to)
		return nil
	}
}

var fileMu sync.Mutex

// writeList saves a list the way the Node app's store.write does: JSON.stringify(value, null, 2),
// through a temp file. The file is its owner's only: a webhook's address is often a secret.
func writeList(name string, list []*backtest.Object) error {
	vals := make([]any, len(list))
	for i, o := range list {
		vals[i] = o
	}
	text, err := backtest.MarshalIndent(vals)
	if err != nil {
		return err
	}
	fileMu.Lock()
	defer fileMu.Unlock()
	file := store.Path(name)
	if err := keepDamaged(file); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", file, os.Getpid())
	os.Remove(tmp) // a crash may have left one, with its own mode
	if err := os.WriteFile(tmp, text, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, file); err != nil {
		os.Remove(tmp)
		if err := os.WriteFile(file, text, 0o600); err != nil {
			return err
		}
		return os.Chmod(file, 0o600)
	}
	return nil
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func isoTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

func uuid() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// save writes the alerts. Call with m.mu held.
func (m *Manager) save() error {
	err := writeList("alerts", m.alerts)
	if err == nil {
		m.dirty = false
	}
	return err
}

func cloneList(list []*backtest.Object) []*backtest.Object {
	out := make([]*backtest.Object, len(list))
	for i, o := range list {
		out[i] = o.Clone()
	}
	return out
}

// List returns a copy of every alert.
func (m *Manager) List() []*backtest.Object {
	m.mu.Lock()
	defer m.mu.Unlock()
	return cloneList(m.alerts)
}

// History returns a copy of the log of fired alerts, newest first.
func (m *Manager) History() []*backtest.Object {
	m.mu.Lock()
	defer m.mu.Unlock()
	return cloneList(m.log)
}

// ActiveCount is how many alerts are active (/api/health's "alerts").
func (m *Manager) ActiveCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, a := range m.alerts {
		if backtest.Truthy(backtest.Prop(a, "active")) {
			n++
		}
	}
	return n
}

// OnFire calls fn with each fired alert's log entry; the returned func stops it.
func (m *Manager) OnFire(fn func(event *backtest.Object)) (stop func()) {
	m.mu.Lock()
	id := m.nextID
	m.nextID++
	m.listeners[id] = fn
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		delete(m.listeners, id)
		m.mu.Unlock()
	}
}

// ConditionsOf lists an alert's conditions. Older alerts with a single left/op/right still work.
func ConditionsOf(a any) []any {
	if c, ok := backtest.Prop(a, "conditions").([]any); ok && len(c) > 0 {
		return c
	}
	return []any{backtest.NewObject("left", backtest.Prop(a, "left"), "op", backtest.Prop(a, "op"), "right", backtest.Prop(a, "right"))}
}

// jsWhite is JS's \s; Go's \s is ASCII only.
const jsWhite = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

var webhookRe = regexp.MustCompile(`(?i)^https?://[^` + jsWhite + `]+$`)

func isOp(v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	for _, op := range Ops {
		if op == s {
			return true
		}
	}
	return false
}

// Validate refuses an alert with a bad symbol, watchlist, match, trigger, webhook, operator or operand. Every
// condition is tried on Probe, so an unknown operand or indicator is caught up front.
func Validate(a *backtest.Object) error {
	if err := validTrigger(a); err != nil {
		return err
	}
	if err := validMessage(a); err != nil {
		return err
	}
	return validate(a)
}

// MaxMessage is how many characters an alert's message can have, and what is sent of one at most.
const MaxMessage = 4000

func validMessage(a *backtest.Object) error {
	if n := utf8.RuneCountInString(backtest.String(backtest.Prop(a, "message"))); n > MaxMessage {
		return bad("An alert's message can have up to %d characters, and this one has %d", MaxMessage, n)
	}
	return nil
}

// shortened is text up to MaxMessage characters.
func shortened(text string) string {
	n := 0
	for i := range text {
		if n == MaxMessage {
			return text[:i] + "…"
		}
		n++
	}
	return text
}

func validTrigger(a *backtest.Object) error {
	if t, _ := backtest.Prop(a, "trigger").(string); !slices.Contains(Triggers, t) {
		return bad("Unknown trigger %q. Use one of %s", backtest.String(backtest.Prop(a, "trigger")), strings.Join(Triggers, ", "))
	}
	return nil
}

// validate is Validate without the trigger and the message's length, which weren't always checked: a saved
// alert may have any.
func validate(a *backtest.Object) error {
	if a.Has("watchlist") {
		if w := backtest.Prop(a, "watchlist"); w != backtest.Undefined {
			if s, ok := w.(string); !ok || s == "" {
				return bad("watchlist must be the name of one of your watchlists")
			}
		}
	}
	if !backtest.Truthy(backtest.Prop(a, "watchlist")) {
		if s, ok := backtest.Prop(a, "symbol").(string); !ok || s == "" {
			return bad("An alert needs a symbol or a watchlist")
		}
	}
	conds := ConditionsOf(a)
	if len(conds) > 5 {
		return bad("An alert can have up to 5 conditions")
	}
	match := orValue(backtest.Prop(a, "match"), "all")
	if match != "all" && match != "any" {
		return bad(`match must be "all" or "any"`)
	}
	if w := backtest.Prop(a, "webhook"); backtest.Truthy(w) && !webhookRe.MatchString(backtest.String(w)) {
		return bad("Webhook must be an http(s) URL")
	}
	var inds any
	if v := backtest.Prop(a, "indicators"); backtest.Truthy(v) {
		inds = v
	}
	for _, c := range conds {
		if c == nil {
			return typeError("Cannot read properties of null (reading 'right')")
		}
		r := backtest.Prop(c, "right")
		if backtest.IsNullish(r) || r == "" {
			return bad("An alert needs something to compare against")
		}
		if op := backtest.Prop(c, "op"); !isOp(op) {
			return bad("Unknown operator %q. Use one of %s", backtest.String(op), strings.Join(Ops, ", "))
		}
		test, err := backtest.ConditionFn(Probe, inds, nil)(c)
		if err == nil {
			_, err = test(len(Probe) - 1)
		}
		if err != nil {
			return bad("%s", err.Error())
		}
	}
	return nil
}

// orValue is a || b.
func orValue(a, b any) any {
	if backtest.Truthy(a) {
		return a
	}
	return b
}

// orNullish is a ?? b.
func orNullish(a, b any) any {
	if backtest.IsNullish(a) {
		return b
	}
	return a
}

// Sender is who makes or edits an alert.
type Sender int

const (
	// Host is this computer: its pages, the command line and the desktop app.
	Host Sender = iota
	// Paired is a browser paired with this computer from another one.
	Paired
)

// pairedMark is the key that marks an alert that a paired browser made or edited last. Its webhook messages have
// a pace of their own (hold), so that they can't hold back the owner's. Only AddAs and UpdateAs set it or take
// it off, whatever the body sent has.
const pairedMark = "pairedEdit"

// MaxSize is how large an alert can be as JSON when it is made or edited, in bytes. A generic webhook gets the
// whole alert.
const MaxSize = 64 << 10

// tooLarge refuses a that is over MaxSize.
func tooLarge(a *backtest.Object) error {
	if n := sizeOf(a); n > MaxSize {
		return bad("An alert can be up to %d KB, and this one is %d KB", MaxSize>>10, (n+1023)>>10)
	}
	return nil
}

// sizeOf is how large a is as JSON, without lastBars, which the server writes itself, one key for each symbol of
// a watchlist that fired.
func sizeOf(a *backtest.Object) int {
	if a.Has("lastBars") {
		a = a.Clone()
		a.Delete("lastBars")
	}
	b, err := backtest.Marshal(a)
	if err != nil {
		return 0
	}
	return len(b)
}

// Add creates an alert from the request body (a JSON object) and saves it, as the host.
func (m *Manager) Add(input any) (*backtest.Object, error) { return m.AddAs(input, Host) }

// AddAs creates an alert from the request body (a JSON object) that by sent, and saves it.
func (m *Manager) AddAs(input any, by Sender) (*backtest.Object, error) {
	in, ok := input.(*backtest.Object)
	if !ok {
		if mp, isMap := input.(map[string]any); isMap {
			in = backtest.ToObject(mp)
		} else {
			return nil, bad("Send the alert as a JSON object")
		}
	}
	p := func(k string) any { return backtest.Prop(in, k) }
	conds, isList := p("conditions").([]any)
	var first any = backtest.Undefined
	if isList && len(conds) > 0 {
		first = conds[0]
	}
	c0 := func(k string) any {
		if backtest.IsNullish(first) {
			return backtest.Undefined
		}
		return backtest.Prop(first, k)
	}
	symbol, watchlist := p("symbol"), p("watchlist")
	if backtest.Truthy(watchlist) {
		symbol = ""
	} else {
		watchlist = backtest.Undefined
	}
	var conditions any = backtest.Undefined
	if isList {
		conditions = conds
	}
	indicators := orValue(p("indicators"), backtest.NewObject())
	a := backtest.NewObject(
		"id", uuid(),
		"symbol", symbol,
		"watchlist", watchlist,
		"tf", orValue(p("tf"), "1m"),
		"left", orNullish(p("left"), orNullish(c0("left"), "close")),
		"op", orValue(p("op"), orValue(c0("op"), "crossesAbove")),
		"right", orNullish(p("right"), c0("right")),
		"conditions", conditions,
		"match", orValue(p("match"), "all"),
		"indicators", indicators,
		"trigger", orValue(p("trigger"), "once"),
		"webhook", orValue(p("webhook"), ""),
		"message", orValue(p("message"), ""),
		"active", true,
		"createdAt", isoTime(m.now()),
		"lastBar", nil,
		"fired", 0.0,
	)
	if by == Paired {
		a.Set(pairedMark, true)
	}
	if err := Validate(a); err != nil {
		return nil, err
	}
	if err := tooLarge(a); err != nil {
		return nil, err
	}
	defer m.moved()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.alerts = append(m.alerts, a)
	m.edits++
	if err := m.save(); err != nil {
		return nil, err
	}
	return a.Clone(), nil
}

// Update applies a patch to an alert (its id can't change) and saves it, as the host.
func (m *Manager) Update(id string, patch *backtest.Object) (*backtest.Object, error) {
	return m.UpdateAs(id, patch, Host)
}

// onOff is whether patch only switches an alert on or off, as the Stop and Restart buttons do: active, and
// lastBar and lastBars set to nothing. Such a patch makes an alert no larger than a few bytes.
func onOff(patch *backtest.Object) bool {
	for _, k := range patch.Keys() {
		v := backtest.Prop(patch, k)
		switch k {
		case "active":
			if _, ok := v.(bool); !ok {
				return false
			}
		case "lastBar":
			if v != nil {
				return false
			}
		case "lastBars":
			if o, ok := v.(*backtest.Object); !ok || len(o.Keys()) > 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// UpdateAs applies a patch that by sent to an alert (its id can't change) and saves it. An alert larger than
// MaxSize is refused when the patch makes it larger, unless it only switches it on or off, so that one saved
// before there was a limit can be stopped and shortened. lastBars can only be emptied. A paired browser's edit
// marks the alert, and one of the host's takes the mark off; switching it on or off leaves the mark as it is.
func (m *Manager) UpdateAs(id string, patch *backtest.Object, by Sender) (*backtest.Object, error) {
	defer m.moved()
	m.mu.Lock()
	defer m.mu.Unlock()
	var a *backtest.Object
	for _, x := range m.alerts {
		if backtest.StrictEqual(backtest.Prop(x, "id"), id) {
			a = x
			break
		}
	}
	if a == nil {
		return nil, &Error{Status: 404, Msg: "No such alert"}
	}
	merged := a.Clone()
	for _, k := range patch.Keys() {
		merged.Set(k, backtest.Prop(patch, k))
	}
	for k, valid := range map[string]func(*backtest.Object) error{"trigger": validTrigger, "message": validMessage} {
		if patch.Has(k) && !same(backtest.Prop(patch, k), backtest.Prop(a, k)) {
			if err := valid(merged); err != nil {
				return nil, err
			}
		}
	}
	if err := validate(merged); err != nil {
		return nil, err
	}
	if v := backtest.Prop(patch, "lastBars"); !backtest.IsNullish(v) {
		if o, ok := v.(*backtest.Object); !ok || len(o.Keys()) > 0 {
			return nil, bad("lastBars is written by the server: an edit can only empty it")
		}
	}
	onOff := onOff(patch)
	if err := tooLarge(merged); err != nil && !onOff && sizeOf(merged) > sizeOf(a) {
		return nil, err
	}
	was := backtest.Prop(a, pairedMark) == true // before the patch, which may have the key too
	for _, k := range patch.Keys() {
		a.Set(k, backtest.Clone(backtest.Prop(patch, k)))
	}
	a.Set("id", id)
	m.edits++
	if onOff && was || !onOff && by == Paired {
		a.Set(pairedMark, true)
	} else {
		a.Delete(pairedMark)
	}
	if err := m.save(); err != nil {
		return nil, err
	}
	return a.Clone(), nil
}

// same reports whether two values are the same JSON.
func same(a, b any) bool {
	x, err := backtest.Marshal(a)
	y, err2 := backtest.Marshal(b)
	return err == nil && err2 == nil && bytes.Equal(x, y)
}

// Remove deletes an alert (no error when there is none) and saves.
func (m *Manager) Remove(id string) error {
	defer m.moved()
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.alerts[:0:0]
	for _, a := range m.alerts {
		if !backtest.StrictEqual(backtest.Prop(a, "id"), id) {
			kept = append(kept, a)
		} else {
			a.Set("active", false) // a check that is running may still have it
		}
	}
	m.alerts = kept
	m.edits++
	return m.save()
}

var opWords = map[string]string{
	">": "is above", "<": "is below", ">=": "is at or above", "<=": "is at or below",
	"crossesAbove": "crosses above", "crossesBelow": "crosses below", "crosses": "crosses",
}

// Describe is the alert's text: its message, or its conditions in words.
func Describe(a *backtest.Object, symbol any) string {
	name := func(o any) string {
		if backtest.IsObject(o) && backtest.Truthy(backtest.Prop(o, "line")) {
			return "your drawn line"
		}
		return backtest.String(o)
	}
	if msg := backtest.Prop(a, "message"); backtest.Truthy(msg) {
		if backtest.Truthy(backtest.Prop(a, "watchlist")) {
			return backtest.String(symbol) + ": " + backtest.String(msg)
		}
		return backtest.String(msg)
	}
	var parts []string
	for _, c := range ConditionsOf(a) {
		op := backtest.Prop(c, "op")
		word := backtest.String(op)
		if s, ok := op.(string); ok && opWords[s] != "" {
			word = opWords[s]
		}
		parts = append(parts, name(backtest.Prop(c, "left"))+" "+word+" "+name(backtest.Prop(c, "right")))
	}
	join := " and "
	if backtest.Prop(a, "match") == "any" {
		join = " or "
	}
	return backtest.String(symbol) + " " + backtest.String(backtest.Prop(a, "tf")) + ": " + strings.Join(parts, join)
}

// NotSent is what the log says of a webhook that was pending when TradeCraft stopped: it is never sent later,
// as the alert may have been seen by then.
const NotSent = "not sent: TradeCraft stopped before sending it"

// fire logs one alert firing, sends its webhook and tells the listeners. Call with m.mu held; it lets go of the
// lock while the webhook is sent and the listeners run.
func (m *Manager) fire(a *backtest.Object, bar series.Candle, symbol any) error {
	return m.fireFresh(a, bar, symbol, series.Freshness{})
}

// fireFresh is fire with the freshness of the price that fired it. What it does is written before it is sent
// (overview decision 7a): the alert's new state goes to alerts.json first, then the event to alert-log.json with
// its webhook "pending", and only then is the webhook sent and the listeners told, so that a crash never fires
// the alert again and a webhook is sent at most once. When either file can't be written nothing is sent.
func (m *Manager) fireFresh(a *backtest.Object, bar series.Candle, symbol any, fresh series.Freshness) error {
	price := bar.Close
	text := "Alert: " + shortened(Describe(a, symbol)) + " (price " + backtest.NumString(price) + ")"
	event := backtest.NewObject(
		"id", uuid(),
		"alertId", backtest.Prop(a, "id"),
		"symbol", symbol,
		"tf", backtest.Prop(a, "tf"),
		"text", text,
		"price", price,
		"barTime", float64(bar.Time),
		"at", isoTime(m.now()),
	)
	if fresh.Kind != "" {
		event.Set("fresh", freshObject(fresh))
	}
	at, _ := event.Get("at")
	a.Set("fired", backtest.Num(backtest.Prop(a, "fired"))+1)
	a.Set("lastFiredAt", at)
	if backtest.Prop(a, "trigger") == "once" && !backtest.Truthy(backtest.Prop(a, "watchlist")) {
		a.Set("active", false)
	}
	saved := m.save()
	hook := backtest.Prop(a, "webhook")
	send := false
	switch {
	case !backtest.Truthy(hook):
	case saved != nil:
		event.Set("webhook", "not sent: the alert couldn't be saved first")
	default:
		if held := m.hold(backtest.String(hook), paceOf(a)); held != "" {
			event.Set("webhook", held)
		} else {
			event.Set("webhook", "pending")
			send = true
		}
	}
	m.log = append([]*backtest.Object{event}, m.log...)
	if len(m.log) > maxLog {
		m.log = m.log[:maxLog]
	}
	logged := writeList("alert-log", m.log)
	if saved != nil || logged != nil {
		if send {
			event.Set("webhook", "not sent: the alert log couldn't be saved first")
		}
		return errors.Join(saved, logged)
	}
	gen, ctx := m.gen, m.hookCtx
	listeners := make([]func(*backtest.Object), 0, len(m.listeners))
	for _, fn := range m.listeners {
		listeners = append(listeners, fn)
	}
	var payload *backtest.Object
	if send {
		payload = backtest.NewObject("alert", a.Clone(), "event", event.Clone())
	}
	m.mu.Unlock()
	var err error
	if send {
		if e := m.sendWebhook(ctx, backtest.String(hook), text, payload); e != nil {
			err = errors.New("failed: " + e.Error())
		}
	}
	m.mu.Lock()
	if send && m.gen == gen { // after Stop or Load the entry stays pending, and the next start says it wasn't sent
		if err != nil {
			event.Set("webhook", err.Error())
		} else {
			event.Set("webhook", "sent")
		}
		err = writeList("alert-log", m.log)
	} else {
		err = nil
	}
	told := event.Clone()
	m.mu.Unlock()
	for _, fn := range listeners {
		fn(told.Clone())
	}
	m.mu.Lock()
	return err
}

// freshObject is f as the JSON of an alert's event.
func freshObject(f series.Freshness) *backtest.Object {
	o := backtest.NewObject("kind", string(f.Kind))
	if f.DelayMin > 0 {
		o.Set("delayMin", float64(f.DelayMin))
	}
	for _, kv := range [][2]string{{"venue", f.Venue}, {"source", f.Source}, {"reason", f.Reason}, {"fix", f.Fix}} {
		if kv[1] != "" {
			o.Set(kv[0], kv[1])
		}
	}
	return o
}

// Evaluate checks every active alert once. Overlapping calls share one run: the timer and a manual
// "check now" must not both fire a "once" alert.
func (m *Manager) Evaluate(ctx context.Context) error {
	m.flightMu.Lock()
	if f := m.flight; f != nil {
		m.flightMu.Unlock()
		<-f.done
		return f.err
	}
	f := &flight{done: make(chan struct{})}
	m.flight = f
	m.flightMu.Unlock()
	defer func() {
		m.flightMu.Lock()
		m.flight = nil
		m.flightMu.Unlock()
		close(f.done)
	}()
	f.err = m.evaluateOnce(ctx)
	return f.err
}

// candles loads the newest limit bars of symbol, with its id as the source has it and whether the source has
// none before them.
func (m *Manager) candles(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	// Behind a chart on screen, live polls and the watchlist when a source is short.
	ctx = providers.WithPriority(ctx, providers.PriorityAlerts)
	if m.Candles != nil {
		c, err := m.Candles(ctx, symbol, tf, limit)
		return series.Chart{Symbol: symbol, Candles: c}, err
	}
	return providers.GetCandles(ctx, symbol, tf, limit)
}

// UseState says which state has the watchlists. Without one, or with nil, an alert on a watchlist checks
// nothing.
func (m *Manager) UseState(st *state.Store) {
	m.mu.Lock()
	m.state = st
	m.mu.Unlock()
	m.watchState()
	m.moved()
}

// watchlists is the watchlists as they are now.
func (m *Manager) watchlists() any {
	m.mu.Lock()
	st := m.state
	m.mu.Unlock()
	if st == nil {
		return nil
	}
	v, err := backtest.Decode(st.Get("watchlists"))
	if err != nil {
		return nil
	}
	return v
}

// group is the alerts that check one symbol on one timeframe, which share its bars.
type group struct {
	key, symbol, tf string
	alerts          []*backtest.Object
	lists           []string // by alert: the watchlist it checks the symbol for, "" for none
	needs           []Needs  // by alert
	want            int      // the bars to load: what the alert that needs the most needs
	ask             int      // what this check asks for
	poll            bool     // ask is the newest bars, to add to those kept
}

// still is whether g's alert i is still active and checks g's symbol and timeframe, as it did when the check
// began. Call with m.mu held: an edit, or a delete, may have come while the bars loaded or a webhook was sent.
func (g *group) still(i int) bool {
	a := g.alerts[i]
	list := ""
	if w := backtest.Prop(a, "watchlist"); backtest.Truthy(w) {
		list = backtest.String(w)
	}
	return backtest.Truthy(backtest.Prop(a, "active")) && backtest.String(backtest.Prop(a, "tf")) == g.tf &&
		list == g.lists[i] && (list != "" || backtest.String(backtest.Prop(a, "symbol")) == g.symbol)
}

// settled is whether bars give every alert of g the values that a chart with a long history has on the bar it
// goes by and the one before.
func (g *group) settled(k *kept) bool {
	i := len(k.bars) - 1
	for _, n := range g.needs {
		n = n.Of(k.id)
		if !n.settled(k.bars, i, k.first) || !n.settled(k.bars, i-1, k.first) {
			return false
		}
	}
	return true
}

func (m *Manager) evaluateOnce(ctx context.Context) error {
	lists := m.watchlists()
	var groups []*group
	byKey := map[string]*group{}
	now := m.now()
	m.mu.Lock()
	for _, a := range m.alerts {
		if !backtest.Truthy(backtest.Prop(a, "active")) {
			continue
		}
		var symbols []any
		if w := backtest.Prop(a, "watchlist"); backtest.Truthy(w) {
			list, _ := backtest.Prop(lists, backtest.String(w)).([]any)
			for _, s := range list {
				dup := false
				for _, x := range symbols {
					if backtest.StrictEqual(x, s) {
						dup = true
						break
					}
				}
				if !dup {
					symbols = append(symbols, s)
				}
			}
		} else {
			symbols = []any{backtest.Prop(a, "symbol")}
		}
		for _, s := range symbols {
			symbol, tf := backtest.String(s), backtest.String(backtest.Prop(a, "tf"))
			k := symbol + "|" + tf
			g := byKey[k]
			if g == nil {
				g = &group{key: k, symbol: symbol, tf: tf, want: MinBars}
				byKey[k] = g
				groups = append(groups, g)
			}
			n := NeedsOf(backtest.Prop(a, "indicators"), ConditionsOf(a), symbol, tf)
			list := ""
			if w := backtest.Prop(a, "watchlist"); backtest.Truthy(w) {
				list = backtest.String(w)
			}
			g.alerts, g.lists, g.needs = append(g.alerts, a), append(g.lists, list), append(g.needs, n)
			g.want = max(g.want, n.Load(now))
		}
	}
	m.mu.Unlock()
	if m.kept == nil {
		m.kept = map[string]*kept{}
	}
	for k := range m.kept {
		if byKey[k] == nil {
			delete(m.kept, k) // no alert checks it any more
		}
	}
	// The checks that ask for few bars go first, so that a long load holds back no other alert.
	for _, g := range groups {
		t, _ := series.ParseTf(g.tf)
		g.ask = m.kept[g.key].poll(t.Seconds, now, g.want)
		if g.poll = g.ask > 0; !g.poll {
			g.ask = g.want
		}
	}
	slices.SortStableFunc(groups, func(a, b *group) int { return a.ask - b.ask })

	failed := map[*backtest.Object]string{}
	checked := map[*backtest.Object]bool{}
	for _, g := range groups {
		if ctx.Err() != nil {
			break
		}
		if g.tf == "" {
			continue // JS getCandles refuses an empty timeframe; Go's would default it to 1D
		}
		k := m.bars(ctx, g)
		if k == nil {
			continue
		}
		// The conditions are worked out on copies, without m.mu, and again with it for an alert that was added,
		// edited or deleted meanwhile.
		m.mu.Lock()
		edits, copies := m.edits, cloneList(g.alerts)
		m.mu.Unlock()
		now := m.now()
		verdicts := make([]verdict, len(copies))
		for i, a := range copies {
			verdicts[i] = judge(a, k, g.needs[i].Of(k.id), now)
		}
		m.mu.Lock()
		for i, a := range g.alerts {
			if !g.still(i) {
				continue // stopped, deleted or moved while the check ran
			}
			checked[a] = true
			v := verdicts[i]
			if m.edits != edits { // fire lets go of m.mu while a webhook is sent
				v = judge(a, k, g.needs[i].Of(k.id), now)
			}
			if err := m.settle(a, v, g.symbol); err != nil && failed[a] == "" {
				failed[a] = err.Error()
			}
		}
		m.mu.Unlock()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for a := range checked {
		if msg := failed[a]; msg != "" {
			a.Set("error", msg)
		} else {
			a.Delete("error")
		}
	}
	return m.save()
}

// bars are g's bars for this check: those kept from the last one with the newest added, or a full load when
// there are none, they don't join on, or they are too few for an alert and the source may have more. nil when
// the source gave none.
func (m *Manager) bars(ctx context.Context, g *group) *kept {
	var k *kept
	now := m.now()
	if g.poll {
		k = m.kept[g.key]
		newer, err := m.candles(ctx, g.symbol, g.tf, g.ask)
		if err != nil {
			return nil // the next check tries again, and the bars stay
		}
		if k.join(newer.Candles) {
			k.asked = now
		} else {
			k = nil
		}
	}
	if k != nil && !k.first && len(k.bars) < g.want && !(k.short && now.Sub(k.loaded) < retryShort) && !g.settled(k) {
		k = nil
	}
	if k == nil {
		c, err := m.candles(ctx, g.symbol, g.tf, g.want)
		if err != nil || len(c.Candles) < 3 {
			delete(m.kept, g.key)
			return nil
		}
		k = &kept{id: c.Symbol, bars: c.Candles, first: c.Reached, short: !c.Reached && len(c.Candles) < g.want, loaded: now, asked: now}
	}
	k.trim(g.want)
	m.kept[g.key] = k
	return k
}

// verdict is what an alert's conditions say on the bar that its trigger goes by.
type verdict struct {
	bars  []series.Candle // the bars it went by
	ok    bool
	err   error // a condition that can't be built or tested
	short error // why a condition's indicators have no value there
}

// judge works out a's conditions on the bars that its own indicators need of k's, at now. A condition whose
// indicators the bars give no value on its bar is neither true nor false: with match "all" the alert doesn't
// fire, with "any" the others may fire it, and short says why. It only reads a, so it runs on a copy without
// m.mu: an indicator over many bars takes time, and the API waits while m.mu is held.
func judge(a *backtest.Object, k *kept, needs Needs, now time.Time) (v verdict) {
	j := prepare(a, k, needs, now)
	v.bars = j.bars
	if j.err != nil {
		v.err = j.err
		return v
	}
	i := len(j.bars) - 1
	if backtest.Prop(a, "trigger") == "oncePerBarClose" {
		i = len(j.bars) - 2
	}
	v.ok, v.short, v.err = j.at(i)
	return v
}

// judging is an alert's conditions built on the bars that its indicators need, to be worked out on any of them.
type judging struct {
	bars  []series.Candle
	first bool // the source has no bars before bars[0]
	conds []any
	tests []func(int) (bool, error)
	needs Needs
	tf    string
	any   bool
	err   error // a condition that can't be built
}

// prepare builds a's conditions on the bars that its own indicators need of k's, at now.
func prepare(a *backtest.Object, k *kept, needs Needs, now time.Time) *judging {
	bars, first := k.bars, k.first
	if w := needs.Load(now); w < len(bars) {
		bars, first = bars[len(bars)-w:], false // what this alert needs, not the most of its symbol's alerts
	}
	j := &judging{bars: bars, first: first, needs: needs, tf: backtest.String(backtest.Prop(a, "tf")), any: backtest.Prop(a, "match") == "any"}
	var inds any
	if x := backtest.Prop(a, "indicators"); !backtest.IsNullish(x) {
		inds = x
	}
	build := backtest.ConditionFn(bars, inds, backtest.On(k.id, j.tf))
	for _, c := range ConditionsOf(a) {
		t, err := build(c)
		if err != nil {
			j.err = err
			return j
		}
		j.conds, j.tests = append(j.conds, c), append(j.tests, t)
	}
	return j
}

// at is whether the conditions hold on bar i. short says why one of them has no value there.
func (j *judging) at(i int) (ok bool, short, err error) {
	some, all := false, true
	for n, c := range j.conds {
		if why := j.needs.Short(c, j.bars, i, j.first, j.tf); why != "" {
			if short == nil {
				short = errors.New(why)
			}
			all = false
			continue
		}
		hit, err := j.tests[n](i)
		if err != nil {
			return false, short, err
		}
		some, all = some || hit, all && hit
	}
	if j.any {
		return some, short, nil
	}
	return all, short, nil
}

// settle fires a if v holds and its trigger lets it, and returns what a's error is to say. Call with m.mu held.
func (m *Manager) settle(a *backtest.Object, v verdict, symbol string) error {
	if v.err != nil {
		return v.err
	}
	fired, err := m.decide(a, v.bars, symbol, func(int) (bool, error) { return v.ok, nil })
	if err == nil {
		err = fired
	}
	if err == nil {
		err = v.short
	}
	return err
}

// decide fires a on its bar if test holds there and its trigger lets it. fired is the error of firing. Call with
// m.mu held.
func (m *Manager) decide(a *backtest.Object, bars []series.Candle, symbol string, test func(int) (bool, error)) (fired, err error) {
	trigger := backtest.Prop(a, "trigger")
	i := len(bars) - 1
	if trigger == "oncePerBarClose" {
		i = len(bars) - 2
	}
	bar := bars[i]
	barTime := float64(bar.Time)
	if backtest.Truthy(backtest.Prop(a, "watchlist")) {
		last, ok := backtest.Prop(a, "lastBars").(*backtest.Object)
		if !ok {
			last = backtest.NewObject()
			a.Set("lastBars", last)
		}
		if trigger == "once" {
			if last.Has(symbol) {
				return nil, nil
			}
		} else if backtest.StrictEqual(backtest.Prop(last, symbol), barTime) {
			return nil, nil
		}
		if ok, err := test(i); err != nil || !ok {
			return nil, err
		}
		last.Set(symbol, barTime)
		return m.fire(a, bar, symbol), nil
	}
	if !backtest.Truthy(backtest.Prop(a, "active")) {
		return nil, nil
	}
	if trigger != "once" && backtest.StrictEqual(backtest.Prop(a, "lastBar"), barTime) {
		return nil, nil
	}
	ok, err := test(i)
	if err != nil || !ok {
		return nil, err
	}
	a.Set("lastBar", barTime)
	return m.fire(a, bar, backtest.Prop(a, "symbol")), nil
}

// Start runs Evaluate every interval (15 s in the app), the first time 2 s from now. A second Start
// does nothing until Stop.
func (m *Manager) Start(interval time.Duration) {
	m.loopMu.Lock()
	defer m.loopMu.Unlock()
	if m.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	m.cancel, m.done = cancel, done
	go func() {
		defer close(done)
		t := time.NewTimer(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			m.Evaluate(ctx)
			t.Reset(interval)
		}
	}()
}

// Stop ends the loop Start began, waiting for a check in progress to finish, and the checks as prices arrive
// that UseHub began: their subscriptions end, a webhook under way is cancelled and its log entry stays pending,
// and what the checks changed is written.
func (m *Manager) Stop() {
	m.loopMu.Lock()
	cancel, done := m.cancel, m.done
	m.cancel, m.done = nil, nil
	m.loopMu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
	m.stopFeed()
}
