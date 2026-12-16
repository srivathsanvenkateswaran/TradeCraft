package webapp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"testing"
)

// pageLimit is the most a first visit may download of the program, in bytes. It was 8 MB from stage 1c until
// stage 4's watchlist brought the page to within 230 bytes of it, with the screener, the heatmap and the news
// pages still to come; on 2026-12-16 it became 9 MB (docs/web-perf.md, "Stage 4's page").
const pageLimit = 9_000_000

// The page that is built into the server is at most pageLimit, and build.json is about that one. Without
// the page there is nothing to test, but with TRADECRAFT_REQUIRE_PAGE=1, as in CI, that fails.
func TestThePageFitsItsLimit(t *testing.T) {
	gz, err := fs.ReadFile(Files(), "app.wasm.gz")
	if errors.Is(err, fs.ErrNotExist) {
		const how = "the page isn't built: go generate ./internal/webapp"
		if os.Getenv("TRADECRAFT_REQUIRE_PAGE") == "1" {
			t.Fatal(how)
		}
		t.Skip(how)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("app.wasm.gz is %d bytes", len(gz))
	if len(gz) > pageLimit {
		t.Errorf("app.wasm.gz is %d bytes, more than %d", len(gz), pageLimit)
	}
	b, err := fs.ReadFile(Files(), "build.json")
	if err != nil {
		t.Fatal(err)
	}
	var build struct {
		Gzip   int    `json:"gzip"`
		SHA256 string `json:"sha256"`
	}
	if err := json.Unmarshal(b, &build); err != nil {
		t.Fatalf("build.json: %v", err)
	}
	sum := sha256.Sum256(gz)
	if want := hex.EncodeToString(sum[:]); build.SHA256 != want || build.Gzip != len(gz) {
		t.Errorf("build.json has %d bytes with the hash %s; app.wasm.gz has %d with %s", build.Gzip, build.SHA256, len(gz), want)
	}
	if _, err := fs.Stat(Files(), "wasm_exec.js"); err != nil {
		t.Errorf("Go's loader isn't built: %v", err)
	}
}
