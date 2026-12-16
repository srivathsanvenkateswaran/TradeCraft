// Command webbench is a server to measure the web page with (docs/web-perf.md). It isn't part of TradeCraft.
//
//	go generate ./internal/webapp && go run ./build/webbench
//
// It is TradeCraft's own server on port 3791 with a temp data folder, which it removes when it is stopped,
// and the 50,000 one-hour bars of the chart's tests for any symbol, and for stage 4's panels a screener of 6,000
// made-up rows and a heatmap of 500 tiles (panels.go). Nothing of it asks the network: there is no live data,
// there are no quotes and no search. It has one custom indicator, "webbench", an average of 20
// closes.
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/instance"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
	"tradecraft/internal/webapp"
)

//go:embed webbench.js
var indicator []byte

func main() {
	port := flag.Int("port", 3791, "port to listen on")
	fresh := flag.Bool("fresh", false, "send the page whole and tell the browser not to keep it, so that every load is a first visit")
	flag.Parse()
	if err := run(*port, *fresh); err != nil {
		fmt.Fprintln(os.Stderr, "webbench:", err)
		os.Exit(1)
	}
}

func run(port int, fresh bool) error {
	if _, err := fs.Stat(webapp.Files(), "app.wasm.gz"); err != nil {
		return errors.New(webapp.NotBuilt)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dir, err := os.MkdirTemp("", "tradecraft-webbench-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	writer, err := instance.Acquire(dir)
	if err != nil {
		return err
	}
	defer writer.Release()
	srv, h, err := open(dir, webapp.Files(), fresh)
	if err != nil {
		return err
	}
	ln, _, err := server.Listen("127.0.0.1", port, 0)
	if err != nil {
		return err
	}
	hs := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- hs.Serve(ln) }()
	fmt.Printf("http://127.0.0.1:%d/app?bench=load (or idle, pan, pan-indicators, pan-custom, decode, state, pan-grid, load-grid, idle-grid, backtest, screener, heatmap)\nCtrl+C stops it\n", port)
	select {
	case err = <-failed:
	case <-ctx.Done():
		stop() // the next Ctrl+C ends a stop that hangs
	}
	return errors.Join(err, srv.Stop(hs, writer))
}

// open is the server on the data folder dir with the page of app, and what answers for it.
func open(dir string, app fs.FS, fresh bool) (*server.Server, http.Handler, error) {
	bars, err := fixture.Load()
	if err != nil {
		return nil, nil, err
	}
	custom := filepath.Join(dir, "custom")
	if err := os.Mkdir(custom, 0o755); err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(filepath.Join(custom, "webbench.js"), indicator, 0o644); err != nil {
		return nil, nil, err
	}
	store.DataDir = dir
	srv := server.New(server.Config{App: app, CustomDir: custom})
	return srv, &handler{srv: srv, bars: bars, fresh: fresh}, nil
}

// gridBars is how many bars each chart of the page's grid measurements loads (cmd/tradecraft-web's gridState).
const gridBars = 3000

// handler answers what the page asks of the market itself, and leaves to the server what needs no network.
type handler struct {
	srv   http.Handler
	bars  []series.Candle
	fresh bool
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch p := r.URL.Path; {
	case p == "/app" || strings.HasPrefix(p, "/app/"):
		if b := q.Get("bench"); b != "" && b != "load" {
			// A cross-origin isolated page, which the browser gives a finer clock. A load is measured as the
			// page is, and needs none.
			w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
			w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
		}
		if h.fresh {
			r.Header.Del("If-None-Match")
			w = notKept{w}
		}
		h.srv.ServeHTTP(w, r)
	case p == "/api/candles":
		if tf := q.Get("tf"); tf != fixture.Tf {
			send(w, 400, map[string]string{"error": "webbench has " + fixture.Tf + " bars only"})
			return
		}
		limit := providers.ParseLimit(q.Get("limit"))
		// A grid's charts each have their own bars, as in the desktop's measured shell (fixtureData): a
		// symbol with "~k" after it ends k quarters of a grid chart's 3,000 bars before the fixture's end.
		// That doesn't go by the request's limit, so that a live poll of the last few bars stays in the slice.
		end := len(h.bars)
		if _, k, ok := strings.Cut(q.Get("symbol"), "~"); ok {
			if i, err := strconv.Atoi(k); err == nil && i > 0 {
				end = max(min(gridBars, end), end-i*gridBars/4)
			}
		}
		n := min(limit, end)
		// The server plays Binance for BINANCE: symbols, whose provider is what makes the page open a live feed.
		provider := fixture.Provider
		if strings.HasPrefix(q.Get("symbol"), "BINANCE:") {
			provider = "Binance"
		}
		send(w, 200, series.Chart{
			Symbol: q.Get("symbol"), Tf: fixture.Tf, Provider: provider, Candles: h.bars[end-n : end], Reached: n == end,
		})
	case p == "/api/quotes":
		send(w, 200, struct{}{})
	case p == "/api/screen" && r.Method == http.MethodPost:
		screen(w, r)
	case p == "/api/heatmap":
		heatmap(w, r)
	case p == "/api/health" || p == "/api/state" || p == "/api/events" || strings.HasPrefix(p, "/api/indicators"):
		h.srv.ServeHTTP(w, r)
	default:
		send(w, 404, map[string]string{"error": "webbench only has what the page at /app needs"})
	}
}

// send answers with JSON as the server does.
func send(w http.ResponseWriter, status int, v any) {
	b, err := jsonx.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(b)
}

// notKept is an answer that the browser must not keep.
type notKept struct{ http.ResponseWriter }

func (n notKept) WriteHeader(status int) {
	n.Header().Set("Cache-Control", "no-store")
	n.ResponseWriter.WriteHeader(status)
}
