package webclient

import (
	"encoding/json"
	"strings"
)

// The pages that aren't the chart (internal/desktop/pages) are at their own addresses under /app in the
// browser: /app/screener/, /app/heatmap/stock/, /app/symbols/NASDAQ-AAPL/financials-overview/, which are
// TradingView's paths under /app (stage 4's overview, decision 2). The server serves the page for all of
// them (internal/webapp), and the page shows the one at its address, or says that there is none.

// PageOfPath is the address of the page at path as the pages write it, "/screener/", or "" when path is
// the chart's, a layout's or no page's: up to five parts of letters, digits, "-" and "_" under /app/,
// the first of which isn't "chart".
func PageOfPath(path string) string {
	rest, ok := strings.CutPrefix(path, "/app/")
	if !ok {
		return ""
	}
	rest = strings.TrimSuffix(rest, "/")
	parts := strings.Split(rest, "/")
	if rest == "" || len(parts) > 5 || parts[0] == "chart" {
		return ""
	}
	for _, p := range parts {
		if p == "" || len(p) > 64 || strings.ContainsFunc(p, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
		}) {
			return ""
		}
	}
	return "/" + rest + "/"
}

// PagePath is the path of the page at addr.
func PagePath(addr string) string {
	addr = strings.Trim(addr, "/")
	if addr == "" {
		return "/app/"
	}
	return "/app/" + addr + "/"
}

// PageRouter is what the browser page shows: the chart, or the page at an address. Opening a page is an
// entry of the browser's history, so that Back returns; the chart's own address changes replace the entry
// they are on, as before.
type PageRouter struct {
	page  string // the address of the page that shows, "" for the chart
	chart string // the chart's path as it was last shown: where Go to the chart's address returns
}

// Start is the path the page was opened at.
func (r *PageRouter) Start(path string) {
	r.page = PageOfPath(path)
	r.chart = "/app/"
	if r.page == "" && strings.HasPrefix(path, "/app") {
		r.chart = path
	}
}

// Page is the address of the page that shows, "" for the chart.
func (r *PageRouter) Page() string { return r.page }

// Go shows the page at addr, or the chart for "/": path is what the address bar gets, and push whether
// it is a new entry of the history (false: what shows already).
func (r *PageRouter) Go(addr string) (path string, push bool) {
	addr = PageOfPath(PagePath(addr))
	if addr == r.page {
		if addr == "" {
			return r.chart, false
		}
		return PagePath(addr), false
	}
	r.page = addr
	if addr == "" {
		return r.chart, true
	}
	return PagePath(addr), true
}

// Popped is the browser's Back or Forward to path: it reports whether what shows changed.
func (r *PageRouter) Popped(path string) bool {
	was := r.page
	r.page = PageOfPath(path)
	if r.page == "" {
		r.chart = path
	}
	return r.page != was
}

// ChartMoved is the chart's own address change, to path: it is kept for the way back from a page, and
// reports whether the address bar shows it now, which it doesn't while a page shows.
func (r *PageRouter) ChartMoved(path string) bool {
	r.chart = path
	return r.page == ""
}

// SoundGate holds a page's sounds until its first click or key: browsers play no audio before a gesture.
// The first sound that has to wait is said once, in a toast; a newer one takes the place of one that waits.
type SoundGate struct {
	gestured bool
	waiting  string
	told     bool
}

// SoundWaits is what the page says once when a sound has to wait (our words).
const SoundWaits = "Sound starts after your first click on this page."

// Play is whether the sound called name plays now. When it doesn't it waits for Gesture, and say is the
// toast for it, once.
func (g *SoundGate) Play(name string) (now bool, say string) {
	if g.gestured {
		return true, ""
	}
	g.waiting = name
	if !g.told {
		g.told, say = true, SoundWaits
	}
	return false, say
}

// Gesture is the page's click or key: it returns the sound that waited, "" for none.
func (g *SoundGate) Gesture() string {
	g.gestured = true
	name := g.waiting
	g.waiting = ""
	return name
}

// PageNotifies is whether a page notifies about events itself: not when its host says that its desktop
// process does ("notifies" in /api/health) and the page is on that machine, where the process's
// notification and sound are seen and heard. health is /api/health's answer and host the page's
// location.host.
func PageNotifies(health []byte, host string) bool {
	var h struct {
		Notifies bool `json:"notifies"`
	}
	if json.Unmarshal(health, &h) != nil || !h.Notifies {
		return true
	}
	// The host's name without its port: "[::1]:3777", "127.0.0.1:3777", "localhost". The page links no
	// net package, so the loopback names are told by their text.
	name := host
	if strings.HasPrefix(name, "[") {
		if end := strings.Index(name, "]"); end > 0 {
			name = name[1:end]
		}
	} else if i := strings.LastIndex(name, ":"); i >= 0 && strings.Count(name, ":") == 1 {
		name = name[:i]
	}
	return !(name == "localhost" || name == "::1" || strings.HasPrefix(name, "127.") && strings.Count(name, ".") == 3)
}
