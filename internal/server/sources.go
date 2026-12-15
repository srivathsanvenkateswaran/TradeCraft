package server

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/instance"
	"tradecraft/internal/keys"
	"tradecraft/internal/providers"
	"tradecraft/internal/store"
)

// Sources is the user's keys beside the providers that take them: what Settings › Data, /api/sources and
// `tradecraft keys` show and change. It gives a key out masked only. Who may change one is its callers' to
// check (routes_sources.go), and so is the data folder's lock.
type Sources struct {
	keys *keys.Keys

	// changing is held by a Set, a Remove and a login for as long as each changes the key: a login that is under way
	// when the key is removed would else keep its token without it.
	changing sync.Mutex

	mu     sync.Mutex
	tested map[string]time.Time // when each key was last tried
}

// How old the last try of a key is before a browser on another machine can have it tried again: one that works more
// rarely, since a day of tests would use up FMP's 250 requests.
const (
	testAgain      = 30 * time.Second
	testWorksAgain = 10 * time.Minute
)

// NewSources is the sources with the keys in k.
func NewSources(k *keys.Keys) *Sources { return &Sources{keys: k, tested: map[string]time.Time{}} }

// SourceRow is one provider that takes a key, as the rows of /api/sources have it.
type SourceRow struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Group        string        `json:"group"` // "us-stock", "in-stock", "forex", "crypto" or "economics"
	Adds         string        `json:"adds"`
	SignUp       string        `json:"signUp,omitempty"`
	Fields       []SourceField `json:"fields"`
	State        string        `json:"state"` // providers.State…
	Message      string        `json:"message,omitempty"`
	Until        *time.Time    `json:"until,omitempty"`
	Usage        SourceUsage   `json:"usage"`
	PerKey       bool          `json:"perKey,omitempty"` // another install on the same key shares the limits
	PersonalOnly bool          `json:"personalOnly,omitempty"`
	Attribution  string        `json:"attribution,omitempty"`
	Login        *SourceLogin  `json:"login,omitempty"`
}

// SourceField is one field of a key. Masked is the value as it may be shown, "" when it isn't set: the first
// two and last four characters of a key, a setting as it is.
type SourceField struct {
	Name    string   `json:"name"`
	Label   string   `json:"label"`
	Secret  bool     `json:"secret"`
	Options []string `json:"options,omitempty"`
	Masked  string   `json:"masked"`
	From    string   `json:"from,omitempty"` // "env", "store", "file" (secrets.json) or "feeds.json"
	Env     string   `json:"env"`            // the variable that sets it
}

// SourceUsage is what was asked of a source today and this month, and its limits.
type SourceUsage struct {
	Today  int           `json:"today"`
	Month  int           `json:"month"`
	Limits []SourceLimit `json:"limits"`
}

// SourceLimit is one limit as the provider has it: n of what per seconds.
type SourceLimit struct {
	N    int    `json:"n"`
	Per  int64  `json:"per"`
	What string `json:"what"` // "requests", "bytes" or "symbols"
}

// SourceLogin is a provider's daily login.
type SourceLogin struct {
	Kind     string     `json:"kind"` // "browser": log in on the provider's page; "code": type today's code
	Redirect string     `json:"redirect,omitempty"`
	Expires  *time.Time `json:"expires,omitempty"`
}

// groups are the rows' groups in the order they are shown.
var groups = []string{"us-stock", "in-stock", "forex", "crypto", "economics"}

func groupOf(d providers.Declaration) string {
	for _, c := range d.Serves {
		switch {
		case c.Class == providers.Economic, c.Kind == providers.Fundamentals && c.Class == providers.USStock && len(d.Serves) == 1:
			return "economics"
		case slices.Contains(groups, string(c.Class)):
			return string(c.Class)
		}
	}
	return "economics"
}

// Rows is every provider that takes a key, by group and rank.
func (s *Sources) Rows() []SourceRow {
	type ranked struct {
		row  SourceRow
		rank int
	}
	var all []ranked
	for _, p := range providers.All() {
		if len(p.Fields()) > 0 {
			all = append(all, ranked{s.row(p), providers.Declared(p).Rank})
		}
	}
	slices.SortStableFunc(all, func(a, b ranked) int {
		return cmp.Or(slices.Index(groups, a.row.Group)-slices.Index(groups, b.row.Group), a.rank-b.rank)
	})
	out := make([]SourceRow, len(all))
	for i, r := range all {
		out[i] = r.row
	}
	return out
}

