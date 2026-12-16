package shell

import (
	"context"
	"encoding/json"
	"time"

	"tradecraft/internal/market"
	"tradecraft/internal/paper"
)

// What stage 4's panels get from outside, as Config's fields. A field that is nil is a feature the binary
// doesn't wire: its rail page, menu rows, header item and Settings section aren't shown (hasAlerts and the
// others below are what their Shown asks).
//
// On the desktop these are the process's, once: every tab's shell gets the same alert manager, paper
// engine and market source from the wiring table (cmd/tradecraft-desktop/wiring.go). Each shell takes
// AlertsData.Fired and TradingData.Changed for itself and stops them in Close. A result a panel asked for
// on behalf of a chart is matched by the slot's id (slotByID), which is never used again, and dropped
// when there is none.

// AlertsData is the alerts and their log as /api/alerts has them; the shell types what it reads, and keeps
// what it doesn't know.
type AlertsData interface {
	List(ctx context.Context) ([]json.RawMessage, error)
	Log(ctx context.Context) ([]json.RawMessage, error)
	Add(ctx context.Context, alert json.RawMessage) (json.RawMessage, error)
	Update(ctx context.Context, id string, patch json.RawMessage) (json.RawMessage, error)
	Remove(ctx context.Context, id string) error
	// Fired has fn called for every alert event from now on, on any goroutine, until stop.
	Fired(fn func(event json.RawMessage)) (stop func())
}

// TradingData is the paper account, which the server's engine fills (overview, decision 11).
type TradingData interface {
	Account(ctx context.Context) (paper.Account, error)
	Place(ctx context.Context, o paper.Order) (paper.Account, error)
	Modify(ctx context.Context, id string, o paper.Order) (paper.Account, error)
	Cancel(ctx context.Context, id string) (paper.Account, error)
	Close(ctx context.Context, symbol string, qty float64) (paper.Account, error)
	Reverse(ctx context.Context, symbol string) (paper.Account, error)
	Reset(ctx context.Context, initial float64) (paper.Account, error)
	// Changed has fn called with the account after every change and the executions that made it, on any
	// goroutine, until stop.
	Changed(fn func(paper.Account, []paper.Execution)) (stop func())
}

// SourcesData is Settings › Data's rows: the providers with their keys masked, and the host's pairing.
type SourcesData interface {
	// Rows is the providers' rows, and whether this is the host itself: keys are entered only there.
	Rows(ctx context.Context) (rows []market.SourceRow, host bool, err error)
	Set(ctx context.Context, id string, fields map[string]string) (market.SourceRow, error)
	Test(ctx context.Context, id string) (market.SourceRow, error)
	Remove(ctx context.Context, id string) error
	Login(ctx context.Context, id, paste string) (url string, row market.SourceRow, err error)
	SetContact(ctx context.Context, contact string) error
	Pairing(ctx context.Context) (code string, expires time.Time, browsers []market.PairedBrowser, err error)
	Revoke(ctx context.Context, id string) error
}

// PTQData is the PTQ connector, as /api/ptq has it.
type PTQData interface {
	Status(ctx context.Context) (json.RawMessage, error)
	Overview(ctx context.Context) (json.RawMessage, error)
	Check(ctx context.Context, strategy json.RawMessage) (json.RawMessage, error)
	KillSwitch(ctx context.Context) error
	Disarm(ctx context.Context, id string) error
}

// Files opens and saves the user's files: the desktop through the system's dialog, with a save going to
// the Downloads folder as TradingView Desktop's downloads do (P); the page through a file input and a
// download.
type Files interface {
	// Open is the file the user chose among those with one of exts (".csv"), or an error when none was chosen.
	Open(ctx context.Context, exts []string) (name string, data []byte, err error)
	// Save writes data under name, made unique, and returns where it went, for a toast to name.
	Save(ctx context.Context, name string, data []byte) (where string, err error)
}

// Custom is the custom indicators' files, for the editor.
type Custom interface {
	List(ctx context.Context) ([]string, error)
	Read(ctx context.Context, name string) (string, error)
	// Save's error is the compile error with its line, as /api/custom answers.
	Save(ctx context.Context, name, code string) error
	Delete(ctx context.Context, name string) error
	// Changed has fn called with the name of a file that changed on disk, on any goroutine, until stop.
	Changed(fn func(name string)) (stop func())
}

// Imports takes CSV files: bars as a symbol of their own, and signals as rules.
type Imports interface {
	Bars(ctx context.Context, name string, csv []byte) (symbol string, err error)
	Signal(ctx context.Context, name string, csv []byte) (rules json.RawMessage, err error)
}

// Whether the binary wired each feature.
func (s *Shell) hasAlerts() bool  { return s.cfg.Alerts != nil }
func (s *Shell) hasTrading() bool { return s.cfg.Trading != nil }
func (s *Shell) hasMarket() bool  { return s.cfg.Market != nil }
func (s *Shell) hasSources() bool { return s.cfg.Sources != nil }
func (s *Shell) hasPTQ() bool     { return s.cfg.PTQ != nil }
func (s *Shell) hasFiles() bool   { return s.cfg.Files != nil }
func (s *Shell) hasCustom() bool  { return s.cfg.Custom != nil }
func (s *Shell) hasImports() bool { return s.cfg.Imports != nil }

// openPage opens the page at addr, "/screener/": in a tab of the desktop's window, or at its address in the
// browser. Without Config.OpenPage it does nothing.
func (s *Shell) openPage(addr string) {
	if s.cfg.OpenPage != nil {
		s.cfg.OpenPage(addr)
	}
}
