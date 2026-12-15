package marketinfo

// The panels' reference cache: each answer kept in memory, and on disk under data/cache/ref/panels/<provider>/
// for the data design's lifetimes (calendars an hour, news five minutes, fundamentals a day), so that a
// restart doesn't ask again. Removing a provider's key deletes what it fetched (providers.Forget).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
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

func init() {
	providers.OnForget(func(provider string) error {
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

// refCached is fn's answer for key from provider, kept ttl in memory and on disk. An error isn't kept.
func refCached[T any](provider, key string, ttl time.Duration, fn func() (T, error)) (T, error) {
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
		v, err := fn()
		if _, writable := providers.RefCache(); err == nil && file != "" && writable {
			if b, err := json.Marshal(v); err == nil && os.MkdirAll(filepath.Dir(file), 0o700) == nil {
				tmp := file + ".tmp"
				if os.WriteFile(tmp, b, 0o600) == nil {
					os.Rename(tmp, file)
				}
			}
		}
		return v, err
	})
}
