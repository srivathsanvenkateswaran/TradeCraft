package webapp

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// wasm is the shortest WebAssembly module, and gz its gzip.
var (
	wasm = []byte("\x00asm\x01\x00\x00\x00")
	gz   = gzipped(wasm)
)

func gzipped(b []byte) []byte {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	w.Write(b)
	w.Close()
	return buf.Bytes()
}

// files is a built page.
func files() fstest.MapFS {
	return fstest.MapFS{
		"index.html":   {Data: []byte("<!doctype html><title>TradeCraft</title>")},
		"boot.js":      {Data: []byte("// boot")},
		"wasm_exec.js": {Data: []byte("// wasm_exec")},
		"app.wasm.gz":  {Data: gz},
		"build.json":   {Data: []byte(`{"go":"go1.27"}`)},
		"gen/main.go":  {Data: []byte("package main")},
	}
}

func get(h http.Handler, target string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", target, nil)
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestIndexHasThePolicyAndNoCache(t *testing.T) {
	h := Handler(files())
	for _, target := range []string{"/app", "/app/", "/app/?symbol=X", "/app?symbol=X&tf=1h"} {
		w := get(h, target)
		if w.Code != 200 || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
			t.Errorf("%s: %d %q", target, w.Code, w.Header().Get("Content-Type"))
		}
		if got := w.Header().Get("Content-Security-Policy"); got != "script-src 'self' 'wasm-unsafe-eval'; object-src 'none'; base-uri 'self'; "+
			"style-src 'self' 'unsafe-inline'; default-src 'self'; form-action 'self'; frame-src 'none'; img-src 'self' data: blob:; connect-src 'self' "+
			"wss://stream.binance.com:9443 wss://data-stream.binance.vision wss://fstream.binance.com; frame-ancestors 'none'" {
			t.Errorf("%s: the policy is %q", target, got)
		}
		if got := w.Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("%s: Cache-Control %q", target, got)
		}
		if !strings.Contains(w.Body.String(), "<title>TradeCraft</title>") {
			t.Errorf("%s: the body is %q", target, w.Body.String())
		}
		if loc := w.Header().Get("Location"); loc != "" {
			t.Errorf("%s: redirected to %s, which would lose the query's page", target, loc)
		}
	}
}

func TestScriptsHaveATagAndNoCache(t *testing.T) {
	h := Handler(files())
	for _, name := range []string{"boot.js", "wasm_exec.js"} {
		w := get(h, "/app/"+name)
		tag := w.Header().Get("ETag")
		if w.Code != 200 || w.Header().Get("Content-Type") != "text/javascript; charset=utf-8" ||
			w.Header().Get("Cache-Control") != "no-cache" || len(tag) != 18 {
			t.Fatalf("%s: %d %v", name, w.Code, w.Header())
		}
		if w = get(h, "/app/"+name, "If-None-Match", tag); w.Code != 304 || w.Body.Len() != 0 {
			t.Errorf("%s with the tag: %d, %d bytes", name, w.Code, w.Body.Len())
		}
	}
	// A changed file has another tag.
	fsys := files()
	was := get(Handler(fsys), "/app/boot.js").Header().Get("ETag")
	fsys["boot.js"] = &fstest.MapFile{Data: []byte("// boot 2")}
	if w := get(Handler(fsys), "/app/boot.js", "If-None-Match", was); w.Code != 200 || w.Body.String() != "// boot 2" {
		t.Errorf("a changed file with the old tag: %d %q", w.Code, w.Body.String())
	}
}

func TestWasmIsServedCompressed(t *testing.T) {
	h := Handler(files())
	r := httptest.NewRequest("GET", "/app/app.wasm", nil)
	r.Header.Set("Accept-Encoding", "gzip, br")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/wasm" || w.Header().Get("Content-Encoding") != "gzip" ||
		w.Header().Get("Vary") != "Accept-Encoding" || w.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	if !bytes.Equal(w.Body.Bytes(), gz) {
		t.Fatal("the body isn't the embedded file")
	}
	tag := w.Header().Get("ETag")
	if len(tag) != 18 || tag[0] != '"' || tag[17] != '"' {
		t.Fatalf("the tag is %s", tag)
	}
	r.Header.Set("If-None-Match", tag)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 304 || w.Body.Len() != 0 {
		t.Fatalf("with the tag: %d, %d bytes", w.Code, w.Body.Len())
	}
	if w.Header().Get("ETag") != tag || w.Header().Get("Vary") != "Accept-Encoding" {
		t.Errorf("the 304's headers: %v", w.Header())
	}
}

