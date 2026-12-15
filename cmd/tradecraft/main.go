// TradeCraft: a local trading terminal. One Go binary, no runtime to install.
//
//	tradecraft              start on http://localhost:3777 (or the next free port)
//	tradecraft -open        start and open your browser
//	PORT=4000 tradecraft    pick a port
//	tradecraft -host 0.0.0.0     also answer other machines, once each browser is paired with a code
//	tradecraft keys set finnhub  add a data key, typed without showing it (keys list, remove and test too)
//	tradecraft -version          print the version (the release calls this binary tradecraft-server)
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"tradecraft/internal/cli"
	"tradecraft/internal/instance"
	"tradecraft/internal/paths"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
	"tradecraft/internal/version"
	"tradecraft/internal/webapp"
	"tradecraft/web"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "keys" {
		os.Exit(runKeys(os.Args[2:]))
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// runKeys is `tradecraft keys …`: the user's data keys, on the data folder the server would use.
func runKeys(argv []string) int {
	home, err := paths.Resolve("", paths.OS())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return cli.KeysMain(cli.Paths{Root: home.Root, DataDir: home.DataDir}, argv, os.Stdin, os.Stdout, os.Stderr)
}

func run() error {
	host := flag.String("host", envOr("HOST", "127.0.0.1"), "interface to listen on")
	hostNames := flag.String("host-name", "", "more names the server answers to, comma-separated (pi.local, a reverse proxy's name)")
	port := flag.Int("port", envInt("PORT", 3777), "first port to try")
	open := flag.Bool("open", os.Getenv("QT_OPEN") == "1", "open the browser once running")
	dev := flag.Bool("dev", false, "serve the UI from the source checkout's web and internal/webapp/dist folders instead of the embedded copies")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version.Line("tradecraft-server"))
		return nil
	}
	portSet := false
	flag.Visit(func(f *flag.Flag) { portSet = portSet || f.Name == "port" })
	if err := checkPort(*port, portSet, os.Getenv("PORT")); err != nil {
		return err
	}

	home, err := paths.Resolve("", paths.OS())
	if err != nil {
		return err
	}
	var ui fs.FS = web.Files
	page := webapp.Files()
	if *dev {
		if !paths.IsCheckout(home.Root) { // whatever its Kind: next to a data folder the program is Portable
			return fmt.Errorf("-dev needs TradeCraft's folder to be a source checkout, and here it is %s", home.Root)
		}
		ui = os.DirFS(filepath.Join(home.Root, "web"))
		// The page that go generate ./internal/webapp built last, without building the server again.
		page = os.DirFS(filepath.Join(home.Root, "internal", "webapp", "dist"))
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
	usage := server.OpenUsage()
	if usage != nil {
		defer usage.Close() // srv.Stop does; this is for a start that fails, before the folder is freed
	}
	keyStore := server.OpenKeys()
	defer keyStore.Close() // as for the counts
	bars := server.OpenBars(writer)
	if bars != nil {
		defer bars.Close() // as for the counts
	}
	srv := server.New(server.Config{
		Usage:     usage,
		Bars:      bars,
		Keys:      keyStore,
		Host:      *host,
		Web:       ui,
		App:       page,
		CustomDir: home.CustomDir,
		Root:      home.Root,
		HostNames: splitList(*hostNames),
		ShowCode: func(code string, until time.Time) {
			fmt.Printf("  Pair:  %s  (until %s) is the code a browser on another machine types to use TradeCraft\n", code, until.Format("15:04"))
		},
	})
	ln, p, err := server.Listen(*host, *port, 20)
	if err != nil {
		return err
	}
	hs := srv.HTTPServer()
	stop := make(chan struct{}, 1)
	srv.Shutdown = func() { stop <- struct{}{} }

	// From here on Ctrl+C stops the server in order. Until here it ends the process, which may be loading
	// custom indicators for many seconds and hasn't served anyone yet.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)

	// Tell the others that find the lock held how to reach this process: a second TradeCraft names the
	// URL, and tradecraft-cli sends its alert changes there. A crash leaves the record, and the next
	// writer removes it.
	info := instance.Info{Port: p, URL: server.LocalURL(*host, p), DataDir: store.DataDir,
		Version: version.Short(), Started: time.Now().UTC().Format(time.RFC3339)}
	if err := writer.Announce(info); err != nil {
		log.Printf("couldn't write %s: %v", instance.File, err)
	}

	url := info.PageURL()
	fmt.Printf("\n  TradeCraft %s is running\n\n  Open:  %s\n  Stop:  Ctrl+C\n  Data:  %s\n", version.Short(), url, store.DataDir)
	if *host != "127.0.0.1" && *host != "localhost" {
		var lan []string
		for _, a := range server.LANAddresses() {
			if strings.Contains(a, ".") && a != "127.0.0.1" {
				lan = append(lan, fmt.Sprintf("http://%s:%d", a, p))
			}
		}
		fmt.Printf("  Also on your network: %s\n", strings.Join(lan, "  "))
	}
	if !loopback(*host) {
		// Browsers on other machines see nothing until they are paired. A new code prints here whenever one
		// is needed: each pairs one browser.
		srv.Pairing().Code()
		fmt.Println("         It crosses the network as plain text: pair on a network you trust, or behind HTTPS.")
		fmt.Printf("         Paired browsers: %s/pair on this machine, or tradecraft-cli pairing\n", url)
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

// openBrowser is a variable for the tests.
var openBrowser = server.OpenBrowser

// checkPort says what is wrong when port, from -port when flagSet and else from PORT (env), isn't a port.
func checkPort(port int, flagSet bool, env string) error {
	if port >= 0 && port <= 65535 {
		return nil
	}
	if !flagSet && env != "" {
		return fmt.Errorf("PORT is set to %s, which isn't a port: ports go from 0 to 65535", env)
	}
	return fmt.Errorf("-port %d isn't a port: ports go from 0 to 65535", port)
}

// loopback reports whether host is only reachable from this machine.
func loopback(host string) bool {
	host = strings.Trim(host, "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func splitList(s string) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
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
