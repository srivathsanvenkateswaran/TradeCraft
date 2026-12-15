package marketinfo

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/providers"
)

func withRefCache(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	was, writable := providers.RefCache()
	providers.SetRefCache(dir, true)
	httpx.Shared = httpx.NewCache(400)
	t.Cleanup(func() { providers.SetRefCache(was, writable); httpx.Shared = httpx.NewCache(400) })
	return dir
}

func files(t *testing.T, dir string) []string {
	t.Helper()
	m, _ := filepath.Glob(filepath.Join(dir, "*"))
	return m
}

// A file past every lifetime is swept when its provider's next answer is written.
func TestTheRefCacheIsSwept(t *testing.T) {
	dir := filepath.Join(withRefCache(t), "panels", "finnhub")
	os.MkdirAll(dir, 0o700)
	old := filepath.Join(dir, "old.json")
	os.WriteFile(old, []byte("[]"), 0o600)
	at := time.Now().Add(-2 * fundamentalsAge)
	os.Chtimes(old, at, at)
	if _, err := refCached("finnhub", "a", newsAge, func() (int, error) { return 1, nil }); err != nil {
		t.Fatal(err)
	}
	if got := files(t, dir); len(got) != 1 || got[0] == old {
		t.Errorf("%v", got)
	}
}

// What a key fetched while it is being removed isn't written after it was.
func TestAFetchDuringForgetIsntKept(t *testing.T) {
	dir := filepath.Join(withRefCache(t), "panels", "finnhub")
	started, release := make(chan struct{}), make(chan struct{})
	done := make(chan struct{})
	go func() {
		refCached("finnhub", "late", newsAge, func() (int, error) { close(started); <-release; return 1, nil })
		close(done)
	}()
	<-started
	if err := providers.Forget("finnhub"); err != nil {
		t.Fatal(err)
	}
	close(release)
	<-done
	if got := files(t, dir); len(got) != 0 {
		t.Errorf("written after the key was removed: %v", got)
	}
}
