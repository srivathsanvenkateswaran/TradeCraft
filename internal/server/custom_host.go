package server

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"tradecraft/internal/customjs"
)

// The custom indicator routes' work for the process the server runs in, which is the host: the desktop
// app's indicator editor. Each is what its route does after hostOnly, and tells the pages and
// Config.CustomChanged as the route does.

// customCode is a save's code as it is written: CommonJS's module.exports as export default, which means the
// same; and the route's refusal of what has neither, with Pine Script named.
func customCode(code string) (string, error) {
	// Agents often write CommonJS; it means the same thing, so take it.
	if !exportDefaultRe.MatchString(code) {
		if loc := moduleExportsRe.FindStringIndex(code); loc != nil {
			code = code[:loc[0]] + "export default" + code[loc[1]:]
		}
	}
	if !exportDefaultRe.MatchString(code) {
		if pineRe.MatchString(code) {
			return "", Errorf(400, "%s", pineMsg)
		}
		return "", Errorf(400, "%s", noExportMsg)
	}
	return code, nil
}

// CustomDir is the custom indicators' folder, "" for a server without one.
func (s *Server) CustomDir() string { return s.cfg.CustomDir }

// CustomList is GET /api/custom.
func (s *Server) CustomList() ([]customjs.Entry, error) {
	f, err := s.customFolderOrErr()
	if err != nil {
		return nil, err
	}
	return f.List()
}

// CustomRead is the text of a file of the folder, as GET /custom/<file> serves it.
func (s *Server) CustomRead(file string) (string, error) {
	if _, err := s.customFolderOrErr(); err != nil {
		return "", err
	}
	if file == "" || file != filepath.Base(file) || !strings.HasSuffix(file, ".js") {
		return "", Errorf(400, "%q isn't a file of the custom folder", file)
	}
	b, err := os.ReadFile(filepath.Join(s.cfg.CustomDir, file))
	return string(b), err
}

// CustomSave is POST /api/custom: code is saved as <slug of name>.js and loaded, and a file that doesn't load
// is put back as it was. The error of one that doesn't load is its message, with the line.
func (s *Server) CustomSave(name, code string) (file string, err error) {
	f, err := s.customFolderOrErr()
	if err != nil {
		return "", err
	}
	if code, err = customCode(code); err != nil {
		return "", err
	}
	file = slug(name) + ".js"
	if err := f.Save(file, code); err != nil {
		var le *customjs.LoadError
		if errors.As(err, &le) {
			return file, errors.New(le.Msg)
		}
		return file, err
	}
	s.customChanged()
	return file, nil
}

// CustomRemove is DELETE /api/custom/{file}.
func (s *Server) CustomRemove(file string) error {
	f, err := s.customFolderOrErr()
	if err != nil {
		return err
	}
	if err := f.Remove(file); err != nil {
		return err
	}
	s.customChanged()
	return nil
}

// CustomRefresh looks at the folder for what another program did to it (customjs.Folder.Stale): a file that
// was written or added is loaded, one that went is unregistered, and the pages and Config.CustomChanged are
// told once if there was any. It returns those files' names. The folder watches nothing: the desktop app
// calls this every few seconds while an indicator editor is open.
func (s *Server) CustomRefresh() []string {
	f, err := s.customFolderOrErr()
	if err != nil {
		return nil
	}
	changed, gone := f.Stale()
	for _, file := range changed {
		f.Load(file) // one that doesn't load is listed with its error
	}
	for _, file := range gone {
		f.Remove(file)
	}
	if len(changed)+len(gone) == 0 {
		return nil
	}
	s.customChanged()
	return append(changed, gone...)
}