func (s *Sources) row(p providers.Provider) SourceRow {
	d, st, now := providers.Declared(p), providers.KeyStateOf(p), time.Now()
	u := providers.ActiveLimiter().Usage()
	r := SourceRow{ID: p.ID(), Name: d.Name, Group: groupOf(d), Adds: d.Adds, SignUp: d.SignUp,
		State: st.State, Message: st.Message, PersonalOnly: d.Terms.PersonalOnly, Attribution: d.Terms.Attribution,
		Usage: SourceUsage{Today: u.Count(p.ID(), 24*time.Hour, now), Month: u.Count(p.ID(), 31*24*time.Hour, now), Limits: []SourceLimit{}}}
	if !st.Until.IsZero() {
		t := st.Until.UTC()
		r.Until = &t
	}
	for _, l := range d.Limits {
		what := "requests"
		if l.Bytes {
			what = "bytes"
		} else if l.Symbols {
			what = "symbols"
		}
		// The limiter keeps a burst and what comes after it together at the provider's number.
		r.Usage.Limits = append(r.Usage.Limits, SourceLimit{N: l.N + l.Burst, Per: int64(l.Per / time.Second), What: what})
		r.PerKey = r.PerKey || l.PerKey
	}
	if l, ok := providers.LoginOf(p); ok {
		r.Login = &SourceLogin{Kind: l.Kind, Redirect: l.Redirect}
		if !st.Login.IsZero() {
			t := st.Login.UTC()
			r.Login.Expires = &t
		}
	}
	for _, f := range p.Fields() {
		v, from, ok := providers.KeyValue(p.ID(), f.Name)
		sf := SourceField{Name: f.Name, Label: f.Label, Secret: f.Secret, Options: f.Options, Env: keys.EnvName(p.ID(), f.Name)}
		if ok {
			sf.From, sf.Masked = from, keys.Mask(v)
			if slices.Contains(f.Options, v) {
				sf.Masked = v // a setting. A key pasted into its field is none of the choices, and stays masked
			}
		}
		r.Fields = append(r.Fields, sf)
	}
	return r
}

// find is the provider called id, when it takes a key.
func (s *Sources) find(id string) (providers.Provider, error) {
	p := providers.Lookup(id)
	if p == nil || len(p.Fields()) == 0 {
		var ids []string
		for _, r := range s.Rows() {
			ids = append(ids, r.ID)
		}
		// Not what was asked for: it may be a key in the wrong place.
		return nil, Errorf(404, "There is no such source. These take a key: %s", strings.Join(ids, ", "))
	}
	return p, nil
}

// Row is one provider's row.
func (s *Sources) Row(id string) (SourceRow, error) {
	p, err := s.find(id)
	if err != nil {
		return SourceRow{}, err
	}
	return s.row(p), nil
}

// Set stores the fields given, tries the key once and answers the row, whose state says how that went. A
// field that isn't given keeps its value. A key the provider refuses is kept too: the row says so, and only
// the user knows which of the two is wrong.
func (s *Sources) Set(ctx context.Context, id string, fields map[string]string) (SourceRow, error) {
	p, err := s.find(id)
	if err != nil {
		return SourceRow{}, err
	}
	given := map[string]string{}
	for name, v := range fields {
		if !slices.ContainsFunc(p.Fields(), func(f providers.KeyField) bool { return f.Name == name }) {
			return SourceRow{}, Errorf(400, "%s has no such field", providers.Declared(p).Name)
		}
		if _, from, ok := providers.KeyValue(id, name); ok && from == keys.FromEnv {
			return SourceRow{}, Errorf(409, "The variable %s sets this, and it wins over a stored key. Take it out of the environment TradeCraft starts with to change it here", keys.EnvName(id, name))
		}
		given[name] = strings.TrimSpace(v)
	}
	for _, f := range p.Fields() {
		// Not repeated: it may be a key in the wrong field.
		if v := given[f.Name]; v != "" && len(f.Options) > 0 && !slices.Contains(f.Options, v) {
			return SourceRow{}, Errorf(400, "%s's %s is one of: %s", providers.Declared(p).Name, f.Name, strings.TrimPrefix(strings.Join(f.Options, ", "), ", "))
		}
	}
	s.changing.Lock()
	for _, f := range p.Fields() {
		v, from, _ := providers.KeyValue(id, f.Name)
		if from == keys.FromFeeds && v != "" && !hasField(given, f.Name) && len(given) > 0 {
			given[f.Name] = v // a key and its settings are read from one place: the rest moves with the field
		}
	}
	unlock := sync.OnceFunc(s.changing.Unlock)
	defer unlock()
	for _, f := range p.Fields() {
		if _, _, set := providers.KeyValue(id, f.Name); len(f.Options) == 0 && given[f.Name] == "" && (!set || hasField(given, f.Name)) {
			return SourceRow{}, Errorf(400, "%s needs its %s", providers.Declared(p).Name, f.Label)
		}
	}
	if len(given) == 0 {
		return SourceRow{}, Errorf(400, "There is nothing to store")
	}
	for _, f := range providers.LoginFields(p) {
		given[f] = "" // a login of the key before
	}
	if err := s.keys.Set(id, given); err != nil {
		return SourceRow{}, Errorf(500, "%s", err.Error())
	}
	providers.KeyChanged(id)
	unlock()
	return s.Test(ctx, id, true)
}

func hasField(m map[string]string, name string) bool { _, ok := m[name]; return ok }

