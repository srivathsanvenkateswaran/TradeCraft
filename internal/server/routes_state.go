package server

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"tradecraft/internal/state"
)

// Saved layout, watchlists and drawings: one JSON object, patched key by key, and drawings symbol by
// symbol (see state.Store.Patch).
//
//	GET       /api/state            the whole object
//	GET       /api/state?keys=a,b   only these top-level keys, without those it doesn't have
//	PATCH/PUT /api/state            sets top-level keys. The header x-tc-client has the page's id
//
// Every change, whoever made it, is a "state" event on /api/events: { origin, keys }.
func init() {
	register(func(s *Server) {
		s.api("GET /api/state", func(r *http.Request) (any, error) {
			if s.stateErr != nil {
				return nil, s.stateErr
			}
			if lists, ok := r.URL.Query()["keys"]; ok {
				return Raw{Body: s.state.Pick(keyNames(lists))}, nil
			}
			return Raw{Body: s.state.Raw()}, nil
		})
		patch := func(r *http.Request) (any, error) {
			if s.stateErr != nil {
				return nil, s.stateErr
			}
			var patch map[string]json.RawMessage
			if err := ReadBody(r, 20e6, &patch); err != nil {
				return nil, err
			}
			if err := s.state.Patch(originOf(r), patch); err != nil {
				return nil, err
			}
			return map[string]bool{"ok": true}, nil
		}
		s.api("PUT /api/state", patch)
		// The browser UI uses PATCH. A TradeCraft from before drawings were merged by symbol has only PUT,
		// which would replace all of them by the few that a page of this version sends.
		s.api("PATCH /api/state", patch)
		// A second start of the desktop app finds the data folder's lock held and sends this.
		s.api("POST /api/raise", func(r *http.Request) (any, error) {
			if s.cfg.Raise == nil || !s.cfg.Raise() {
				return nil, Errorf(http.StatusConflict, "TradeCraft is running without a window")
			}
			return map[string]bool{"ok": true}, nil
		})
	})
}

// keyNames is the names in comma-separated lists.
func keyNames(lists []string) (keys []string) {
	for _, list := range lists {
		for k := range strings.SplitSeq(list, ",") {
			if k != "" {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

var clientIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// originOf is the state.Change.Origin of a request. A page that gives its id can tell its own changes from
// the others in the event stream.
func originOf(r *http.Request) string {
	if id := r.Header.Get("x-tc-client"); clientIDRe.MatchString(id) {
		return "http:" + id
	}
	return "http"
}

// stateChanged is the server's subscription to the state. The store calls it in the order of the changes
// and after each one, so a page that asks for an event's keys gets that change or a later one.
func (s *Server) stateChanged(c state.Change) {
	s.events.Broadcast("state", struct {
		Origin string   `json:"origin"`
		Keys   []string `json:"keys"`
	}{c.Origin, c.Keys})
}
