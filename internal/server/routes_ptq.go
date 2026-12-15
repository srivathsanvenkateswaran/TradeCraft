package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"unicode/utf8"

	"tradecraft/internal/jsonx"
	"tradecraft/internal/ptq"
)

// PTQ connector (internal/ptq): reads, the strategy check and fail-safe controls only. There
// is no route here that arms a strategy or places an order; that stays inside PTQ
// (`ptq arm-strategy`). The check only creates a research strategy in PTQ and backtests it. The check can
// cost credits and the controls stop live trading, so those three are the host's only.
func init() {
	register(func(s *Server) {
		// Like the Node app, the reads answer any method.
		s.api("/api/ptq/status", func(r *http.Request) (any, error) {
			return ptq.Status(r.Context()), nil
		})
		s.api("/api/ptq/overview", func(r *http.Request) (any, error) {
			return ptq.Overview(r.Context()), nil
		})
		s.api("POST /api/ptq/check", func(r *http.Request) (any, error) {
			if err := hostOnly(r, "run a check in PTQ"); err != nil {
				return nil, err
			}
			var body map[string]any
			err := ReadBody(r, 2e6, &body)
			if err == nil {
				var reply ptq.CheckReply
				if reply, err = ptq.Check(r.Context(), body); err == nil {
					return reply, nil
				}
			}
			return ptqCheckError(err)
		})
		s.api("POST /api/ptq/kill-switch", func(r *http.Request) (any, error) {
			if err := hostOnly(r, "use PTQ's kill switch"); err != nil {
				return nil, err
			}
			return ptqReply(ptq.EngageKillSwitch(r.Context()))
		})
		s.api("POST /api/ptq/arms/{id}/disarm", func(r *http.Request) (any, error) {
			if err := hostOnly(r, "disarm a PTQ strategy"); err != nil {
				return nil, err
			}
			// The Node app matches the decoded path, then decodes the id once more.
			if !utf8.ValidString(r.URL.Path) {
				return Raw{Status: 400, ContentType: "text/plain; charset=utf-8", Body: []byte("Bad URL")}, nil
			}
			m := ptqDisarmPath.FindStringSubmatch(r.URL.Path)
			if m == nil {
				return nil, Errorf(404, "Unknown endpoint")
			}
			id, err := url.PathUnescape(m[1])
			if err != nil || !utf8.ValidString(id) {
				return nil, Errorf(500, "URI malformed")
			}
			return ptqReply(ptq.Disarm(r.Context(), id))
		})
	})
}

var ptqDisarmPath = regexp.MustCompile(`^/api/ptq/arms/([^/]+)/disarm$`)

// ptqCheckError is server.js's reply for a failed check: { error, code, problems, notes } with
// the error's status, or 502 when it has none (body errors keep their 400 or 413).
func ptqCheckError(err error) (any, error) {
	reply := struct {
		Error    string   `json:"error"`
		Code     string   `json:"code,omitempty"`
		Problems []string `json:"problems"`
		Notes    []string `json:"notes"`
	}{Error: err.Error(), Problems: []string{}, Notes: []string{}}
	status := 502
	var pe *ptq.Error
	var he *HTTPError
	switch {
	case errors.As(err, &pe):
		status, reply.Code = pe.Status, pe.Code
		if pe.Problems != nil {
			reply.Problems = pe.Problems
		}
		if pe.Notes != nil {
			reply.Notes = pe.Notes
		}
	case errors.As(err, &he):
		status = he.Status
	}
	if status == 0 {
		status = 502
	}
	b, err := jsonx.Marshal(reply)
	if err != nil {
		return nil, err
	}
	return Raw{Status: status, Body: b}, nil
}

// ptqReply sends PTQ's answer on, or its error with the status it carries. A reply that is
// a JSON string goes out as plain text, as the Node app's send() does with strings.
func ptqReply(raw json.RawMessage, err error) (any, error) {
	var pe *ptq.Error
	if errors.As(err, &pe) {
		status := pe.Status
		if status < 400 || status > 599 {
			status = 500
		}
		return nil, Errorf(status, "%s", pe.Msg)
	}
	if err != nil {
		return nil, err
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return Raw{ContentType: "text/plain; charset=utf-8", Body: []byte(text)}, nil
	}
	return raw, nil
}
