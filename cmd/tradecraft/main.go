// TradeCraft: a local trading terminal. One Go binary, no runtime to install.
//
//	tradecraft              start on http://localhost:3777 (or the next free port)
//	tradecraft -open        start and open your browser
//	PORT=4000 tradecraft    pick a port
//	tradecraft -host 0.0.0.0     also answer other machines, once each browser is paired with a code
//	tradecraft keys set finnhub  add a data key, typed without showing it (keys list, remove and test too)
//	tradecraft -host 0.0.0.0 -host-pairing   also print a host code, which pairs this computer's own
//	                             browser as the host when it can't use localhost (Docker's default)
//	tradecraft pairing host-code the host code again, run beside the server (docker exec)
//	tradecraft health            exit 0 when the server on this data folder answers (Docker's health check)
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
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "keys":
			os.Exit(runKeys(os.Args[2:]))
		case "pairing":
			os.Exit(runPairing(os.Args[2:]))
		case "health":
			os.Exit(runHealth())
		}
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

// runPairing is `tradecraft pairing …`: the codes and the paired browsers of the server on this data folder.
func runPairing(argv []string) int {
	home, err := paths.Resolve("", paths.OS())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return cli.PairingMain(cli.Paths{Root: home.Root, DataDir: home.DataDir}, argv, os.Stdout, os.Stderr)
}

// runHealth is `tradecraft health`: 0 when the server on this data folder answers, 1 when none does.
func runHealth() int {
	home, err := paths.Resolve("", paths.OS())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if u := cli.RunningApp(ctx, home.DataDir); u != "" {
		fmt.Println("TradeCraft answers at", u)
		return 0
	}
	fmt.Fprintln(os.Stderr, "No TradeCraft answers on", home.DataDir)
	return 1
}

func run() error {
	host := flag.String("host", envOr("HOST", "127.0.0.1"), "interface to listen on")
	hostNames := flag.String("host-name", os.Getenv("TC_HOST_NAME"), "more names the server answers to, comma-separated (pi.local, a reverse proxy's name); TC_HOST_NAME too")
	hostPairing := flag.Bool("host-pairing", os.Getenv("TC_HOST_PAIRING") == "1", "also print a host code: the browser that types it is paired as this computer's own, wherever it connects from (Docker); TC_HOST_PAIRING=1 too")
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
				openBrowser(held.Info.AppURL())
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
	bars := server.OpenBars(writer, home.CacheDir)
	if bars != nil {
		defer bars.Close() // as for the counts
	}
	var url string // the page's address, once the server listens
	hostShown := false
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
		HostPairing: *hostPairing,
		// The pairing keeps the host codes' calls in order. The first comes after the start-up lines, with
		// what it is for; a later one is a line.
		ShowHostCode: func(code string, until time.Time) {
			if hostShown {
				fmt.Printf("  Host:  %s  (until %s) is the new host code, for this computer's own browser at %s/pair\n", code, until.Format("15:04"), url)
				return
			}
			hostShown = true
			fmt.Printf("  Host:  open %s/pair on this computer and type %s  (until %s)\n", url, code, until.Format("15:04"))
			fmt.Println("         It pairs that browser as this computer's own: keys, indicators, pairing others.")
			fmt.Println("         A new one: tradecraft-server pairing host-code on this computer (in Docker: docker exec), or a restart.")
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
		Version: version.Short(), Started: time.Now().UTC().Format(time.RFC3339), App: srv.AppBuilt()}
	if err := writer.Announce(info); err != nil {
		log.Printf("couldn't write %s: %v", instance.File, err)
	}

	url = info.PageURL()
	fmt.Printf("\n  TradeCraft %s is running\n\n  Open:  %s\n  Stop:  Ctrl+C\n  Data:  %s\n", version.Short(), info.AppURL(), store.DataDir)
	if *host != "127.0.0.1" && *host != "localhost" {
		var lan []string
		for _, a := range server.LANAddresses() {
			if strings.Contains(a, ".") && a != "127.0.0.1" {
				lan = append(lan, instance.Info{URL: fmt.Sprintf("http://%s:%d", a, p), App: info.App}.AppURL())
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
	if srv.Pairing().NeedsHostCode() {
		srv.Pairing().HostCode()
	}
	if !info.App {
		fmt.Println("  This build has no page for /app, so / is the classic version. To build it: go generate ./internal/webapp")
	}
	fmt.Println()
	if *open {
		openBrowser(info.AppURL())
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
