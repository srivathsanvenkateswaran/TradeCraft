package cli

import (
	"context"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"

	"tradecraft/internal/instance"
)

// Finding a TradeCraft app that is running on the same data folder. The app keeps its alerts in
// memory and saves the whole list on every change, so an alert written into alerts.json under it
// is lost at its next save; headless alert changes go to the app instead.

// defaultPort is cmd/tradecraft's. The process tests build tradecraft-cli with an empty one (-ldflags -X),
// so that it doesn't ask the TradeCraft that whoever runs the tests has open.
var defaultPort = "3777"

// probePorts are where cmd/tradecraft listens when its running-app file is missing (an older
// build, or a file removed by hand): 3777 and the 20 ports after it, or after PORT.
var probePorts = func() []int {
	var starts []int
	for _, s := range []string{defaultPort, os.Getenv("PORT")} {
		if p, err := strconv.Atoi(s); err == nil && p > 0 && !slices.Contains(starts, p) {
			starts = append(starts, p)
		}
	}
	var out []int
	for _, s := range starts {
		for p := s; p <= s+20; p++ {
			out = append(out, p)
		}
	}
	return out
}

// RunningApp is the URL of a TradeCraft app serving dataDir, or "". It reads the app's
// running-app file in dataDir first; the file counts when its pid is alive and its URL answers
// /api/health as TradeCraft on the same data folder. Otherwise it asks /api/health on the default
// ports.
func RunningApp(ctx context.Context, dataDir string) string {
	if dataDir == "" {
		return ""
	}
	if info, ok := instance.Read(dataDir); ok && info.URL != "" && instance.Alive(info.PID) {
		if ok, _ := instance.Serves(ctx, info.URL, dataDir, 2*time.Second); ok {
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
			found[i], _ = instance.Serves(ctx, "http://127.0.0.1:"+strconv.Itoa(p), dataDir, 500*time.Millisecond)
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
