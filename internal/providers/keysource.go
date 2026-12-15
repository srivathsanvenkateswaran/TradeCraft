package providers

// The user's keys as the providers see them: a KeySource set at start (the app's key store, internal/keys),
// and data/feeds.json after it. The providers never write a key anywhere, and what they say of one is
// whether it works.

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"tradecraft/internal/httpx"
)

// KeySource gives the user's keys: a field's value and where it is from. *keys.Keys is one.
type KeySource interface {
	Get(provider, field string) (value, from string, ok bool)
}

// keySource is what SetKeys set.
var keySource atomic.Pointer[KeySource]

// SetKeys sets where the providers read keys; nil is data/feeds.json only.
func SetKeys(k KeySource) {
	if k == nil {
		keySource.Store(nil)
	} else {
		keySource.Store(&k)
	}
	hostSources.Store(nil)
}

// storeKey is a field of the KeySource, "" without one.
func storeKey(provider, field string) string {
	if k := keySource.Load(); k != nil {
		v, _, _ := (*k).Get(provider, field)
		return v
	}
	return ""
}

// fromFeeds is KeyValue's from for a key that only data/feeds.json has.
const fromFeeds = "feeds.json"

// KeyValue is a provider's field and where it is from: the KeySource's answer, then data/feeds.json's.
func KeyValue(provider, field string) (value, from string, ok bool) {
	if k := keySource.Load(); k != nil {
		if v, from, ok := (*k).Get(provider, field); ok && v != "" {
			return v, from, true
		}
	}
	// The file's key only when it is the one in use.
	c, f := feedConfig(), fileFeeds()
	v := ""
	switch {
	case provider == "alpaca" && c.alpaca != nil && c.alpaca == f.alpaca:
		v = map[string]string{"keyId": f.alpaca.KeyID, "secretKey": f.alpaca.SecretKey, "feed": f.alpaca.Feed}[field]
	case provider == "massive" && c.polygon != nil && c.polygon == f.polygon:
		v = map[string]string{"apiKey": f.polygon.APIKey, "plan": f.polygon.Plan}[field]
	case provider == "oanda" && c.oanda != nil && c.oanda == f.oanda:
		v = map[string]string{"token": f.oanda.Token, "account": f.oanda.Account}[field]
	}
	return v, fromFeeds, v != ""
}

// Lookup is the provider registered as id, nil for none.
func Lookup(id string) Provider { return lookup(id) }

// Declared is p's declaration on the user's plan.
func Declared(p Provider) Declaration { return declared(p) }

// keyPresent is whether every field a key of p needs is there: those without a set of choices.
func keyPresent(p Provider) bool {
	fields := p.Fields()
	for _, f := range fields {
		if len(f.Options) == 0 {
			if _, _, ok := KeyValue(p.ID(), f.Name); !ok {
				return false
			}
		}
	}
	return len(fields) > 0
}

// usable is whether p can be asked with the key there is: all of its fields, or a daily login that holds (a
// server may be given the day's token alone, in the environment).
func usable(p Provider) bool {
	if s, ok := p.(*source); ok && s.login != nil && loginNow().Before(s.login.expires()) {
		return true
	}
	return keyPresent(p)
}

// KeyChanged is called after a provider's key was set or removed: what rested because of the old key is asked
// again, and no answer it gave is shown from memory.
func KeyChanged(id string) {
	keyIsNew(id)
	keyChangedStore(id)
	if c := catalogues[id]; c != nil {
		c.keyChanged()
	}
}

// KeyArrived is KeyChanged for a key that is the same as before and could only now be read: what the provider listed
// for it stays.
func KeyArrived(id string) {
	keyIsNew(id)
	keyArrivedStore(id)
	if c := catalogues[id]; c != nil {
		c.keyArrived()
	}
}

func keyIsNew(id string) {
	keyOutcomeMu.Lock()
	delete(keyOutcomes, id)
	keyGens[id]++
	keyOutcomeMu.Unlock()
	restFor(id, "", time.Time{}, "", 0)
	restFor(id, keyRest, time.Time{}, "", 0)
	ActiveLimiter().recheck(id)
	hostSources.Store(nil)
	httpx.Shared.ForgetPrefix("candles:")
	httpx.Shared.ForgetPrefix(id + ":")
}

// ---------- removing a key ----------

var (
	forgetMu    sync.Mutex
	forgetHooks = map[int]func(provider string) error{}
	forgetSeq   int
)

