package webclient

import "testing"

// A path under /app that isn't the chart's or a layout's is a page's address, as the pages write it; the
// chart's own paths and the page's files are none.
func TestPageAddressesRoute(t *testing.T) {
	for path, want := range map[string]string{
		"/app/screener/": "/screener/", "/app/screener": "/screener/", "/app/heatmap/stock/": "/heatmap/stock/",
		"/app/symbols/NASDAQ-AAPL/financials-overview/": "/symbols/NASDAQ-AAPL/financials-overview/",
		"/app/": "", "/app": "", "/app/chart/abc123/": "", "/app/chart/": "", "/app/app.wasm": "", "/app/build.json": "",
		"/other/": "", "/app/a/../b/": "", "/app/a b/": "", "/app/a/b/c/d/e/f/": "",
	} {
		if got := PageOfPath(path); got != want {
			t.Errorf("PageOfPath(%q) = %q, want %q", path, got, want)
		}
	}
	if got := PagePath("/screener/etf/"); got != "/app/screener/etf/" {
		t.Errorf("PagePath is %q", got)
	}
	if got := PagePath("screener"); got != "/app/screener/" {
		t.Errorf("PagePath of an address without slashes is %q", got)
	}

	// The router: opened on the chart, a page is the first entry pushed to the browser's history, and Back
	// shows the chart again; another page from a page is pushed too, and the chart's own address changes
	// replace the entry they are on.
	r := PageRouter{}
	r.Start("/app/chart/abc/")
	if r.Page() != "" {
		t.Fatalf("opened on a layout the router shows %q", r.Page())
	}
	path, push := r.Go("/screener/")
	if path != "/app/screener/" || !push || r.Page() != "/screener/" {
		t.Errorf("Go to the screener: %q, push %v, shown %q", path, push, r.Page())
	}
	if path, push := r.Go("screener"); push || path != "/app/screener/" {
		t.Errorf("Go to the page that shows pushed %v to %q", push, path)
	}
	path, push = r.Go("/heatmap/stock/")
	if path != "/app/heatmap/stock/" || !push {
		t.Errorf("Go to another page: %q, push %v", path, push)
	}
	if !r.Popped("/app/screener/") || r.Page() != "/screener/" {
		t.Errorf("Back shows %q", r.Page())
	}
	if !r.Popped("/app/chart/abc/") || r.Page() != "" {
		t.Errorf("Back to the layout shows %q, want the chart", r.Page())
	}
	if r.Popped("/app/chart/abc/") {
		t.Error("a pop to what shows changed something")
	}
	// Go to the chart's address from a page goes to the chart's last path.
	r.Go("/screener/")
	if path, push := r.Go("/"); path != "/app/chart/abc/" || !push || r.Page() != "" {
		t.Errorf("Go to the chart: %q, push %v, shown %q", path, push, r.Page())
	}
	// Opened at a page's address: the page shows, and the chart is at /app/.
	r = PageRouter{}
	r.Start("/app/screener/")
	if r.Page() != "/screener/" {
		t.Errorf("opened at a page the router shows %q", r.Page())
	}
	if path, _ := r.Go("/"); path != "/app/" {
		t.Errorf("the chart of a page opened at a page's address is at %q", path)
	}
	// The chart's address changes while a page shows are kept for the way back, and don't touch the bar.
	r.Go("/screener/")
	if r.ChartMoved("/app/chart/xyz/") {
		t.Error("the chart's address is shown while a page is")
	}
	if path, _ := r.Go("/"); path != "/app/chart/xyz/" {
		t.Errorf("back on the chart the address is %q", path)
	}
	if !r.ChartMoved("/app/chart/new/") {
		t.Error("the chart's address isn't shown while the chart is")
	}
}

// Before the page's first click a browser plays nothing: the first sound waits for it, and one toast says
// so; a newer sound takes the place of the one that waits.
func TestThePageWaitsForAGesture(t *testing.T) {
	var g SoundGate
	play, say := g.Play("Bell")
	if play || say == "" {
		t.Fatalf("before a click the sound plays %v and the page says %q", play, say)
	}
	if play, say := g.Play("Chime"); play || say != "" {
		t.Errorf("a second sound before the click plays %v and says %q again", play, say)
	}
	if got := g.Gesture(); got != "Chime" {
		t.Errorf("the click plays %q, want the newer of the two", got)
	}
	if got := g.Gesture(); got != "" {
		t.Errorf("a second click plays %q again", got)
	}
	if play, say := g.Play("Pulse"); !play || say != "" {
		t.Errorf("after a click a sound plays %v, saying %q", play, say)
	}
}

// A page whose host has a desktop process that notifies leaves events to it; a page of a headless server,
// or one on another machine, notifies itself.
func TestThePageLeavesItToTheDesktop(t *testing.T) {
	for _, c := range []struct {
		health string
		host   string
		want   bool
	}{
		{`{"notifies":true}`, "127.0.0.1:3777", false},
		{`{"notifies":true}`, "localhost:3777", false},
		{`{"notifies":true}`, "[::1]:3777", false},
		{`{"notifies":true}`, "192.168.1.20:3777", true}, // the desktop notifies on its own machine, not on this one
		{`{"notifies":false}`, "127.0.0.1:3777", true},
		{`{}`, "localhost:3777", true}, // a headless server
		{`not json`, "localhost:3777", true},
	} {
		if got := PageNotifies([]byte(c.health), c.host); got != c.want {
			t.Errorf("PageNotifies(%s, %s) = %v, want %v", c.health, c.host, got, c.want)
		}
	}
}
