// TradeCraft: a local trading terminal. One Go binary, no runtime to install.
//
//	tradecraft              start on http://localhost:3777 (or the next free port)
//	tradecraft -open        start and open your browser
//	PORT=4000 tradecraft    pick a port
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"tradecraft/internal/server"
	"tradecraft/internal/store"
	"tradecraft/web"
)

func main() {
	host := flag.String("host", envOr("HOST", "127.0.0.1"), "interface to listen on")
	port := flag.Int("port", envInt("PORT", 3777), "first port to try")
	open := flag.Bool("open", os.Getenv("QT_OPEN") == "1", "open the browser once running")
	dev := flag.Bool("dev", false, "serve the UI from ./web on disk instead of the embedded copy")
	legacy := flag.String("legacy", os.Getenv("QT_LEGACY_URL"), "Node reference server for routes not yet ported (e.g. http://localhost:3777)")
	flag.Parse()

	cwd, _ := os.Getwd()
	root := server.ProjectRoot(cwd)
	if os.Getenv("QT_DATA_DIR") == "" {
		store.DataDir = filepath.Join(root, "data")
	}
	if err := store.Init(); err != nil {
		log.Fatalf("data folder: %v", err)
	}

	var ui fs.FS = web.Files
	if *dev {
		ui = os.DirFS(filepath.Join(root, "web"))
	}
	srv := server.New(server.Config{
		Host:      *host,
		Web:       ui,
		CustomDir: filepath.Join(root, "custom"),
		Root:      root,
		Legacy:    *legacy,
	})

	ln, p, err := listen(*host, *port, 20)
	if err != nil {
		log.Fatal(err)
	}
	hs := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second}
	stop := make(chan struct{}, 1)
	srv.Shutdown = func() { stop <- struct{}{} }

	url := fmt.Sprintf("http://localhost:%d", p)
	fmt.Printf("\n  TradeCraft %s is running\n\n  Open:  %s\n  Stop:  Ctrl+C\n  Data:  %s\n", server.Version, url, store.DataDir)
	if *legacy != "" {
		fmt.Printf("  Legacy: unported routes go to %s\n", *legacy)
	}
	if *host != "127.0.0.1" && *host != "localhost" {
		var lan []string
		for _, a := range server.LANAddresses() {
			if strings.Contains(a, ".") && a != "127.0.0.1" {
				lan = append(lan, fmt.Sprintf("http://%s:%d", a, p))
			}
		}
		fmt.Printf("  Also on your network: %s\n", strings.Join(lan, "  "))
	}
	fmt.Println()
	if *open {
		openBrowser(url)
	}

	go func() {
		if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sig:
	case <-stop:
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	hs.Shutdown(ctx)
	fmt.Println("\n  Stopped.")
}

// listen takes the first free port from start, trying up to tries more.
func listen(host string, start, tries int) (net.Listener, int, error) {
	var last error
	for p := start; p <= start+tries; p++ {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(p)))
		if err == nil {
			return ln, p, nil
		}
		last = err
	}
	return nil, 0, last
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", `""`, url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil && v > 0 {
		return v
	}
	return def
}
