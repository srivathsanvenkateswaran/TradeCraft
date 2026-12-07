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

	"tradecraft/internal/instance"
	"tradecraft/internal/paths"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
	"tradecraft/web"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	host := flag.String("host", envOr("HOST", "127.0.0.1"), "interface to listen on")
	port := flag.Int("port", envInt("PORT", 3777), "first port to try")
	open := flag.Bool("open", os.Getenv("QT_OPEN") == "1", "open the browser once running")
	dev := flag.Bool("dev", false, "serve the UI from the source checkout's web folder instead of the embedded copy")
	flag.Parse()

	home, err := paths.Resolve("", paths.OS())
	if err != nil {
		return err
	}
	var ui fs.FS = web.Files
	if *dev {
		if !paths.IsCheckout(home.Root) { // whatever its Kind: next to a data folder the program is Portable
			return fmt.Errorf("-dev needs TradeCraft's folder to be a source checkout, and here it is %s", home.Root)
		}
		ui = os.DirFS(filepath.Join(home.Root, "web"))
	}

	// One process at a time writes the data folder. The lock comes before server.New, which reads the
	// state and starts the alert checker. srv.Stop frees it, and the deferred Release does when the start fails.
	writer, err := instance.Acquire(home.DataDir)
	if err != nil {
		var held *instance.Held
		switch {
		case !errors.As(err, &held):
			if home.DataDirFromEnv {
				err = fmt.Errorf("%w (QT_DATA_DIR is set to this folder)", err)
			}
		case *open && held.Known:
			if ok, _ := instance.Serves(context.Background(), held.Info.URL, home.DataDir, 2*time.Second); ok {
				openBrowser(held.Info.PageURL())
			}
		}
		return err
	}
	defer writer.Release()

	store.DataDir = home.DataDir
	srv := server.New(server.Config{
		Host:      *host,
		Web:       ui,
		CustomDir: home.CustomDir,
		Root:      home.Root,
	})
	ln, p, err := listen(*host, *port, 20)
	if err != nil {
		return err
	}
	hs := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second}
	stop := make(chan struct{}, 1)
	srv.Shutdown = func() { stop <- struct{}{} }

	// From here on Ctrl+C stops the server in order. Until here it ends the process, which may be loading
	// custom indicators for many seconds and hasn't served anyone yet.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)

	// Tell the others that find the lock held how to reach this process: a second TradeCraft names the
	// URL, and tradecraft-cli sends its alert changes there. A crash leaves the record, and the next
	// writer removes it.
	info := instance.Info{Port: p, URL: localURL(*host, p), DataDir: store.DataDir,
		Version: server.Version, Started: time.Now().UTC().Format(time.RFC3339)}
	if err := writer.Announce(info); err != nil {
		log.Printf("couldn't write %s: %v", instance.File, err)
	}

	url := info.PageURL()
	fmt.Printf("\n  TradeCraft %s is running\n\n  Open:  %s\n  Stop:  Ctrl+C\n  Data:  %s\n", server.Version, url, store.DataDir)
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

	failed := make(chan error, 1)
	go func() { failed <- hs.Serve(ln) }()
	select {
	case err = <-failed:
	case <-sig:
	case <-stop:
	}
	signal.Stop(sig) // the next Ctrl+C ends a stop that hangs
	if cerr := srv.Stop(hs, writer); err == nil {
		err = cerr
	}
	if err == nil {
		fmt.Println("\n  Stopped.")
	}
	return err
}

// listen takes the first free port from start, trying up to tries more. It returns the port it
// got (the system's pick for -port 0).
func listen(host string, start, tries int) (net.Listener, int, error) {
	var last error
	for p := start; p <= start+tries; p++ {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(p)))
		if err == nil {
			if a, ok := ln.Addr().(*net.TCPAddr); ok {
				p = a.Port
			}
			return ln, p, nil
		}
		last = err
	}
	return nil, 0, last
}

// localURL is the address this machine reaches the app at: loopback when it listens on every
// interface.
func localURL(host string, port int) string {
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(port))
}

// openBrowser is a variable for the tests.
var openBrowser = func(url string) {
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
