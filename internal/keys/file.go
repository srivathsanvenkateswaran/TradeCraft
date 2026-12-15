package keys

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

// File is the keys' file in the data folder. The server serves nothing of that folder.
const File = "secrets.json"

// secrets is secrets.json: which fields the credential store has, and the values of those that are in the
// file because there is no store. Left lists items that aren't used and may still be in the store. Keys that a later version adds are kept.
type secrets struct {
	Store map[string][]string          // provider → the fields the credential store has
	Left  map[string][]string          // provider → the fields it may have, which a Remove takes out
	Keys  map[string]map[string]string // provider → field → value
	other map[string]json.RawMessage
}

func (s *secrets) clone() *secrets {
	c := &secrets{Store: map[string][]string{}, Left: map[string][]string{}, Keys: map[string]map[string]string{}, other: s.other}
	for p, f := range s.Store {
		c.Store[p] = slices.Clone(f)
	}
	for p, f := range s.Left {
		c.Left[p] = slices.Clone(f)
	}
	for p, f := range s.Keys {
		c.Keys[p] = maps.Clone(f)
	}
	return c
}

func (s *secrets) equal(o *secrets) bool {
	return maps.EqualFunc(s.Store, o.Store, slices.Equal[[]string]) &&
		maps.EqualFunc(s.Left, o.Left, slices.Equal[[]string]) &&
		maps.EqualFunc(s.Keys, o.Keys, maps.Equal[map[string]string, map[string]string])
}

// has is whether a field is stored, in the store or in the file.
func (s *secrets) has(provider, field string) bool {
	return slices.Contains(s.Store[provider], field) || s.Keys[provider][field] != ""
}

// list notes that the credential store has a field.
func (s *secrets) list(provider, field string) { add(s.Store, provider, field) }

// unlist notes that it doesn't.
func (s *secrets) unlist(provider, field string) { drop(s.Store, provider, field) }

// leave notes that the store may have a field that isn't used.
func (s *secrets) leave(provider, field string) {
	drop(s.Store, provider, field)
	add(s.Left, provider, field)
}

// unleave notes that it doesn't have it, or that it is in use again.
func (s *secrets) unleave(provider, field string) { drop(s.Left, provider, field) }

func add(m map[string][]string, provider, field string) {
	if !slices.Contains(m[provider], field) {
		m[provider] = append(m[provider], field)
		slices.Sort(m[provider])
	}
}

func drop(m map[string][]string, provider, field string) {
	m[provider] = slices.DeleteFunc(m[provider], func(f string) bool { return f == field })
	if len(m[provider]) == 0 {
		delete(m, provider)
	}
}

// setValue keeps a value in the file; "" takes it away.
func (s *secrets) setValue(provider, field, v string) {
	if v == "" {
		delete(s.Keys[provider], field)
		if len(s.Keys[provider]) == 0 {
			delete(s.Keys, provider)
		}
		return
	}
	if s.Keys[provider] == nil {
		s.Keys[provider] = map[string]string{}
	}
	s.Keys[provider][field] = v
}

func (s *secrets) UnmarshalJSON(b []byte) error {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		return err
	}
	for name, dst := range map[string]any{"store": &s.Store, "left": &s.Left, "keys": &s.Keys} {
		if raw, ok := top[name]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return err
			}
			delete(top, name)
		}
	}
	s.other = top
	return nil
}

func (s *secrets) MarshalJSON() ([]byte, error) {
	top := map[string]any{}
	for name, raw := range s.other {
		top[name] = raw
	}
	if len(s.Store) > 0 {
		top["store"] = s.Store
	}
	if len(s.Left) > 0 {
		top["left"] = s.Left
	}
	if len(s.Keys) > 0 {
		top["keys"] = s.Keys
	}
	return json.Marshal(top)
}

// stamp tells one version of a file from another.
type stamp struct {
	at   time.Time
	size int64
}

func (k *Keys) file() string {
	if k.dir == "" {
		return ""
	}
	return filepath.Join(k.dir, File)
}