// OnForget adds what deletes the data a provider's key fetched, which Forget runs; undo takes it out again.
func OnForget(fn func(provider string) error) (undo func()) {
	forgetMu.Lock()
	defer forgetMu.Unlock()
	forgetSeq++
	n := forgetSeq
	forgetHooks[n] = fn
	return func() {
		forgetMu.Lock()
		delete(forgetHooks, n)
		forgetMu.Unlock()
	}
}

// Forget deletes the data that provider's key fetched, before the key is removed: some providers' terms ask
// for it, and doing it for all of them is one rule. Every hook runs, whatever the one before it said.
func Forget(provider string) error {
	forgetMu.Lock()
	var hooks []func(string) error
	for n := 1; n <= forgetSeq; n++ {
		if fn := forgetHooks[n]; fn != nil {
			hooks = append(hooks, fn)
		}
	}
	forgetMu.Unlock()
	var errs []error
	for _, fn := range hooks {
		errs = append(errs, fn(provider))
	}
	return errors.Join(errs...)
}

// ---------- how a key is doing ----------

// The states of a provider's key.
const (
	StateNotSet    = "not-set"
	StateNotTested = "not-tested" // set, and the provider hasn't answered yet, for or against it
	StateWorks     = "works"
	StateRefused   = "refused"
	StateExpired   = "expired" // a daily login that is over
	StateResting   = "resting"
)

// KeyState is how a provider's key is doing.
type KeyState struct {
	State   string
	Message string    // why, when it doesn't work; never the key
	Until   time.Time // when a resting source comes back
	Login   time.Time // when a daily login ends or ended, zero for none
}

// keyOutcome is what a provider last said of its key.
type keyOutcome struct {
	state, message string
}

var (
	keyOutcomeMu sync.Mutex
	keyOutcomes  = map[string]keyOutcome{}
	keyGens      = map[string]int{} // how many times each provider's key has changed
)

func keyGen(id string) int {
	keyOutcomeMu.Lock()
	defer keyOutcomeMu.Unlock()
	return keyGens[id]
}

// noteKey keeps what an answer said of id's key.
func noteKey(id, state, message string) {
	keyOutcomeMu.Lock()
	keyOutcomes[id] = keyOutcome{state, message}
	keyOutcomeMu.Unlock()
}

// KeyStateOf is how p's key is doing, from what it answered last.
func KeyStateOf(p Provider) KeyState {
	id := p.ID()
	if !keyPresent(p) && !usable(p) {
		return KeyState{State: StateNotSet}
	}
	var st KeyState
	if s, ok := p.(*source); ok && s.login != nil {
		st.Login = s.login.expires()
		if !loginNow().Before(st.Login) {
			st.State, st.Message = StateExpired, s.login.ask
			return st
		}
	}
	if r, ok := restOf(id, keyRest); ok {
		st.State, st.Message, st.Until = StateResting, r.why, r.until
		if r.status == 401 || r.status == 403 {
			st.State, st.Until = StateRefused, time.Time{}
		}
		return st
	}
	keyOutcomeMu.Lock()
	o, ok := keyOutcomes[id]
	keyOutcomeMu.Unlock()
	if !ok {
		st.State = StateNotTested
		return st
	}
	st.State, st.Message = o.state, RedactText(o.message)
	return st
}

// ProbeKey asks a provider once whether the user's key works, which KeyStateOf then says.
func ProbeKey(ctx context.Context, id string) error {
	p := lookup(id)
	if p == nil {
		return badInput("there is no source %q", id)
	}
	// A key that was refused rests a minute, which a test asked for by hand doesn't wait out.
	for _, at := range []string{"", keyRest} {
		if r, ok := restOf(id, at); ok && (r.status == 401 || r.status == 403) {
			restFor(id, at, time.Time{}, "", 0)
		}
	}
	for _, h := range p.Declare(nil).Hosts {
		httpx.SetHostDown(h, false)
	}
	gen := keyGen(id)
	err := p.Probe(ctx)
	if keyGen(id) != gen {
		return err // another key was set meanwhile
	}
	switch st := errStatus(err); {
	case err == nil:
		noteKey(id, StateWorks, "")
	case isCancel(err):
		return err
	case st == 401 || st == 403:
		// What a probe asks for is on every plan, so a 403 is the key's.
		noteKey(id, StateRefused, err.Error())
	default:
		noteKey(id, StateNotTested, err.Error())
	}
	return err
}
