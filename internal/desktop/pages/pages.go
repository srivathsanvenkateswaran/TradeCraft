// Package pages has the pages that aren't the chart: the screener, the heatmaps, News Flow, a symbol's
// financials. A page is a kit widget with a title and an address. On the desktop it is a tab of the
// window's strip; in the browser it is what /app/<address> shows. Each kind of page is a package under
// this one, which registers itself for the addresses that start with its prefix.
//
// A page can't import the shell, and gets what it needs in its Env. It must run in a browser: this
// package and those under it are on build/wasm-imports.sh's list.
package pages

import (
	"strings"
	"time"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/market"
	"tradecraft/internal/state"
)

// ChartAddr is the chart's address among the pages': what Env.Go is given to leave a page for the chart.
const ChartAddr = "/"

// Env is what a page gets from the tab or the browser page it is in.
type Env struct {
	// Theme is the theme of the page's surface, with its Host for the page's menus and dialogs. It is the
	// surface's own and changes in place when the user picks another theme: a page reads it in every
	// Layout and keeps nothing made from it.
	Theme  *kit.Theme
	Market market.Source       // nil when the binary wires none: the page says what is missing
	Open   func(symbol string) // show symbol on the last chart tab used
	Go     func(addr string)   // another page, or ChartAddr
	// OpenURL opens the system's browser, or a new browser tab.
	OpenURL func(url string)
	Now     func() time.Time
	Notify  func(text string) // a toast
	// View reads the state and Update changes it, in one update for one action of the user: the screener's
	// saved screens. Whoever makes the Env fills them: the shell for its overlay, the browser page's router,
	// and the desktop from the process's store for a page's tab, which has no shell. Nil where the binary
	// has no state for pages: the page then keeps nothing.
	View   func(fn func(*state.State))
	Update func(fn func(*state.State))
	// Wake asks for a frame, from any goroutine: when an answer the page waited for has come. A page that
	// isn't shown isn't laid out, and asks for nothing.
	Wake func()
}

// Page is one page.
type Page interface {
	Title() string // the tab's title, the document's title
	Addr() string  // "/screener/": under /app in the browser
	Layout(gtx layout.Context) layout.Dimensions
	Close()
}

type kind struct {
	prefix string
	make   func(env Env, addr string) Page
}

// kinds is the registered kinds; Conflicts names the prefixes that were registered twice.
var (
	kinds     []kind
	Conflicts []string
)

// Register adds a page kind for the addresses that start with prefix ("/screener/"), from an init
// function. Of two kinds whose prefixes both fit an address, the one with the longer prefix makes the page.
func Register(prefix string, make func(env Env, addr string) Page) {
	prefix = Clean(prefix)
	for _, k := range kinds {
		if k.prefix == prefix {
			Conflicts = append(Conflicts, prefix)
			return
		}
	}
	kinds = append(kinds, kind{prefix, make})
}

// Clean is addr as the pages write an address: with a slash at each end.
func Clean(addr string) string {
	addr = strings.Trim(strings.TrimSpace(addr), "/")
	if addr == "" {
		return "/"
	}
	return "/" + addr + "/"
}

// kindOf is the kind that takes addr, which is clean.
func kindOf(addr string) (kind, bool) {
	var best kind
	found := false
	for _, k := range kinds {
		if strings.HasPrefix(addr, k.prefix) && len(k.prefix) > len(best.prefix) {
			best, found = k, true
		}
	}
	return best, found
}

// Known is whether a kind takes addr.
func Known(addr string) bool {
	_, ok := kindOf(Clean(addr))
	return ok
}

// Open makes the page at addr: its kind's, or the not-found page for an address no kind takes.
func Open(env Env, addr string) Page {
	addr = Clean(addr)
	if k, ok := kindOf(addr); ok {
		if p := k.make(env, addr); p != nil {
			return p
		}
	}
	return &NotFound{env: env, addr: addr}
}

// Unregister takes the kind for prefix away again: for the tests of what hosts pages.
func Unregister(prefix string) {
	prefix = Clean(prefix)
	for i, k := range kinds {
		if k.prefix == prefix {
			kinds = append(kinds[:i:i], kinds[i+1:]...)
			return
		}
	}
}

// EditOp is a command of an Edit menu.
type EditOp uint8

const (
	EditUndo EditOp = iota
	EditRedo
	EditCut
	EditCopy
	EditPaste
	EditSelectAll
	editOps
)

// Editor is a page that takes the Edit menu's commands: one with a text field, or a list that can be
// copied. The desktop's menu bar goes to the shown page through it, since a key the menu bar has (⌘C, ⌘V,
// ⌘A, ⌘Z) never reaches the window. A page that isn't one has those commands off.
type Editor interface {
	// CanEdit is whether the command would do something now. It is asked in the page's frame.
	CanEdit(op EditOp) bool
	// Edit does the command, in the page's next frame, before its Layout.
	Edit(gtx layout.Context, op EditOp)
}

// EditOps is the commands in their order, for a host that asks a page about each.
func EditOps() []EditOp {
	out := make([]EditOp, editOps)
	for i := range out {
		out[i] = EditOp(i)
	}
	return out
}
