// Package webapp is the new version's page for a browser: the desktop app compiled to WebAssembly
// (cmd/tradecraft-web), built into the server and served under /app.
//
// dist has the page. index.html and boot.js are committed; the generator (gen, run by go generate) adds
// the compiled program as app.wasm.gz, Go's loader wasm_exec.js and build.json, which git ignores. A
// server built without them still has /app, which says how to build them.
package webapp

//go:generate go run ./gen

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"tradecraft/internal/desktop/layouts"
)

//go:embed dist
var dist embed.FS

// Files is the built page: index.html, boot.js and, after go generate, wasm_exec.js, app.wasm.gz and
// build.json.
func Files() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // "dist" is a valid path
	}
	return sub
}

// Reach is the part of a page's Content-Security-Policy that says where it may send or ask for anything:
// what has no rule of its own comes from this server, its forms and requests go to this server only, besides the sockets of Binance's live prices (the classic page's
// web/js/chart.js and internal/desktop/live), pictures are the server's or made in the page, and it has no
// frames. A new live source in a page needs its address here.
const Reach = "default-src 'self'; form-action 'self'; frame-src 'none'; img-src 'self' data: blob:; " +
	"connect-src 'self' wss://stream.binance.com:9443 wss://data-stream.binance.vision wss://fstream.binance.com"

// Policy is the page's Content-Security-Policy: what compiling WebAssembly needs, and the styles in
// index.html and those Gio sets.
// frame-ancestors keeps the page out of other websites' frames: opening an address saves its chart, and the
// server takes what the page asks for as its own.
const Policy = "script-src 'self' 'wasm-unsafe-eval'; object-src 'none'; base-uri 'self'; style-src 'self' 'unsafe-inline'; " + Reach + "; frame-ancestors 'none'"

// NotBuilt is what /app/app.wasm says in a server that was built without the page. boot.js shows it.
const NotBuilt = "This copy of TradeCraft was built without the web app. Run: go generate ./internal/webapp"

// served is the files that have an address under /app/, with their types. The page itself is /app.
var served = map[string]string{
	"boot.js":      "text/javascript; charset=utf-8",
	"wasm_exec.js": "text/javascript; charset=utf-8",
	"build.json":   "application/json",
}

// Handler serves the page under /app from files: Files(), or with the server's -dev flag
// os.DirFS(<checkout>/internal/webapp/dist), so a rebuilt page shows without rebuilding the server.
//
// Everything is sent with Cache-Control: no-cache and an ETag. A cached load is then one conditional
// request and a 304 for each file, and never an old page after an upgrade.
func Handler(files fs.FS) http.Handler {
	h := &handler{files: files}
	return http.HandlerFunc(h.serve)
}

type handler struct {
	files fs.FS

	mu   sync.Mutex
	wasm *program // the last one read
}

// program is app.wasm.gz as it was read, with what tells a later one from it.
type program struct {
	size    int64
	modTime int64
	gz      []byte
	tag     string // the first 16 hex digits of gz's SHA-256
}

func (h *handler) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		notFound(w)
		return
	}
	switch name := r.URL.Path; {
	case IsPage(name):
		h.file(w, r, "index.html", "text/html; charset=utf-8")
	case name == "/app/app.wasm":
		h.program(w, r)
	case strings.HasPrefix(name, "/app/") && served[name[len("/app/"):]] != "":
		h.file(w, r, name[len("/app/"):], served[name[len("/app/"):]])
	default:
		notFound(w)
	}
}

// Built is whether files has the compiled program, app.wasm.gz: a server built without go generate has only
// index.html and boot.js, and its /app says how to build the rest.
func Built(files fs.FS) bool {
	if files == nil {
		return false
	}
	_, err := fs.Stat(files, "app.wasm.gz")
	return err == nil
}

// IsPage is whether path is an address of the page itself: /app, a layout's /app/chart/<id>/ or another page's
// address under /app. The server sends / and those addresses without /app (TradingView's own paths) here.
func IsPage(path string) bool {
	return path == "/app" || path == "/app/" || chartPage(path) || pagePath(path)
}

// chartPage is whether path is a layout's page, /app/chart/<id>/ with or without its last slash (decision 24):
// the page itself, which reads the id from its address. An id is 1 to 32 letters and digits.
func chartPage(path string) bool {
	id, ok := strings.CutPrefix(path, "/app/chart/")
	if !ok {
		return false
	}
	return layouts.ValidID(strings.TrimSuffix(id, "/"))
}

