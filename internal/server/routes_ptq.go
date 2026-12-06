package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"unicode/utf8"

	"tradecraft/internal/ptq"
)

// PTQ connector (internal/ptq): reads and fail-safe controls only. There is no route here
// that arms a strategy or places an order; that stays inside PTQ (`ptq arm-strategy`).
// POST /api/ptq/check waits for the indicator engine and still goes to the legacy server.
func init() {
	register(func(s *Server) {
		// Like the Node app, the reads answer any method.
		s.api("/api/ptq/status", func(r *http.Request) (any, error) {
			return ptq.Status(r.Context()), nil
		})
		s.api("/api/ptq/overview", func(r *http.Request) (any, error) {
			return ptq.Overview(r.Context()), nil
		})
		s.api("POST /api/ptq/kill-switch", func(r *http.Request) (any, error) {
			return ptqReply(ptq.EngageKillSwitch(r.Context()))
		})
		s.api("POST /api/ptq/arms/{id}/disarm", func(r *http.Request) (any, error) {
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
