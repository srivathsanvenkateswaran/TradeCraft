package server

import (
	"errors"
	"net/http"
	"strings"

	"tradecraft/internal/customjs"
	"tradecraft/internal/imports"
)

// POST /api/import/signal?name=<file name>: a CSV of time and position (+1 long, 0 flat, -1 short)
// becomes the custom indicator custom/signal-<name>.js, loaded like any other (roll back on failure),
// and the reply carries the strategy tester rules that trade it. The file is a program that the host's page
// runs, so like every custom indicator it is written for the host only.
func init() {
	register(func(s *Server) {
		s.api("POST /api/import/signal", func(r *http.Request) (any, error) {
			if err := hostOnly(r, "import a signal file, which becomes a custom indicator"); err != nil {
				return nil, err
			}
			f, err := s.customFolderOrErr()
			if err != nil {
				return nil, err
			}
			// Object.fromEntries(url.searchParams): the last ?name= wins.
			rawName := ""
			if v := r.URL.Query()["name"]; len(v) > 0 {
				rawName = v[len(v)-1]
			}
			name, err := imports.CleanName(rawName)
			if err != nil {
				return nil, err
			}
			done, err := oneImport()
			if err != nil {
				return nil, err
			}
			defer done()
			text, err := ReadText(r, 100e6)
			if err != nil {
				return nil, err
			}
			sig, err := imports.ParseSignals(text)
			if err != nil {
				return nil, err
			}
			source, err := imports.SignalIndicatorSource(name, sig)
			if err != nil {
				return nil, err
			}
			file := "signal-" + strings.ToLower(name) + ".js"
			if err := f.Save(file, source); err != nil {
				var le *customjs.LoadError
				if errors.As(err, &le) {
					return nil, Errorf(400, "%s", le.Msg)
				}
				return nil, err
			}
			s.customChanged()
			id := customjs.IDFor(file)
			return struct {
				OK       bool             `json:"ok"`
				Name     string           `json:"name"`
				ID       string           `json:"id"`
				File     string           `json:"file"`
				Rows     int              `json:"rows"`
				Changes  int              `json:"changes"`
				From     int64            `json:"from"`
				To       int64            `json:"to"`
				Strategy imports.Strategy `json:"strategy"`
			}{true, name, id, file, sig.Rows, len(sig.Changes), sig.From, sig.To, imports.SignalStrategy(id)}, nil
		})
	})
}
