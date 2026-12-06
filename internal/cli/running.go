package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/instance"
)

// Finding a TradeCraft app that is running on the same data folder. The app keeps its alerts in
// memory and saves the whole list on every change, so an alert written into alerts.json under it
// is lost at its next save; headless alert changes go to the app instead.

// probePorts are where cmd/tradecraft listens when its running-app file is missing (an older
// build, or a file removed by hand): 3777 and the 20 ports after it, or after PORT.
var probePorts = func() []int {
	starts := []int{3777}
	if p, err := strconv.Atoi(os.Getenv("PORT")); err == nil && p > 0 && p != 3777 {
		starts = append(starts, p)
	}
	var out []int
	for _, s := range starts {
		for p := s; p <= s+20; p++ {
			out = append(out, p)
		}
	}
	return out
}

// probeClient never goes through a proxy: these are loopback requests.
var probeClient = &http.Client{Transport: &http.Transport{Proxy: nil}}

// RunningApp is the URL of a TradeCraft app serving dataDir, or "". It reads the app's
// running-app file in dataDir first; the file counts when its pid is alive and its URL answers
// /api/health as TradeCraft on the same data folder. Otherwise it asks /api/health on the default
// ports.
func RunningApp(ctx context.Context, dataDir string) string {
	if dataDir == "" {
		return ""
	}
	if info, ok := instance.Read(dataDir); ok && info.URL != "" && instance.Alive(info.PID) {
		if servesDataDir(ctx, info.URL, dataDir, 2*time.Second) {
			return info.URL
		}
	}
	ports := probePorts()
	found := make([]bool, len(ports))
	var wg sync.WaitGroup
	for i, p := range ports {
		wg.Add(1)
		go func() {
			defer wg.Done()
			found[i] = servesDataDir(ctx, "http://127.0.0.1:"+strconv.Itoa(p), dataDir, 500*time.Millisecond)
		}()
	}
	wg.Wait()
	for i, ok := range found {
		if ok {
			return "http://127.0.0.1:" + strconv.Itoa(ports[i])
		}
	}
	return ""
}

// servesDataDir asks base's /api/health whether it is TradeCraft using dataDir. An app from before
// /api/health reported dataDir counts when <root>/data is dataDir.
func servesDataDir(ctx context.Context, base, dataDir string, timeout time.Duration) bool {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/health", nil)
	if err != nil {
		return false
	}
	res, err := probeClient.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var h struct {
		App     string `json:"app"`
		Root    string `json:"root"`
		DataDir string `json:"dataDir"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&h) != nil || h.App != "tradecraft" {
		return false
	}
	d := h.DataDir
	if d == "" && h.Root != "" {
		d = filepath.Join(h.Root, "data")
	}
	return d != "" && sameDir(d, dataDir)
}

// sameDir compares folders after resolving symlinks (/tmp is /private/tmp on macOS).
func sameDir(a, b string) bool {
	norm := func(p string) string {
		p = absPath(p)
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
