package customjs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/ta"
)

// Folder is the custom indicator folder (custom/): every .js file in it is an indicator with the id
// custom:<file without .js>. It keeps the last load error of each file, as server.js's customErrors.
// Writes are serialized: a save writes, loads and, on failure, rolls back as one step.
type Folder struct {
	Dir string

	mu   sync.Mutex
	errs map[string]string
	// seen is each file's time on disk when the folder last loaded it, for Stale.
	seen map[string]time.Time
}

// NewFolder returns the folder at dir. Nothing is loaded until LoadAll.
func NewFolder(dir string) *Folder { return &Folder{Dir: dir, errs: map[string]string{}} }

// Entry is one file in GET /api/custom. Error is null when the file loaded (or was never tried).
type Entry struct {
	File  string  `json:"file"`
	ID    string  `json:"id"`
	Mtime float64 `json:"mtime"` // ms since the epoch, fractional like Node's mtimeMs
	Error *string `json:"error"`
}

// LoadError is a file that didn't load: its message is what the Node app shows.
type LoadError struct{ Msg string }

func (e *LoadError) Error() string { return e.Msg }

// List lists the .js files, creating the folder when it is missing (listCustom).
func (f *Folder) List() ([]Entry, error) {
	if err := os.MkdirAll(f.Dir, 0o755); err != nil {
		return nil, err
	}
	ents, err := os.ReadDir(f.Dir)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []Entry{}
	for _, e := range ents {
		name := e.Name()
		if !strings.HasSuffix(name, ".js") {
			continue
		}
		st, err := os.Stat(filepath.Join(f.Dir, name))
		if err != nil {
			continue // removed while listing
		}
		mt := st.ModTime()
		en := Entry{File: name, ID: IDFor(name), Mtime: float64(mt.Unix())*1e3 + float64(mt.Nanosecond())/1e6}
		if msg, ok := f.errs[name]; ok {
			en.Error = &msg
		}
		out = append(out, en)
	}
	return out, nil
}

// LoadAll loads every file, as the Node server does when it starts. Failures are recorded per file.
func (f *Folder) LoadAll() {
	list, err := f.List()
	if err != nil {
		return
	}
	for _, e := range list {
		f.Load(e.File)
	}
}

// Load loads one file and registers it, recording or clearing its error (loadCustom). A file that
// fails leaves any earlier version of the indicator registered.
func (f *Folder) Load(file string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.load(file)
}

func (f *Folder) load(file string) error {
	// The time is read before the file is: a write that comes between the two is then seen as a change.
	if st, serr := os.Stat(filepath.Join(f.Dir, file)); serr == nil {
		if f.seen == nil {
			f.seen = map[string]time.Time{}
		}
		f.seen[file] = st.ModTime()
	}
	_, err := Register(filepath.Join(f.Dir, file), IDFor(file))
	if err != nil {
		f.errs[file] = err.Error()
		return &LoadError{err.Error()}
	}
	delete(f.errs, file)
	return nil
}

// Save writes code to file and loads it. When it doesn't load, the file is put back as it was (or
// removed if it is new) and the error forgotten, so a broken save never replaces a working file, and
// the *LoadError is returned. Any other error is a filesystem failure.
func (f *Folder) Save(file, code string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := os.MkdirAll(f.Dir, 0o755); err != nil {
		return err
	}
	full := filepath.Join(f.Dir, file)
	before, err := os.ReadFile(full)
	existed := err == nil
	if err := os.WriteFile(full, []byte(code), 0o600); err != nil {
		return err
	}
	if err := f.load(file); err != nil {
		// Refused: the refused code never registered, so the working version is still the one loaded.
		if existed {
			os.WriteFile(full, before, 0o600)
		} else {
			os.Remove(full)
		}
		delete(f.errs, file)
		return err
	}
	return nil
}

// Remove deletes a file and unregisters its indicator. A missing file is not an error.
func (f *Folder) Remove(file string) error {
	file = filepath.Base(file)
	if file == "." || file == ".." || file == string(filepath.Separator) {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := os.Remove(filepath.Join(f.Dir, file)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	delete(f.errs, file)
	delete(f.seen, file)
	ta.Unregister(IDFor(file))
	return nil
}

// Stale is how the folder tells that another program changed it, since it watches nothing: changed is the
// .js files whose time on disk isn't the one they were last loaded at here, a new file among them, and gone
// those that were loaded and aren't there any more, both in the order of their names. The folder's own Save
// and Load make a file current, also a Load that fails, so that a broken file isn't loaded at every look. The
// caller loads the changed ones and removes the gone ones.
func (f *Folder) Stale() (changed, gone []string) {
	ents, err := os.ReadDir(f.Dir)
	if err != nil {
		return nil, nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	there := map[string]bool{}
	for _, e := range ents {
		name := e.Name()
		if !strings.HasSuffix(name, ".js") {
			continue
		}
		st, err := os.Stat(filepath.Join(f.Dir, name))
		if err != nil {
			continue
		}
		there[name] = true
		if at, ok := f.seen[name]; !ok || !at.Equal(st.ModTime()) {
			changed = append(changed, name)
		}
	}
	for name := range f.seen {
		if !there[name] {
			gone = append(gone, name)
		}
	}
	slices.Sort(changed)
	slices.Sort(gone)
	return changed, gone
}
