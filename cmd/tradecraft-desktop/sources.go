package main

import (
	"context"
	"time"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/market"
	"tradecraft/internal/server"
)

// deskSources is Settings › Data's data for the desktop's shells: the server's own keys and pairing, in
// process. The desktop app is the host itself, so its shells may enter keys; nothing of a key leaves the
// process but to its own provider. The keys and the pairing are the process's and every tab has its own
// section, so changed tells every shell after a change made in one of them.
type deskSources struct {
	srv     *server.Server
	changed func()
}

var (
	_ shell.SourcesData    = deskSources{}
	_ shell.SourcesBackend = deskSources{}
	_ shell.SourcesLocal   = deskSources{}
)

// LocalOnly is whether the app's server answers this machine only, which it does (run.go's host).
func (deskSources) LocalOnly() bool { return host == "127.0.0.1" }

func (s deskSources) told() {
	if s.changed != nil {
		s.changed()
	}
}

func (s deskSources) Rows(context.Context) ([]market.SourceRow, bool, error) {
	return s.srv.Sources().Rows(), true, nil
}

// Backend is where the keys are kept.
func (s deskSources) Backend(context.Context) (string, error) { return s.srv.Sources().Backend(), nil }

func (s deskSources) Set(ctx context.Context, id string, fields map[string]string) (market.SourceRow, error) {
	row, err := s.srv.Sources().Set(ctx, id, fields)
	if err == nil {
		s.told()
	}
	return row, err
}

func (s deskSources) Test(ctx context.Context, id string) (market.SourceRow, error) {
	return s.srv.Sources().Test(ctx, id, true)
}

func (s deskSources) Remove(_ context.Context, id string) error {
	_, err := s.srv.Sources().Remove(id)
	s.told() // also after an error: the key may be gone and some of what it fetched not
	return err
}

func (s deskSources) Login(ctx context.Context, id, paste string) (string, market.SourceRow, error) {
	url, row, err := s.srv.SourceLogin(ctx, id, paste)
	if err == nil && row.ID != "" {
		s.told()
	}
	return url, row, err
}

func (s deskSources) SetContact(ctx context.Context, contact string) error {
	var err error
	if contact == "" {
		_, err = s.srv.Sources().Remove("sec")
	} else {
		_, err = s.srv.Sources().Set(ctx, "sec", map[string]string{"contact": contact})
	}
	if err == nil {
		s.told()
	}
	return err
}

func (s deskSources) Pairing(context.Context) (string, time.Time, []market.PairedBrowser, error) {
	p := s.srv.Pairing()
	code, until := p.Code()
	list := p.Browsers()
	browsers := make([]market.PairedBrowser, len(list))
	for i, b := range list {
		browsers[i] = market.PairedBrowser{ID: b.ID, Name: b.Name, LastSeen: b.LastSeen}
	}
	return code, until, browsers, nil
}

func (s deskSources) Revoke(_ context.Context, id string) error {
	n, err := s.srv.Pairing().Revoke(id)
	switch {
	case err != nil:
		return server.Errorf(500, "Revoked, but couldn't save it: %v", err)
	case n == 0:
		return server.Errorf(404, "No paired browser has the id %s", id)
	}
	s.told()
	return nil
}

// sourcesChanged tells every tab's shell that a key, a login or the pairing changed. It may be called on
// any goroutine.
func (d *desktop) sourcesChanged() {
	d.mu.Lock()
	shells := d.shellsLocked()
	d.mu.Unlock()
	for _, sh := range shells {
		sh.SourcesChanged()
	}
}
