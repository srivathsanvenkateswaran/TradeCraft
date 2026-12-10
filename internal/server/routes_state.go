package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"tradecraft/internal/state"
)

// Saved layout, watchlists and drawings: one JSON object, patched key by key, and drawings symbol by
// symbol (see state.Store.Patch). A browser tab sends a symbol's whole list, so it first reads the
// drawings with their revision, merges its changes into them and sends the revision back as
// ?drawingsRev=: the patch is taken only if the drawings are still those, and answered with 409 if not
// (see state.Store.PatchIf). Without the parameter nothing is asked.
func init() {
	register(func(s *Server) {
		s.api("GET /api/state", func(r *http.Request) (any, error) {
			if s.stateErr != nil {
				return nil, s.stateErr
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
			err := s.state.PatchIf("http", patch, r.URL.Query().Get("drawingsRev"))
			if errors.Is(err, state.ErrDrawingsChanged) {
				return nil, Errorf(http.StatusConflict, "the drawings changed since this page read them")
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
