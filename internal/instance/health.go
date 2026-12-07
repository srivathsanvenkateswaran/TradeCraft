package instance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	return realPath(a) == realPath(b)
}

// DirID is an opaque id of a data folder: the first half of the SHA-256 of its absolute path with the
// symlinks resolved, in hex. It is the same for every process on the folder and through every symlink to
// it. A folder that was moved has another id, and so has one that is named in another case on a Mac.
func DirID(dir string) string {
	sum := sha256.Sum256([]byte("TradeCraft data folder\x00" + realPath(dir)))
	return hex.EncodeToString(sum[:16])
}

// realPath is the absolute path of p without symlinks, and in lower case on Windows, which ignores case.
func realPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	if p = filepath.Clean(p); runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}
