package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"tradecraft/internal/alerts"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/httpx"
	"tradecraft/internal/market"
	"tradecraft/internal/providers"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
)

// fineNet is a network on which every provider answers 200.
type fineNet struct{}

func (fineNet) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"c":1}`)), Request: r}, nil
}

// The desktop's Settings › Data reads and writes the server's own keys and pairing in process, as the host
// it is, and tells every tab's shell after a change.
func TestTheDesktopsSourcesAreTheServers(t *testing.T) {
	oldNet, oldOff, oldDir := httpx.Client.Transport, httpx.Offline, store.DataDir
	httpx.Client.Transport, httpx.Offline, store.DataDir = fineNet{}, false, t.TempDir()
	srv := server.New(server.Config{Web: fstest.MapFS{}, Keys: server.OpenKeys()})
	alerts.Default().Stop()
	t.Cleanup(func() {
		srv.State().Close()
		httpx.Client.Transport, httpx.Offline, store.DataDir = oldNet, oldOff, oldDir
		for _, p := range providers.All() {
			providers.KeyChanged(p.ID())
		}
		providers.SetKeys(nil)
	})
	told := 0
	var src shell.SourcesData = deskSources{srv: srv, changed: func() { told++ }}
	ctx := context.Background()
	find := func() market.SourceRow {
		t.Helper()
		rows, host, err := src.Rows(ctx)
		if err != nil || !host {
			t.Fatalf("Rows: host %v, %v", host, err)
		}
		for _, r := range rows {
			if r.ID == "finnhub" {
				return r
			}
		}
		t.Fatal("no row for Finnhub")
		return market.SourceRow{}
	}
	if r := find(); r.State != "not-set" {
		t.Fatalf("Finnhub starts %q", r.State)
	}
	if b, err := src.(shell.SourcesBackend).Backend(ctx); err != nil || b != "file" {
		t.Errorf("the backend is %q, %v", b, err)
	}
	const key = "Jw58rTbNq03ZyXcK7vLmP92HsDfG61aEuQ4oRiMt" // looks like a key and is none
	row, err := src.Set(ctx, "finnhub", map[string]string{"key": key})
	if err != nil || row.State != "works" || row.Fields[0].Masked == "" || strings.Contains(row.Fields[0].Masked, key[4:30]) {
		t.Fatalf("Set answered %+v, %v", row, err)
	}
	if told != 1 {
		t.Errorf("after Set the shells were told %d times", told)
	}
	if row, err = src.Test(ctx, "finnhub"); err != nil || row.State != "works" {
		t.Errorf("Test answered %+v, %v", row, err)
	}
	if _, _, err := src.Login(ctx, "finnhub", ""); err == nil || !strings.Contains(err.Error(), "no daily login") {
		t.Errorf("a login of Finnhub: %v", err)
	}
	if err := src.SetContact(ctx, "me@example.org"); err != nil {
		t.Fatalf("SetContact: %v", err)
	}
	if err := src.Remove(ctx, "finnhub"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if r := find(); r.State != "not-set" {
		t.Errorf("after Remove Finnhub is %q", r.State)
	}
	if told < 3 {
		t.Errorf("the shells were told %d times of three changes", told)
	}
	code, until, browsers, err := src.Pairing(ctx)
	if err != nil || len(code) != 9 || until.IsZero() || len(browsers) != 0 {
		t.Errorf("Pairing: %q until %v, %v, %v", code, until, browsers, err)
	}
	if err := src.Revoke(ctx, "nobody"); err == nil {
		t.Error("revoking a browser that isn't paired is no error")
	}
	// A desktop without a server wires no sources: the shell then lists no Data section.
	var c shell.Config
	for _, w := range wirings {
		w(&c, &desktop{}, nil)
	}
	if c.Sources != nil {
		t.Error("a desktop without a server has sources")
	}
}