// pagePath is whether path is the address of a page that isn't the chart, /app/screener/ or
// /app/symbols/NASDAQ-AAPL/financials-overview/ (stage 4's overview, decision 2): up to five parts of
// letters, digits, "-" and "_", the first of which isn't "chart". The page itself shows the page at its
// address, or says that there is none, so an address of a later version is the page too.
func pagePath(path string) bool {
	rest, ok := strings.CutPrefix(path, "/app/")
	if !ok {
		return false
	}
	rest = strings.TrimSuffix(rest, "/")
	parts := strings.Split(rest, "/")
	if rest == "" || len(parts) > 5 || parts[0] == "chart" {
		return false
	}
	for _, p := range parts {
		if p == "" || len(p) > 64 || strings.ContainsFunc(p, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
		}) {
			return false
		}
	}
	return true
}

func notFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(404)
	io.WriteString(w, "Not found")
}

// file sends one of the page's small files.
func (h *handler) file(w http.ResponseWriter, r *http.Request, name, contentType string) {
	b, err := fs.ReadFile(h.files, name)
	if err != nil {
		notFound(w)
		return
	}
	w.Header().Set("Content-Type", contentType)
	if name == "index.html" {
		w.Header().Set("Content-Security-Policy", Policy)
	}
	send(w, r, tagOf(b), b)
}

// program sends the compiled page: the embedded gzip as it is to a browser that takes gzip, which all of
// them do, and unpacked otherwise.
func (h *handler) program(w http.ResponseWriter, r *http.Request) {
	p, err := h.read()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(404)
		json.NewEncoder(w).Encode(map[string]string{"error": NotBuilt})
		return
	}
	w.Header().Set("Content-Type", "application/wasm")
	w.Header().Set("Vary", "Accept-Encoding")
	if acceptsGzip(r.Header.Get("Accept-Encoding")) {
		w.Header().Set("Content-Encoding", "gzip")
		send(w, r, p.tag, p.gz)
		return
	}
	// Its own tag: a cache must not take one form for the other.
	tag := p.tag[:len(p.tag)-1] + `-u"`
	if matches(r.Header.Get("If-None-Match"), tag) {
		send(w, r, tag, nil)
		return
	}
	zr, err := gzip.NewReader(bytes.NewReader(p.gz))
	if err != nil {
		http.Error(w, "app.wasm.gz isn't gzip: "+err.Error(), 500)
		return
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		http.Error(w, "app.wasm.gz isn't gzip: "+err.Error(), 500)
		return
	}
	send(w, r, tag, plain)
}

// read is app.wasm.gz, read again only when the file has changed, as it does with -dev.
func (h *handler) read() (*program, error) {
	info, err := fs.Stat(h.files, "app.wasm.gz")
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if p := h.wasm; p != nil && p.size == info.Size() && p.modTime == info.ModTime().UnixNano() {
		return p, nil
	}
	gz, err := fs.ReadFile(h.files, "app.wasm.gz")
	if err != nil {
		return nil, err
	}
	h.wasm = &program{size: info.Size(), modTime: info.ModTime().UnixNano(), gz: gz, tag: tagOf(gz)}
	return h.wasm, nil
}

// tagOf is the ETag of a body: the first 16 hex digits of its SHA-256, in quotes.
func tagOf(b []byte) string {
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

// send answers with body, or with 304 when the browser has the one with this tag.
func send(w http.ResponseWriter, r *http.Request, tag string, body []byte) {
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", tag)
	if matches(r.Header.Get("If-None-Match"), tag) {
		w.WriteHeader(304)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(200)
	if r.Method != http.MethodHead {
		w.Write(body)
	}
}

// matches is whether an If-None-Match header names tag. A weak tag counts, as it does for a GET.
func matches(header, tag string) bool {
	for t := range strings.SplitSeq(header, ",") {
		t = strings.TrimPrefix(strings.TrimSpace(t), "W/")
		if t == tag || t == "*" {
			return true
		}
	}
	return false
}

// acceptsGzip is whether an Accept-Encoding header takes gzip. Where it names gzip, that says: yes, unless
// with q=0. Where it doesn't, "*" says, which stands for the encodings that aren't named. Names and q are
// read in either case.
func acceptsGzip(header string) bool {
	named, gzip, rest := false, false, false
	for part := range strings.SplitSeq(strings.ToLower(header), ",") {
		name, params, _ := strings.Cut(part, ";")
		takes := true
		for param := range strings.SplitSeq(params, ";") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(param), "q="); ok {
				if q, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && q <= 0 {
					takes = false
				}
			}
		}
		switch strings.TrimSpace(name) {
		case "gzip", "x-gzip":
			named, gzip = true, gzip || takes
		case "*":
			rest = takes
		}
	}
	if named {
		return gzip
	}
	return rest
}
