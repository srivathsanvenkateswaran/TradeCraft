package marketinfo

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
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
	if _, err := refCached(context.Background(), "finnhub", "a", newsAge, func(context.Context) (int, error) { return 1, nil }); err != nil {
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
		refCached(context.Background(), "finnhub", "late", newsAge, func(context.Context) (int, error) { close(started); <-release; return 1, nil })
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

// A shared fetch isn't stopped by the caller that began it going away, and a caller already gone starts none.
func TestASharedFetchOutlivesItsFirstCaller(t *testing.T) {
	withRefCache(t)
	first, cancel := context.WithCancel(context.Background())
	started, release := make(chan struct{}), make(chan struct{})
	var sawCancel atomic.Bool
	go refCached(first, "nasdaq", "shared", newsAge, func(ctx context.Context) (int, error) {
		close(started)
		<-release
		sawCancel.Store(ctx.Err() != nil)
		return 7, nil
	})
	<-started
	got := make(chan int)
	go func() {
		v, _ := refCached(context.Background(), "nasdaq", "shared", newsAge, func(context.Context) (int, error) { return 0, nil })
		got <- v
	}()
	time.Sleep(20 * time.Millisecond) // the second caller joins
	cancel()
	close(release)
	if v := <-got; v != 7 || sawCancel.Load() {
		t.Errorf("the second caller got %d; the fetch saw the cancel: %v", v, sawCancel.Load())
	}
	asked := false
	if _, err := refCached(first, "nasdaq", "another", newsAge, func(context.Context) (int, error) { asked = true; return 1, nil }); err == nil || asked {
		t.Errorf("a caller gone: %v, asked %v", err, asked)
	}
}
