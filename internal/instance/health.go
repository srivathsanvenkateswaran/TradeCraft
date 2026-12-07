package instance

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// probeClient never goes through a proxy: these are requests to this machine.
var probeClient = &http.Client{Transport: &http.Transport{Proxy: nil}}

// Serves asks base's /api/health whether it is TradeCraft using dataDir. An app from before
// /api/health reported dataDir counts when <root>/data is dataDir. The answer is no when nothing
// listens there or something else answers. It is an error when nobody can tell: no answer within
// timeout, or no way to reach the address.
func Serves(ctx context.Context, base, dataDir string, timeout time.Duration) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/health", nil)
	if err != nil {
		return false, nil // not a URL
	}
	res, err := probeClient.Do(req)
	if err != nil {
		var op *net.OpError
		if ctx.Err() != nil || errors.As(err, &op) && op.Op == "dial" && !refused(err) {
			return false, err
		}
		return false, nil
	}
	defer res.Body.Close()
	var h struct {
		App     string `json:"app"`
		Root    string `json:"root"`
		DataDir string `json:"dataDir"`
	}
	if res.StatusCode != http.StatusOK {
		return false, nil
	}
	if json.NewDecoder(res.Body).Decode(&h) != nil {
		return false, ctx.Err() // an error only when the answer stopped halfway
	}
	if h.App != "tradecraft" {
		return false, nil
	}
	d := h.DataDir
	if d == "" && h.Root != "" {
		d = filepath.Join(h.Root, "data")
	}
	return d != "" && SameDir(d, dataDir), nil
}

// SameDir reports whether a and b are one folder, also through symlinks (/tmp is /private/tmp on
// macOS) and in another case where the file system ignores case.
func SameDir(a, b string) bool {
	if sa, err := os.Stat(a); err == nil {
		if sb, err := os.Stat(b); err == nil {
			return os.SameFile(sa, sb)
		}
	}
	norm := func(p string) string {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if r, err := filepath.EvalSymlinks(p); err == nil {
			p = r
		}
		return filepath.Clean(p)
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(norm(a), norm(b))
	}
	return norm(a) == norm(b)
}
