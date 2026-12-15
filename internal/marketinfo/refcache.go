package marketinfo

// The panels' reference cache: each answer kept in memory, and on disk under data/cache/ref/panels/<provider>/
// for the data design's lifetimes (calendars an hour, news five minutes, fundamentals a day), so that a
// restart doesn't ask again. Removing a provider's key deletes what it fetched (providers.Forget).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/providers"
)

// The lifetimes of the data design's reference cache.
const (
	newsAge         = 5 * time.Minute
	calendarAge     = time.Hour
	fundamentalsAge = 24 * time.Hour
)

// forgotten counts each provider's removals: a fetch that began before one doesn't write after it.
var forgotten = struct {
	sync.Mutex
	gen   map[string]int
	swept map[string]time.Time // when each provider's folder was last swept
}{gen: map[string]int{}, swept: map[string]time.Time{}}

func generation(provider string) int {
	forgotten.Lock()
	defer forgotten.Unlock()
	return forgotten.gen[provider]
}

func init() {
	providers.OnForget(func(provider string) error {
		forgotten.Lock()
		forgotten.gen[provider]++
		forgotten.Unlock()
		httpx.Shared.ForgetPrefix(provider + ":panel:")
		if dir := panelDir(provider); dir != "" {
			return os.RemoveAll(dir)
		}
		return nil
	})
}

// panelDir is where provider's answers are kept on disk, "" when nothing is.
func panelDir(provider string) string {
	dir, _ := providers.RefCache()
	if dir == "" || provider == "" {
		return ""
	}
	return filepath.Join(dir, "panels", provider)
}

// refCached is fn's answer for key from provider, kept ttl in memory and on disk. An error isn't kept. Callers
// asking at once share one fetch, which runs on a ctx that isn't cancelled with the caller that began it; a
// caller already gone starts none.
func refCached[T any](ctx context.Context, provider, key string, ttl time.Duration, fn func(ctx context.Context) (T, error)) (T, error) {
	if err := ctx.Err(); err != nil {
		var zero T
		return zero, err
	}
	fetchCtx := context.WithoutCancel(ctx)
	return cached(provider+":panel:"+key, ttl, func() (T, error) {
		var file string
		if dir := panelDir(provider); dir != "" {
			sum := sha256.Sum256([]byte(key))
			file = filepath.Join(dir, hex.EncodeToString(sum[:12])+".json")
			if st, err := os.Stat(file); err == nil && time.Since(st.ModTime()) < ttl {
				if b, err := os.ReadFile(file); err == nil {
					var v T
					if json.Unmarshal(b, &v) == nil {
						return v, nil
					}
				}
			}
		}
		gen := generation(provider)
		v, err := fn(fetchCtx)
		if _, writable := providers.RefCache(); err == nil && file != "" && writable {
			if b, err := json.Marshal(v); err == nil {
				// Under the lock that Forget's count takes, so that a removal can't come between the check and the write.
				forgotten.Lock()
				if forgotten.gen[provider] == gen && os.MkdirAll(filepath.Dir(file), 0o700) == nil {
					tmp := file + ".tmp"
					if os.WriteFile(tmp, b, 0o600) == nil {
						os.Rename(tmp, file)
					}
				}
				forgotten.Unlock()
				sweep(provider, filepath.Dir(file))
			}
		}
		return v, err
	})
}

// sweep deletes provider's files that are past every lifetime, at most once a minute.
func sweep(provider, dir string) {
	forgotten.Lock()
	if time.Since(forgotten.swept[provider]) < time.Minute {
		forgotten.Unlock()
		return
	}
	forgotten.swept[provider] = time.Now()
	forgotten.Unlock()
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > fundamentalsAge {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
