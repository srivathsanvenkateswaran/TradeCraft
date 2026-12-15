package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"tradecraft/internal/state"
)

// Saved layouts, watchlists and drawings: one JSON object, patched key by key, drawings symbol by symbol
// and layouts id by id (see state.Store.Patch).
//
//	GET       /api/state                  the whole object
//	GET       /api/state?keys=a,b         only these top-level keys, without those it doesn't have
//	GET       /api/state?keys=layouts&ids=A,B
//	                                      the same, with only these layouts under "layouts". An id
//	                                      with a comma goes in an id= of its own
//	GET       /api/state/drawings         { rev, drawings }: the drawings and their revision
//	PATCH/PUT /api/state                  sets top-level keys. The header x-tc-client has the page's id
//	PATCH/PUT /api/state?drawingsRev=rev  the same, if the drawings still have that revision. 409 if not
//
// A page sends a symbol's whole list of drawings. So it reads the drawings with their revision, merges
// its changes into them and sends the revision back: the patch is taken only if the drawings are still
// those (see state.Store.PatchIf). Without the parameter nothing is asked.
//
// Once the state has layouts, its top-level "layout", "panes" and "active" are a mirror of the open one,
// which the store derives. Today's browser version still sends them, and names the layout it loaded in the
// header X-TradeCraft-Layout: they go into that layout (see state.Store.PatchFrom). Without the header, or
// with a layout that is gone, such a patch is refused with 409 and { error, staleLayout: true }.
//
// Every change, whoever made it, is a "state" event on /api/events: { origin, keys }, with
// ids: { layouts: [...] } when layouts changed. A refused patch changes nothing and is none.
func init() {
	register(func(s *Server) {
		s.api("GET /api/state", func(r *http.Request) (any, error) {
			if s.stateErr != nil {
				return nil, s.stateErr
			}
			if lists, ok := r.URL.Query()["keys"]; ok {
				return Raw{Body: s.state.PickLayouts(keyNames(lists), layoutIDs(r.URL.Query()))}, nil
			}
			return Raw{Body: s.state.Raw()}, nil
		})
		s.api("GET /api/state/drawings", func(r *http.Request) (any, error) {
			if s.stateErr != nil {
				return nil, s.stateErr
			}
			rev, drawings := s.state.Drawings()
			return map[string]any{"rev": rev, "drawings": drawings}, nil
		})
		patch := func(r *http.Request) (any, error) {
			if s.stateErr != nil {
				return nil, s.stateErr
			}
			var patch map[string]json.RawMessage
			if err := ReadBody(r, 20e6, &patch); err != nil {
				return nil, err
			}
			err := s.state.PatchFromIf(s.originOf(r), layoutOf(r), patch, r.URL.Query().Get("drawingsRev"))
			if errors.Is(err, state.ErrDrawingsChanged) {
				return nil, Errorf(http.StatusConflict, "the drawings changed since this page read them")
			}
			if errors.Is(err, state.ErrStaleLayout) {
				b, _ := json.Marshal(map[string]any{"error": err.Error(), "staleLayout": true})
				return Raw{Status: http.StatusConflict, Body: b}, nil
			}
			if err != nil {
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

// layoutIDs is the ids of a request for some of the layouts: those of ids=, a list, and of each id=. nil
// when it has neither, which asks for all.
func layoutIDs(q url.Values) (ids []string) {
	if !q.Has("ids") && !q.Has("id") {
		return nil
	}
	return append(append([]string{}, keyNames(q["ids"])...), q["id"]...)
}

// layoutOf is the id of the layout that the sender of a PATCH loaded, from its X-TradeCraft-Layout header,
// where it is escaped as in a URL: a header holds no more than ASCII.
func layoutOf(r *http.Request) string {
	h := r.Header.Get("X-TradeCraft-Layout")
	if id, err := url.PathUnescape(h); err == nil {
		return id
	}
	return h
}

var clientIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// originOf is the state.Change.Origin of a request. A page that gives its id can tell its own changes from
// the others in the event stream. The id counts only for the browser that has the id's event stream open:
// another that names it would make that page skip a change it didn't make.
func (s *Server) originOf(r *http.Request) string {
	id := r.Header.Get("x-tc-client")
	if !clientIDRe.MatchString(id) {
		return "http"
	}
	if gen, owner := s.events.currentOf(id); gen != 0 && owner != s.ownerOf(r) {
		return "http"
	}
	return "http:" + id
}

// stateChanged is the server's subscription to the state. The store calls it in the order of the changes
// and after each one, so a page that asks for an event's keys gets that change or a later one.
func (s *Server) stateChanged(c state.Change) {
	type event struct {
		Origin string              `json:"origin"`
		Keys   []string            `json:"keys"`
		IDs    map[string][]string `json:"ids,omitempty"` // of the layouts that changed
	}
	// The id of the page that made the change goes to that page's stream only: the others hear "http".
	if id, ok := strings.CutPrefix(c.Origin, "http:"); ok {
		s.events.broadcast("state", event{"http", c.Keys, c.IDs}, s.events.stream(id), event{c.Origin, c.Keys, c.IDs})
		return
	}
	s.events.Broadcast("state", event{c.Origin, c.Keys, c.IDs})
}