// Test asks the provider once whether the key works, and answers the row, which says so. Every try is one of the
// requests the key has, so for anybody but the host a key that was refused, or was tried a moment ago, isn't tried
// again: the row has what came of it.
func (s *Sources) Test(ctx context.Context, id string, host bool) (SourceRow, error) {
	p, err := s.find(id)
	if err != nil {
		return SourceRow{}, err
	}
	st := providers.KeyStateOf(p).State
	gap := testAgain
	if st == providers.StateWorks {
		gap = testWorksAgain
	}
	s.mu.Lock()
	again := host || st != providers.StateRefused && st != providers.StateResting && time.Since(s.tested[id]) >= gap
	if again {
		s.tested[id] = time.Now()
	}
	s.mu.Unlock()
	if again && st != providers.StateNotSet && st != providers.StateExpired {
		if err := providers.ProbeKey(ctx, id); err != nil && ctx.Err() != nil {
			return SourceRow{}, err
		}
	}
	return s.row(p), nil
}

// Remove deletes what the key fetched and then the key.
func (s *Sources) Remove(id string) (SourceRow, error) {
	p, err := s.find(id)
	if err != nil {
		return SourceRow{}, err
	}
	s.changing.Lock()
	defer s.changing.Unlock()
	if !slices.Contains(s.keys.Providers(), id) {
		// What a Set that was given up may have left in the store.
		if err := s.keys.Remove(id); err != nil {
			return SourceRow{}, Errorf(500, "%s", err.Error())
		}
		for _, f := range s.row(p).Fields {
			switch f.From {
			case keys.FromEnv:
				return SourceRow{}, Errorf(409, "The variable %s sets this key: take it out of the environment TradeCraft starts with", f.Env)
			case keys.FromFeeds:
				return SourceRow{}, Errorf(409, "This key is in data/feeds.json: take it out there")
			}
		}
		return SourceRow{}, Errorf(404, "%s has no key to remove", providers.Declared(p).Name)
	}
	names := slices.Clone(providers.LoginFields(p))
	for _, f := range p.Fields() {
		names = append(names, f.Name)
	}
	forgot := providers.Forget(id)
	if err := s.keys.Remove(id, names...); err != nil {
		providers.KeyChanged(id)
		return SourceRow{}, Errorf(500, "%s", err.Error())
	}
	providers.KeyChanged(id)
	// Again, for what was fetched while the store took its time.
	forgot = cmp.Or(providers.Forget(id), forgot)
	if forgot != nil {
		return SourceRow{}, Errorf(500, "The key is removed, but not all the data it fetched: %s", providers.RedactText(forgot.Error()))
	}
	return s.row(p), nil
}

// OpenKeys opens the key store of store.DataDir for Config.Keys. It asks the credential store nothing, so that no
// start waits for the user to unlock it. The caller holds the folder's lock: it is the only one writing the keys.
// What can't be read is logged, and the store then has the environment's keys only.
func OpenKeys() *keys.Keys {
	k, err := keys.Open(keys.Options{DataDir: store.DataDir, ID: instance.DirID(store.DataDir)})
	if err != nil {
		log.Printf("%v", err)
	}
	return k
}

// importFeeds moves the keys of dir's feeds.json into k, once, while the server already answers: they serve from the
// file until then, and the store may ask the user to unlock it first.
func (s *Server) importFeeds(k *keys.Keys, dir string) {
	moved, err := keys.ImportFeeds(k, dir)
	if err != nil {
		log.Printf("%v", err)
	}
	if len(moved) > 0 {
		s.events.Broadcast("sources", struct{}{})
	}
	if len(moved) > 0 && err == nil {
		log.Printf("moved the keys in feeds.json (%s) into %s. The old file is feeds.json.imported: it still has them. An older TradeCraft needs it under its old name, so delete it when you won't go back to one",
			strings.Join(moved, ", "), BackendName(k.Backend()))
	}
}

// useKeys is New's: the providers read the process's keys, and with them it may write the providers' catalogues.
// Without a store there are the environment's keys, and nothing is written.
func (s *Server) useKeys() {
	k := s.cfg.Keys
	if k == nil {
		k, _ = keys.Open(keys.Options{})
	}
	providers.SetKeys(k)
	providers.SetRefCache(filepath.Join(store.DataDir, "cache", "ref"), s.cfg.Keys != nil)
	s.sources = NewSources(k)
	// The user unlocked the store after a request had stopped waiting for it: that provider's charts are asked anew.
	k.OnLate(func(id string) {
		if providers.Lookup(id) != nil {
			providers.KeyArrived(id)
			s.events.Broadcast("sources", struct{}{})
		}
	})
	if s.cfg.Keys != nil {
		go s.importFeeds(k, store.DataDir)
	}
	s.OnHealth(func(h map[string]any) {
		ks := map[string]any{"backend": k.Backend()}
		if err := k.Err(); err != nil {
			ks["error"] = err.Error()
		}
		h["keyStore"] = ks
	})
}

// BackendName is a key store's backend in a sentence.
func BackendName(b string) string {
	switch b {
	case keys.BackendKeychain:
		return "the login keychain"
	case keys.BackendWindows:
		return "the Credential Manager"
	case keys.BackendSecret:
		return "the system's Secret Service"
	}
	return fmt.Sprintf("the data folder's %s", keys.File)
}

// Backend is keys.Keys.Backend.
func (s *Sources) Backend() string { return s.keys.Backend() }
