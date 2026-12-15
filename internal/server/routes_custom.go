package server

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"tradecraft/internal/customjs"
	"tradecraft/internal/jsonx"
)

// Custom indicators: the user's JavaScript files in custom/ (cfg.CustomDir), run by internal/customjs.
// Every file is loaded when the server starts, as server.js does, so alerts, scan and the backtest API
// can use them; a file that doesn't load is listed with its error.
//
//	GET    /api/custom         [{ file, id, mtime, error }]
//	POST   /api/custom         { name, code }: save custom/<slug of name>.js, load it, roll back on failure
//	DELETE /api/custom/{file}  remove the file and its indicator
func init() {
	register(func(s *Server) {
		s.customFolder() // load every file now

		s.api("GET /api/custom", func(r *http.Request) (any, error) {
			f, err := s.customFolderOrErr()
			if err != nil {
				return nil, err
			}
			return f.List()
		})

		s.api("POST /api/custom", func(r *http.Request) (any, error) {
			if err := hostOnly(r, "change custom indicators"); err != nil {
				return nil, err
			}
			f, err := s.customFolderOrErr()
			if err != nil {
				return nil, err
			}
			var body map[string]any
			if err := ReadBody(r, 2e6, &body); err != nil {
				return nil, err
			}
			code := ""
			if c, ok := body["code"]; ok && jsTruthy(c) {
				code = jsString(c)
			}
			// Agents often write CommonJS; it means the same thing, so take it.
			if !exportDefaultRe.MatchString(code) {
				if loc := moduleExportsRe.FindStringIndex(code); loc != nil {
					code = code[:loc[0]] + "export default" + code[loc[1]:]
				}
			}
			if !exportDefaultRe.MatchString(code) {
				if pineRe.MatchString(code) {
					return nil, Errorf(400, "%s", pineMsg)
				}
				return nil, Errorf(400, "%s", noExportMsg)
			}
			name := "undefined" // String(undefined), as server.js names a save without a name
			if n, ok := body["name"]; ok {
				name = jsString(n)
			}
			file := slug(name) + ".js"
			if err := f.Save(file, code); err != nil {
				var le *customjs.LoadError
				if errors.As(err, &le) {
					b, _ := jsonx.Marshal(struct {
						Error string `json:"error"`
						File  string `json:"file"`
					}{le.Msg, file})
					return Raw{Status: 400, Body: b}, nil
				}
				return nil, err
			}
			s.customChanged()
			return struct {
				OK   bool   `json:"ok"`
				File string `json:"file"`
				ID   string `json:"id"`
			}{true, file, customjs.IDFor(file)}, nil
		})

		// The Node app only removes the file; here its indicator is unregistered too, so it stops
		// computing (and listing in /api/indicators) at once.
		s.api("DELETE /api/custom/{file...}", func(r *http.Request) (any, error) {
			if err := hostOnly(r, "change custom indicators"); err != nil {
				return nil, err
			}
			f, err := s.customFolderOrErr()
			if err != nil {
				return nil, err
			}
			if err := f.Remove(r.PathValue("file")); err != nil {
				return nil, err
			}
			s.customChanged()
			return map[string]bool{"ok": true}, nil
		})
	})
}

var (
	foldersMu sync.Mutex
	folders   = map[*Server]*customjs.Folder{}
)

// customFolder is this server's custom indicator folder. The first call loads every file in it.
func (s *Server) customFolder() *customjs.Folder {
	foldersMu.Lock()
	defer foldersMu.Unlock()
	if f, ok := folders[s]; ok {
		return f
	}
	f := customjs.NewFolder(s.cfg.CustomDir)
	folders[s] = f
	if s.cfg.CustomDir != "" {
		f.LoadAll()
	}
	return f
}

// customChanged tells the open pages and Config.CustomChanged that a custom indicator was saved or deleted.
func (s *Server) customChanged() {
	s.events.Broadcast("indicators", struct{}{})
	if s.cfg.CustomChanged != nil {
		s.cfg.CustomChanged()
	}
}

func (s *Server) customFolderOrErr() (*customjs.Folder, error) {
	if s.cfg.CustomDir == "" {
		return nil, Errorf(500, "No custom indicator folder is set up")
	}
	return s.customFolder(), nil
}

const (
	pineMsg     = "This is Pine Script. Quant Terminal indicators are JavaScript, so it can't run as is. Ask your Claude or Codex: \"turn this Pine Script into a Quant Terminal custom indicator\" and paste the code it writes here, or let it save the file for you."
	noExportMsg = "The file must `export default { name, calc(bars, params, ta) { ... } }`. Start from the template (New indicator), or ask your Claude or Codex to write it in the format in docs/custom-indicators.md."
)

// jsWS is the JavaScript \s class (Go's \s is ASCII only).
const jsWS = `[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`

var (
	exportDefaultRe = regexp.MustCompile(`export` + jsWS + `+default`)
	moduleExportsRe = regexp.MustCompile(`module\.exports` + jsWS + `*=`)
	// /\/\/\s*@version|^\s*(indicator|study|strategy)\s*\(/m: in JS a multiline ^ also follows \r, U+2028
	// and U+2029.
	pineRe = regexp.MustCompile(`(?m)//` + jsWS + `*@version|(?:^|[\r\x{2028}\x{2029}])` + jsWS + `*(?:indicator|study|strategy)` + jsWS + `*\(`)
	slugRe = regexp.MustCompile(`[^a-z0-9]+`)
)

// slug is server.js's file name for a saved indicator: lower case, runs of anything but a-z0-9 as one
// "-", no "-" at either end, at most 60 characters, "indicator" if nothing is left.
func slug(s string) string {
	s = slugRe.ReplaceAllString(strings.ToLower(s), "-")
	s = strings.TrimPrefix(s, "-")
	s = strings.TrimSuffix(s, "-")
	if len(s) > 60 { // only a-z, 0-9 and - are left, so bytes are characters
		s = s[:60]
	}
	if s == "" {
		return "indicator"
	}
	return s
}

// jsString is String(v) for a value decoded from JSON.
func jsString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return string(jsonx.Num(x))
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if e != nil {
				parts[i] = jsString(e)
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}

// jsTruthy is JS truthiness for a value decoded from JSON.
func jsTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return x != ""
	case bool:
		return x
	case float64:
		return x != 0
	}
	return true
}