func (k *Keys) stampNow() stamp {
	st, err := os.Stat(k.file())
	if err != nil {
		return stamp{}
	}
	return stamp{st.ModTime(), st.Size()}
}

// read takes secrets.json in when it changed since the last time: another process that held the folder's lock
// may have written it. What was read from the store is then read again (caller holds mu, or k is new).
func (k *Keys) read() {
	k.checked = k.now()
	if k.dir == "" {
		return
	}
	st := k.stampNow()
	if st == k.stamp && k.broken == nil {
		return
	}
	doc := &secrets{}
	b, err := os.ReadFile(k.file())
	if err == nil {
		err = json.Unmarshal(b, doc)
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if err != nil {
		// The decoder's text can quote the file, which may have a key in it.
		k.broken = fmt.Errorf("%s can't be read, so the keys in it are off and nothing is written over it: %s", File, fileWhy(err))
		k.doc = &secrets{}
		return
	}
	k.broken, k.stamp, k.doc = nil, st, doc.clone()
	clear(k.cache)
}

// fileWhy is err without what a file holds.
func fileWhy(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return "it isn't the JSON TradeCraft writes"
}

// writable is why nothing can be written now, nil when it can. It reads the file again first (caller holds mu).
func (k *Keys) writable() error {
	if k.dir == "" {
		return errors.New("there is no data folder to keep keys in")
	}
	k.read()
	return k.broken
}

// errClosed is a write after Close.
var errClosed = errors.New("TradeCraft is stopping, so nothing was stored")

var tempSeq atomic.Int64

// rename is os.Rename; a test makes it fail.
var rename = os.Rename

// renameWait is how long renameSoon tries.
var renameWait = 500 * time.Millisecond

// renameSoon renames, and tries again for a short while when that fails: Windows refuses to rename a file that
// someone has open, or to rename over one, and most have it open for a moment only.
func renameSoon(from, to string) error {
	for end := time.Now().Add(renameWait); ; time.Sleep(10 * time.Millisecond) {
		if err := rename(from, to); err == nil || errors.Is(err, fs.ErrNotExist) || !time.Now().Before(end) {
			return err
		}
	}
}

// write replaces secrets.json with doc. The new version is on the disk, with its owner-only mode, before it
// takes the file's name (caller holds mu, and the data folder's lock).
func (k *Keys) write(doc *secrets) error {
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return errors.New(File + " couldn't be written")
	}
	k.saving.Lock()
	defer k.saving.Unlock()
	if k.closed {
		return errClosed
	}
	file := k.file()
	// What a crash in the middle of a write left has keys in it. The caller holds the folder's lock, so it is
	// nobody's write.
	prefix := File + ".tmp-"
	if files, err := os.ReadDir(k.dir); err == nil {
		for _, f := range files {
			if strings.HasPrefix(f.Name(), prefix) {
				os.Remove(filepath.Join(k.dir, f.Name()))
			}
		}
	}
	tmp := fmt.Sprintf("%s.tmp-%d-%d", file, os.Getpid(), tempSeq.Add(1))
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		_, err = f.Write(append(b, '\n'))
		if err == nil {
			err = f.Sync()
		}
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = renameSoon(tmp, file)
		}
		if err != nil {
			os.Remove(tmp)
		}
	}
	if err != nil {
		return fmt.Errorf("%s couldn't be written: %s", File, writeWhy(err))
	}
	k.doc, k.stamp, k.checked = doc, k.stampNow(), k.now()
	return nil
}

func writeWhy(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return le.Err.Error()
	}
	return err.Error()
}

// closeFile takes everybody else's rights off a secrets.json that a copy or a restore left with them.
func closeFile(file string) {
	if file == "" || runtime.GOOS == "windows" {
		return
	}
	if st, err := os.Stat(file); err == nil && st.Mode().Perm()&0o077 != 0 {
		os.Chmod(file, 0o600)
	}
}
