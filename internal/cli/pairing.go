package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"time"

	"tradecraft/internal/server"
)

const pairingHelp = `  pairing                  the code and the paired browsers
  pairing revoke <id>      unpair one browser; it sees nothing more, open pages included
  pairing revoke all       unpair every browser
  pairing resume           lift the pauses after wrong codes
  pairing host-code        the host code, for a server started with -host-pairing (in Docker, say): the
                           browser on this computer that types it is paired as this computer's own

It asks the TradeCraft running on this data folder, or with --connect the one at that address, which
answers only on its own machine. With none running it reads and changes the data folder's pairing.json.`

// PairingMain is ` + "`tradecraft pairing …`" + `: argv is what follows pairing, and p the folders that the server
// found. In a container, docker exec runs it beside the server.
func PairingMain(p Paths, argv []string, stdout, stderr io.Writer) int {
	a, err := parseArgs(argv, flagSpec{"json": false, "help": false, "h": false})
	if err != nil {
		fmt.Fprintf(stderr, "tradecraft pairing: %v\n", err)
		return 2
	}
	if a.on("help") || a.on("h") {
		fmt.Fprintf(stdout, "tradecraft pairing [list|revoke <id>|revoke all|resume|host-code]\n\n%s\n", pairingHelp)
		return 0
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	e := &env{ctx: ctx, b: NewLocal(p, ""), paths: p, json: a.on("json"), in: strings.NewReader(""), out: stdout, errOut: stderr}
	if err := runPairing(e, a); err != nil {
		fmt.Fprintf(stderr, "tradecraft pairing: %v\n", err)
		var ue usageError
		if errors.As(err, &ue) {
			return 2
		}
		return 1
	}
	return 0
}

// pairingReply is GET /api/pairing's answer. Code is "" when no app is running.
type pairingReply struct {
	Code            string           `json:"code,omitempty"`
	Until           *time.Time       `json:"until,omitempty"`
	Browsers        []server.Browser `json:"browsers"`
	PausedUntil     *time.Time       `json:"pausedUntil,omitempty"`
	PausedAddresses []server.Pause   `json:"pausedAddresses,omitempty"`
}

// runPairing shows the code for pairing a browser on another machine and the paired browsers, and revokes
// them. The app on this data folder answers when one runs; without one, the browsers are read from and
// revoked in pairing.json, under the data folder's lock. Over --connect it is that app, which answers
// only when the CLI runs on its machine.
func runPairing(e *env, a args) error {
	sub := "list"
	if len(a.pos) > 0 {
		sub = a.pos[0]
	}
	switch sub {
	case "list", "ls", "show":
		app, local, err := pairingTarget(e)
		if err != nil {
			return err
		}
		var r pairingReply
		if app != nil {
			raw, err := app.do(e.ctx, http.MethodGet, "/api/pairing", nil, nil)
			if err != nil {
				return err
			}
			if e.json {
				return e.printJSON(raw)
			}
			if err := json.Unmarshal(raw, &r); err != nil {
				return err
			}
		} else {
			if r.Browsers, err = server.ListFile(local.Paths.DataDir); err != nil {
				return err
			}
			if r.Browsers == nil {
				r.Browsers = []server.Browser{}
			}
			if e.json {
				return e.printValue(r)
			}
		}
		printPairing(e, r, app != nil)
		return nil
	case "revoke", "rm", "remove":
		if len(a.pos) < 2 {
			return usageError{"pairing revoke needs a browser's id (pairing lists them) or all"}
		}
		id := a.pos[1]
		n, err := revokePairing(e, id)
		if err != nil {
			return err
		}
		if e.json {
			return e.printValue(map[string]any{"ok": true, "revoked": n})
		}
		fmt.Fprintf(e.out, "Revoked %d browser%s.\n", n, map[bool]string{true: "", false: "s"}[n == 1])
		return nil
	case "resume":
		app, _, err := pairingTarget(e)
		if err != nil {
			return err
		}
		if app == nil {
			return fmt.Errorf("TradeCraft isn't running on this data folder: there is no pause to lift (pauses end with the app)")
		}
		if _, err := app.do(e.ctx, http.MethodPost, "/api/pairing/resume", nil, []byte("{}")); err != nil {
			return err
		}
		if e.json {
			return e.printValue(map[string]bool{"ok": true})
		}
		fmt.Fprintln(e.out, "Pairing resumed: the pauses after wrong codes are lifted.")
		return nil
	case "host-code":
		app, _, err := pairingTarget(e)
		if err != nil {
			return err
		}
		if app == nil {
			return fmt.Errorf("TradeCraft isn't running on this data folder: a host code comes from the running server")
		}
		raw, err := app.do(e.ctx, http.MethodPost, "/api/pairing/host-code", nil, []byte("{}"))
		if err != nil {
			return err
		}
		if e.json {
			return e.printJSON(raw)
		}
		var r struct {
			Code  string    `json:"code"`
			Until time.Time `json:"until"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		fmt.Fprintf(e.out, "Host code: %s (until %s). Type it on /pair in a browser on the computer TradeCraft runs on;\n"+
			"it pairs that one browser as the host: keys, custom indicators, pairing others.\n", r.Code, r.Until.Local().Format("15:04"))
		return nil
	}
	return usageError{fmt.Sprintf("unknown pairing command %q: list, revoke, resume or host-code", sub)}
}

// pairingTarget is the app that answers for pairing, or (headless, with none running) the local backend.
func pairingTarget(e *env) (*Remote, *Local, error) {
	switch b := e.b.(type) {
	case *Remote:
		return b, nil, nil
	case *Local:
		b.setup()
		if b.Paths.DataDir == "" {
			return nil, nil, b.Paths.errNoData()
		}
		return b.runningApp(e.ctx), b, nil
	}
	return nil, nil, fmt.Errorf("pairing works headless or with --connect")
}

func revokePairing(e *env, id string) (int, error) {
	if l, ok := e.b.(*Local); ok {
		l.setup()
		if l.Paths.DataDir == "" {
			return 0, l.Paths.errNoData()
		}
		app, unlock, err := l.alertWriter(e.ctx, "no browser was unpaired")
		if err != nil {
			return 0, err
		}
		if app == nil {
			defer unlock()
			n, err := server.RevokeFile(l.Paths.DataDir, id)
			if err == nil && n == 0 {
				err = fmt.Errorf("no paired browser has the id %s", id)
			}
			return n, err
		}
		return revokeOn(e.ctx, app, id)
	}
	app, _, err := pairingTarget(e)
	if err != nil {
		return 0, err
	}
	return revokeOn(e.ctx, app, id)
}

func revokeOn(ctx context.Context, app *Remote, id string) (int, error) {
	raw, err := app.do(ctx, http.MethodDelete, "/api/pairing/browsers/"+url.PathEscape(id), nil, nil)
	if err != nil {
		return 0, err
	}
	var r struct{ Revoked int }
	json.Unmarshal(raw, &r)
	return r.Revoked, nil
}

func printPairing(e *env, r pairingReply, running bool) {
	if running && r.Code != "" && r.Until != nil {
		fmt.Fprintf(e.out, "Pairing code: %s (until %s). Type it on the other machine's /pair page; it pairs one browser.\n\n",
			r.Code, r.Until.Local().Format("15:04"))
	} else if !running {
		fmt.Fprintln(e.out, "TradeCraft isn't running on this data folder, so there is no pairing code. Paired browsers:")
	}
	if r.PausedUntil != nil {
		fmt.Fprintf(e.out, "Pairing is paused for everyone until %s after too many wrong codes.\n", r.PausedUntil.Local().Format("15:04"))
	}
	for _, p := range r.PausedAddresses {
		fmt.Fprintf(e.out, "%s is paused until %s after wrong codes.\n", p.Address, p.Until.Local().Format("15:04"))
	}
	if r.PausedUntil != nil || len(r.PausedAddresses) > 0 {
		fmt.Fprint(e.out, "tradecraft-cli pairing resume lifts the pauses.\n\n")
	}
	if len(r.Browsers) == 0 {
		fmt.Fprintln(e.out, "No browser is paired.")
		return
	}
	t := newTable(e.out)
	t.row("ID", "BROWSER", "ADDRESS", "PAIRED", "LAST SEEN")
	for _, b := range r.Browsers {
		t.row(b.ID, b.Name, b.Address, b.Paired.Local().Format("2006-01-02"), b.LastSeen.Local().Format("2006-01-02 15:04"))
	}
	t.flush()
}