func TestWasmWithoutGzipIsUnpacked(t *testing.T) {
	h := Handler(files())
	for _, accept := range []string{"", "br", "gzip;q=0", "identity", "gzip; q=0", "*;q=0", "gzip;q=0, *", "*, gzip;q=0",
		"GZIP;Q=0", "gzip;q=0.0, br", "x-gzip;q=0", "br, *;q=0"} {
		w := get(h, "/app/app.wasm", "Accept-Encoding", accept)
		if w.Code != 200 || w.Header().Get("Content-Type") != "application/wasm" || w.Header().Get("Content-Encoding") != "" {
			t.Fatalf("Accept-Encoding %q: %d %v", accept, w.Code, w.Header())
		}
		if !bytes.Equal(w.Body.Bytes(), wasm) {
			t.Errorf("Accept-Encoding %q: the body is %q", accept, w.Body.Bytes())
		}
		if w.Header().Get("Vary") != "Accept-Encoding" {
			t.Errorf("Accept-Encoding %q: Vary %q", accept, w.Header().Get("Vary"))
		}
	}
	for _, accept := range []string{"gzip", "GZip", "gzip, br", "br;q=1.0, gzip;q=0.8", "*", "br, *;q=0.5", "x-gzip", "*;q=0, gzip",
		"gzip;q=0.001", "deflate, gzip;Q=1"} {
		if w := get(h, "/app/app.wasm", "Accept-Encoding", accept); w.Code != 200 || w.Header().Get("Content-Encoding") != "gzip" {
			t.Errorf("Accept-Encoding %q: %d, Content-Encoding %q", accept, w.Code, w.Header().Get("Content-Encoding"))
		}
	}
	// The two forms don't share a tag: a cache would give one for the other.
	packed := get(h, "/app/app.wasm", "Accept-Encoding", "gzip").Header().Get("ETag")
	plain := get(h, "/app/app.wasm").Header().Get("ETag")
	if packed == plain || plain == "" {
		t.Errorf("the tags are %s and %s", packed, plain)
	}
}

func TestAppWithoutThePageSaysHow(t *testing.T) {
	fsys := files()
	delete(fsys, "app.wasm.gz")
	delete(fsys, "wasm_exec.js")
	delete(fsys, "build.json")
	h := Handler(fsys)
	if w := get(h, "/app"); w.Code != 200 || !strings.Contains(w.Body.String(), "TradeCraft") {
		t.Errorf("/app: %d %q", w.Code, w.Body.String())
	}
	w := get(h, "/app/app.wasm", "Accept-Encoding", "gzip")
	const want = `{"error":"This copy of TradeCraft was built without the web app. Run: go generate ./internal/webapp"}`
	if w.Code != 404 || strings.TrimSpace(w.Body.String()) != want || w.Header().Get("Content-Type") != "application/json" {
		t.Errorf("/app/app.wasm: %d %q %v", w.Code, w.Body.String(), w.Header())
	}
	if w.Header().Get("Content-Encoding") != "" {
		t.Errorf("the error says it is %s", w.Header().Get("Content-Encoding"))
	}
}

func TestNothingElseIsServed(t *testing.T) {
	h := Handler(files())
	if w := get(h, "/app/build.json"); w.Code != 200 || w.Body.String() != `{"go":"go1.27"}` || w.Header().Get("Content-Type") != "application/json" {
		t.Errorf("/app/build.json: %d %q", w.Code, w.Body.String())
	}
	// "/app/x" was here until stage 4: a word under /app is a page's address now, which the page itself
	// answers (TestTheServerServesPageAddresses).
	for _, target := range []string{"/app/../web/index.html", "/app/gen/main.go", "/app/app.wasm.gz", "/app/index.html",
		"/app/boot.js/", "/application", "/app/%2e%2e/index.html", "/app//boot.js"} {
		r := httptest.NewRequest("GET", "/app", nil)
		r.URL.Path = strings.ReplaceAll(target, "%2e", ".") // as a server gives it: not cleaned
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 404 {
			t.Errorf("%s: %d %q", target, w.Code, w.Body.String())
		}
	}
	r := httptest.NewRequest("POST", "/app/boot.js", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 404 {
		t.Errorf("POST: %d", w.Code)
	}
}

func TestTheCommittedPageHasItsParts(t *testing.T) {
	index, err := fs.ReadFile(Files(), "index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`id="giowindow"`, `id="load"`, `id="msg"`, `Loading TradeCraft…`, `<svg`,
		`<script defer src="/app/wasm_exec.js"></script>`, `<script defer src="/app/boot.js"></script>`,
		`<a href="/classic">Open the classic version</a>`} {
		if !bytes.Contains(index, []byte(part)) {
			t.Errorf("index.html has no %s", part)
		}
	}
	if w, b := bytes.Index(index, []byte("wasm_exec.js")), bytes.Index(index, []byte("boot.js")); w > b {
		t.Error("boot.js is loaded before wasm_exec.js")
	}
	// Only our own script files run, so the page has no script of its own.
	if n := bytes.Count(index, []byte("<script")); n != 2 {
		t.Errorf("index.html has %d script elements", n)
	}
	boot, err := fs.ReadFile(Files(), "boot.js")
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(bytes.TrimSpace(boot), []byte("\n")) + 1; n > 40 {
		t.Errorf("boot.js has %d lines, at most 40", n)
	}
	for _, part := range []string{"tcReady", "/app/app.wasm", "tc-first-chart", "tradecraft.theme"} {
		if !bytes.Contains(boot, []byte(part)) {
			t.Errorf("boot.js has no %s", part)
		}
	}
}

func TestTheChartPathServesThePage(t *testing.T) {
	h := Handler(files())
	for _, target := range []string{"/app/chart/AbCd1234/", "/app/chart/AbCd1234", "/app/chart/AbCd1234/?symbol=X"} {
		if w := get(h, target); w.Code != 200 || !strings.Contains(w.Body.String(), "<title>TradeCraft") || w.Header().Get("Content-Security-Policy") != Policy {
			t.Errorf("%s: %d %q", target, w.Code, w.Body.String())
		}
	}
	for _, target := range []string{"/app/chart/../x", "/app/chart/", "/app/chart/a-b/", "/app/chart/ab/cd", "/app/chart/" + strings.Repeat("a", 33)} {
		r := httptest.NewRequest("GET", "/app", nil)
		r.URL.Path = target // as a server gives it: not cleaned
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 404 {
			t.Errorf("%s: %d", target, w.Code)
		}
	}
}
