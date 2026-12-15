package server

import (
	"context"
	"errors"
	"html"
	"log"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/providers"
)

// Upstox sends the browser back to a fixed address with a one-time code (providers.UpstoxRedirect). This is
// what answers there, on this machine's loopback only, and only while a login waits: it closes once the login
// is done, after oauthWait without one, and with the server. On another machine the address reaches nothing
// and the user pastes it instead.

var (
	// oauthAddr is the redirect's host and port. Tests take a free port.
	oauthAddr = "127.0.0.1:3790"
	// oauthWait is how long the listener waits for a login.
	oauthWait = 10 * time.Minute
)

// oauthListener is the listener, while there is one.
type oauthListener struct {
	mu   sync.Mutex
	hs   *http.Server
	ln   net.Listener
	over bool // stop has run: the server is stopping
}

// address is where it listens, "" when it doesn't.
func (o *oauthListener) address() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.ln == nil {
		return ""
	}
	return o.ln.Addr().String()
}

// open starts listening for a login's answer, in place of the one before. done is told of each address that
// the browser is sent to, and answers whether the login is over.
func (o *oauthListener) open(done func(ctx context.Context, address string) error) error {
	o.close()
	ln, err := net.Listen("tcp", oauthAddr)
	if err != nil {
		return err
	}
	redirect, _ := url.Parse(providers.UpstoxRedirect)
	here := ln.Addr().String()
	hs := &http.Server{ReadHeaderTimeout: 10 * time.Second, MaxHeaderBytes: 16 << 10}
	hs.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer") // the address has the code
		if r.Method != http.MethodGet || r.Host != here || r.URL.Path != redirect.Path {
			sendText(w, 404, "Not found")
			return
		}
		if err := done(r.Context(), providers.UpstoxRedirect+"?"+r.URL.RawQuery); err != nil {
			oauthPage(w, 400, "The login didn't work", providers.RedactText(err.Error()))
			return
		}
		oauthPage(w, 200, "Logged in to Upstox", "You can close this page and go back to TradeCraft.")
		go o.closeThis(hs, true)
	})
	o.mu.Lock()
	if o.over {
		o.mu.Unlock()
		ln.Close()
		return http.ErrServerClosed
	}
	o.hs, o.ln = hs, ln
	o.mu.Unlock()
	go func() {
		if err := hs.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Printf("the listener for Upstox's login stopped: %v", err)
		}
	}()
	time.AfterFunc(oauthWait, func() { o.closeThis(hs, false) })
	return nil
}

// closeThis ends hs, if it is still the one that listens. gently lets the answer under way finish.
func (o *oauthListener) closeThis(hs *http.Server, gently bool) {
	if gently {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		hs.Shutdown(ctx)
	}
	hs.Close()
	o.mu.Lock()
	if o.hs == hs {
		o.hs, o.ln = nil, nil
	}
	o.mu.Unlock()
}

// close ends the listener, when there is one.
func (o *oauthListener) close() {
	o.mu.Lock()
	hs := o.hs
	o.mu.Unlock()
	if hs != nil {
		o.closeThis(hs, false)
	}
}

// stop is close for good: a login that asks for the listener later gets none.
func (o *oauthListener) stop() {
	o.mu.Lock()
	o.over = true
	o.mu.Unlock()
	o.close()
}

func oauthPage(w http.ResponseWriter, status int, title, text string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	w.WriteHeader(status)
	w.Write([]byte(`<!doctype html><meta charset="utf-8"><title>` + html.EscapeString(title) +
		`</title><body style="font:16px system-ui,sans-serif;margin:15vh auto;max-width:32em;text-align:center"><h1 style="font-size:22px">` +
		html.EscapeString(title) + `</h1><p>` + html.EscapeString(text) + `</p>`))
}

// startUpstoxLogin is Upstox's login page, with the listener open when its port is free.
func (s *Server) startUpstoxLogin() (address string, listening bool, err error) {
	address, err = providers.UpstoxLoginURL()
	if err != nil || httpx.Offline {
		return address, false, err
	}
	err = s.oauth.open(func(ctx context.Context, pasted string) error {
		// The login goes on when the browser's page is closed meanwhile: the code works once.
		_, err := s.sources.Login(context.WithoutCancel(ctx), "upstox", pasted)
		if err == nil {
			s.events.Broadcast("sources", struct{}{})
		}
		return err
	})
	if err != nil {
		log.Printf("nothing can listen on %s for Upstox's login, so its address has to be pasted: %v", oauthAddr, err)
		return address, false, nil
	}
	return address, true, nil
}
