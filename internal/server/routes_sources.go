package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"tradecraft/internal/providers"
)

// The user's data keys (sources.go):
//
//	GET    /api/sources              { backend, host, rows }: every provider that takes a key, keys masked
//	PUT    /api/sources/{id}         { fields }: store a key, try it, answer its row
//	POST   /api/sources/{id}/test    try it again
//	DELETE /api/sources/{id}         delete what it fetched, and the key
//	POST   /api/sources/{id}/login   a daily login
//	PUT    /api/sources/sec/contact  { contact }: who the SEC is told is asking
//
// A key is accepted from the host itself only, also when the browser is paired: it would cross the network as
// plain text. No answer has a key in it. Like every write these need the x-qt header and this server's own
// Origin (Server.allowed), which a page of another site can't send.
func init() {
	register(func(s *Server) {
		s.api("GET /api/sources", func(r *http.Request) (any, error) {
			return struct {
				Backend string      `json:"backend"`
				Host    bool        `json:"host"` // whether this page may enter keys
				Rows    []SourceRow `json:"rows"`
			}{s.sources.Backend(), fromHost(r), s.sources.Rows()}, nil
		})
		s.api("PUT /api/sources/{id}", func(r *http.Request) (any, error) {
			if err := hostOnly(r, "enter keys"); err != nil {
				return nil, err
			}
			var body struct {
				Fields map[string]string `json:"fields"`
			}
			if err := readSecret(r, &body); err != nil {
				return nil, err
			}
			return s.sources.Set(r.Context(), r.PathValue("id"), body.Fields)
		})
		s.api("POST /api/sources/{id}/test", func(r *http.Request) (any, error) {
			return s.sources.Test(r.Context(), r.PathValue("id"), fromHost(r))
		})
		s.api("DELETE /api/sources/{id}", func(r *http.Request) (any, error) {
			if err := hostOnly(r, "remove keys"); err != nil {
				return nil, err
			}
			return s.sources.Remove(r.PathValue("id"))
		})
		s.api("POST /api/sources/{id}/login", func(r *http.Request) (any, error) {
			if err := hostOnly(r, "log in with your keys"); err != nil {
				return nil, err
			}
			var body struct{ Paste, TOTP string }
			if err := readSecret(r, &body); err != nil {
				return nil, err
			}
			return s.login(r.Context(), r.PathValue("id"), body.Paste, body.TOTP)
		})
		s.api("PUT /api/sources/sec/contact", func(r *http.Request) (any, error) {
			if err := hostOnly(r, "enter keys and contacts"); err != nil {
				return nil, err
			}
			var body struct{ Contact string }
			if err := readSecret(r, &body); err != nil {
				return nil, err
			}
			if body.Contact == "" {
				return s.sources.Remove("sec")
			}
			return s.sources.Set(r.Context(), "sec", map[string]string{"contact": body.Contact})
		})
	})
}

// readSecret is ReadBody for a body with a key in it: its errors say nothing of the body.
func readSecret(r *http.Request, out any) error {
	var any map[string]json.RawMessage
	if err := ReadBody(r, 64<<10, &any); err != nil {
		return err
	}
	b, _ := json.Marshal(any)
	if json.Unmarshal(b, out) != nil {
		return Errorf(400, "The request body isn't what this route takes")
	}
	return nil
}

// loginReply is the answer to a daily login: where to log in, or the row once it is done.
type loginReply struct {
	URL string `json:"url,omitempty"`
	// Listening is whether the browser's way back reaches this machine's listener; else the user pastes the
	// address it was sent to.
	Listening bool       `json:"listening"`
	Row       *SourceRow `json:"row,omitempty"`
}

// Sources is the user's keys beside the providers that take them, for the host's own app: the desktop's
// Settings › Data reads and changes them in process, as the host it is.
func (s *Server) Sources() *Sources { return s.sources }

// SourceLogin is POST /api/sources/{id}/login for the host's own app. With no answer it starts a login in
// the browser and returns the provider's address to open; with the address the browser ended on, or the
// day's code, it finishes the login and returns the row.
func (s *Server) SourceLogin(ctx context.Context, id, answer string) (url string, row SourceRow, err error) {
	reply, err := s.login(ctx, id, answer, answer)
	if err != nil {
		return "", SourceRow{}, err
	}
	r := reply.(loginReply)
	if r.Row != nil {
		row = *r.Row
	}
	return r.URL, row, nil
}

func (s *Server) login(ctx context.Context, id, paste, totp string) (any, error) {
	p, err := s.sources.find(id)
	if err != nil {
		return nil, err
	}
	l, ok := providers.LoginOf(p)
	answer := paste
	if l.Kind == "code" {
		answer = totp
	}
	switch {
	case !ok:
		return nil, Errorf(400, "%s has no daily login", providers.Declared(p).Name)
	case answer != "":
		row, err := s.sources.Login(ctx, id, answer)
		if err != nil {
			return nil, err
		}
		s.oauth.close()
		return loginReply{Row: &row}, nil
	case l.Kind == "code":
		return nil, Errorf(400, "Type today's code from your authenticator app")
	}
	address, listening, err := s.startUpstoxLogin()
	if err != nil {
		return nil, err
	}
	return loginReply{URL: address, Listening: listening}, nil
}

// Login finishes a provider's daily login with what it gave the user: the address the browser was sent to, or
// the day's code. It answers the row, which says until when the login holds.
func (s *Sources) Login(ctx context.Context, id, answer string) (SourceRow, error) {
	p, err := s.find(id)
	if err != nil {
		return SourceRow{}, err
	}
	login := map[string]func(context.Context, string) (time.Time, error){
		"upstox":   providers.UpstoxExchange,
		"angelone": providers.AngelOneLogin,
	}[id]
	if login == nil {
		return SourceRow{}, Errorf(400, "%s has no daily login", providers.Declared(p).Name)
	}
	s.changing.Lock()
	_, err = login(ctx, answer)
	s.changing.Unlock()
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return SourceRow{}, err
		}
		return SourceRow{}, Errorf(400, "%s", providers.RedactText(err.Error()))
	}
	return s.row(p), nil
}
