package server

import (
	"encoding/json"
	"net/http"
)

// Saved layout, watchlists and drawings: one JSON object, patched key by key, and drawings symbol by
// symbol (see state.Store.Patch).
func init() {
	register(func(s *Server) {
		s.api("GET /api/state", func(r *http.Request) (any, error) {
			if s.stateErr != nil {
				return nil, s.stateErr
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
			if err := s.state.Patch("http", patch); err != nil {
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
