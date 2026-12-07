// Package watch is the watchlists' operations, ported from today's browser version (web/js/watchlist.js,
// panels.js and app.js), on the lists of state.json. It draws nothing and imports no Gio, so the panel
// and its tests share it, and it builds for the browser.
//
// The lists are a state.Ordered: the browser shows them in the file's key order, and a member that isn't
// a list of names stays in its place. Every change goes through the Ordered's Set, Rename and Delete,
// never through a new Ordered built from Keys, which would drop such members.
package watch

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"tradecraft/internal/state"
)

// Default is today's DEFAULT_WATCHLISTS (app.js), a new copy each call.
func Default() *state.Ordered[[]string] {
	l := state.NewOrdered[[]string]()
	l.Set("Main", []string{
		"BINANCE:BTCUSDT",
		"BINANCE:ETHUSDT",
		"BINANCE:SOLUSDT",
		"US:AAPL",
		"US:NVDA",
		"US:SPY",
		"US:QQQ",
		"FX:EURUSD",
	})
	return l
}

// Lists is a copy of the state's lists, or the default when the state has no "watchlists". The default
// isn't put into s: it is written only once the user changes a list. A state whose "watchlists" is an
// object with no lists in it gets that object, as the browser shows it, so that its other members are
// kept.
func Lists(s *state.State) *state.Ordered[[]string] {
	if s == nil || s.Watchlists == nil {
		return Default()
	}
	return s.Watchlists.Clone(slices.Clone[[]string])
}

// Active is the list that new symbols go to: activeWatchlist when it names one of Lists(s), the first
// list otherwise (app.js corrects the name this way when it loads the state, since two tabs can leave a
// name of a list that's gone), and with no list at all activeWatchlist or "Main", the name addSymbol
// gives the list it makes.
func Active(s *state.State) string {
	var name string
	if s != nil && s.ActiveWatchlist != nil {
		name = *s.ActiveWatchlist
	}
	names := Lists(s).Keys()
	switch {
	case slices.Contains(names, name):
		return name
	case len(names) > 0:
		return names[0]
	case name != "":
		return name
	}
	return "Main"
}

// Shown is the lists on screen (shownLists): every list in order with "All lists", otherwise the active
// one, or the first when active isn't a list.
func Shown(l *state.Ordered[[]string], active string, showAll bool) []string {
	names := l.Keys()
	switch {
	case showAll:
		return names
	case slices.Contains(names, active):
		return []string{active}
	}
	return names[:min(1, len(names))]
}

// Move takes sym out of the list from and puts it into the list to before the symbol before, or last
// when before is "" or isn't in to (moveSymbol). A move to the list that has it already reorders it
// there. It reports false, changing nothing, when from or to isn't a list or sym is before.
func Move(l *state.Ordered[[]string], from, sym, to, before string) bool {
	src, ok := l.Get(from)
	dst, ok2 := l.Get(to)
	if !ok || !ok2 || sym == before {
		return false
	}
	src = without(src, sym)
	l.Set(from, src)
	if to == from {
		dst = src
	}
	dst = without(dst, sym)
	at := slices.Index(dst, before)
	if before == "" || at < 0 {
		at = len(dst)
	}
	l.Set(to, slices.Insert(dst, at, sym))
	return true
}

// Add puts sym at the end of list. When there are no lists at all it makes that one, as addSymbol does;
// Active names the list to use. It reports false, changing nothing, when sym is in the list already
// (neither the browser nor TradingView keeps a symbol twice in one list) or when list isn't one of the
// lists there are.
func Add(l *state.Ordered[[]string], list, sym string) bool {
	syms, ok := l.Get(list)
	if (!ok && l.Len() > 0) || slices.Contains(syms, sym) {
		return false
	}
	l.Set(list, append(slices.Clip(syms), sym))
	return true
}

// Remove takes sym out of list.
func Remove(l *state.Ordered[[]string], list, sym string) {
	if syms, ok := l.Get(list); ok && slices.Contains(syms, sym) {
		l.Set(list, without(syms, sym))
	}
}

// NewList adds an empty list called name after the others. It reports false, changing nothing, for ""
// and for the name of a list there is.
func NewList(l *state.Ordered[[]string], name string) bool {
	if _, taken := l.Get(name); name == "" || taken {
		return false
	}
	l.Set(name, []string{})
	return true
}

// RenameList calls the list name to, in name's place and with its symbols. It reports false, changing
// nothing, when to is "" or the name of a list there is, or there is no list name.
func RenameList(l *state.Ordered[[]string], name, to string) bool {
	return to != "" && l.Rename(name, to)
}

// DeleteList removes the list name, unless it is the last list or isn't one. next is the first list
// left, which the browser makes the active one.
func DeleteList(l *state.Ordered[[]string], name string) (next string, ok bool) {
	if _, ok := l.Get(name); !ok || l.Len() < 2 {
		return "", false
	}
	l.Delete(name)
	return l.Keys()[0], true
}

// Order is names in the order today's browser version shows them, which is JavaScript's order of an
// object's keys: those that are whole numbers first, the smallest first, then the others as they are. A
// state.Ordered keeps the file's order, where a list called "2024" is wherever it was made.
func Order(names []string) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		if _, ok := arrayIndex(n); ok {
			out = append(out, n)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		x, _ := arrayIndex(a)
		y, _ := arrayIndex(b)
		return cmp.Compare(x, y)
	})
	for _, n := range names {
		if _, ok := arrayIndex(n); !ok {
			out = append(out, n)
		}
	}
	return out
}

// arrayIndex is the number a key is when JavaScript counts it as an array index: digits without a
// leading zero, below 2³²−1.
func arrayIndex(key string) (uint64, bool) {
	if key == "" || len(key) > 10 || key[0] == '0' && len(key) > 1 {
		return 0, false
	}
	n, err := strconv.ParseUint(key, 10, 64)
	if err != nil || n >= 1<<32-1 {
		return 0, false
	}
	for _, c := range key {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	return n, true
}

// Exchange is the part of a symbol's id before the first colon, or the whole id without one (api.js
// exchange).
func Exchange(id string) string {
	before, _, _ := strings.Cut(id, ":")
	return before
}

// without is a new slice of syms without sym.
func without(syms []string, sym string) []string {
	return slices.DeleteFunc(slices.Clone(syms), func(s string) bool { return s == sym })
}
