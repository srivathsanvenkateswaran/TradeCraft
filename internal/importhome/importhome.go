// Package importhome brings an earlier TradeCraft folder into a new, empty home: the first run of an
// installed copy offers it (internal/desktop/shell's first-run screen). It copies and never moves or merges:
// the earlier folder, its keychain items included, is left exactly as it was, and nothing the new home already
// holds (its state.json, or what the CLI wrote there before the first run) is written over.
//
// The data files and the custom indicators are copied as files. Keys are not: in the credential store they are
// items under the earlier folder's own id, so each is read there and stored again through the new home's key
// store (internal/keys), which writes secrets.json itself, readable by its owner only, when it has no
// credential store. A key that can't be read, because the user declined the store's question, is named in the
// report for the user to enter again.
package importhome

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/instance"
	"tradecraft/internal/keys"
	"tradecraft/internal/paths"
)

var (
	// ErrNotTradeCraft is Source's refusal of a folder that holds no TradeCraft data.
	ErrNotTradeCraft = errors.New("that folder isn't a TradeCraft folder: pick the folder that holds TradeCraft's data folder, or the data folder itself")
	// ErrHasState is Import's refusal of a home that has data already.
	ErrHasState = errors.New("this TradeCraft already has its own data, so nothing was imported into it")
)

// stateFile is what makes a folder TradeCraft's.
const stateFile = "state.json"

// FromFile is the note an import leaves in the new data folder: where from, and when.
const FromFile = "imported-from.txt"

// left is what an import doesn't copy from data/: the lock and the running app's file belong to the folder; the
// pairing's browsers pair again with the new folder, whose cookie name differs; secrets.json is written by the new
// folder's key store; the cache is fetched again.
var left = []string{instance.LockFile, instance.File, "pairing.json", keys.File, FromFile}

// Source finds the home inside a picked folder: the folder itself when it holds data/state.json, its parent
// when it is a data folder holding state.json; else ErrNotTradeCraft.
func Source(picked string) (root string, err error) {
	dir, err := filepath.Abs(picked)
	if err != nil {
		return "", ErrNotTradeCraft
	}
	if isFile(filepath.Join(dir, "data", stateFile)) {
		return dir, nil
	}
	if strings.EqualFold(filepath.Base(dir), "data") && isFile(filepath.Join(dir, stateFile)) {
		return filepath.Dir(dir), nil
	}
	return "", ErrNotTradeCraft
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// Report is what an import did: the folder it came from, the files it copied (slash paths under the home, such as
// "data/state.json"), the providers whose keys came along, those whose keys have to be entered again, and those
// whose key the new home had already and kept. KeysUnread is why the earlier folder's secrets.json couldn't be
// read, nil when it could: none of its keys came along then.
type Report struct {
	From        string
	Files       []string
	Keys        []string
	KeysToEnter []string
	KeysKept    []string
	KeysUnread  error
}

// data/imports holds what TradeCraft's own imports allow (internal/imports): at most maxImportFiles files of
// maxImportBytes together. A larger folder isn't copied.
var (
	maxImportFiles       = 500
	maxImportBytes int64 = 2_000_000_000
)

// Import copies data/*.json, the files of data/imports and custom/*.js from root into to, but not data/cache, the
// lock, tradecraft-app.json, pairing.json (browsers pair again with the new folder, whose cookie name differs) or
// secrets.json; copies each stored key from root's key store into to's, which open opens (to's store writes
// secrets.json itself, at 0600, when it has no OS store); and writes data/imported-from.txt ("<root>\n<RFC 3339
// time>\n") first, as the mark of an import under way.
//
// Nothing that to holds is written over: a home with any of the files to copy (a state.json, an alerts.json or a
// custom indicator the CLI wrote) is refused with ErrHasState, and a provider whose key to's store has already is
// left as it is. Only an import that stopped part way is taken up again, when imported-from.txt names the same
// root. state.json is copied last, and every file is on disk before the next, so a home with a state.json holds
// all of an import. An import that fails takes away again what it copied and the keys it stored, and its error
// names what it couldn't. The caller holds to's lock.
//
// root's keys are read with a key store of its own that writes nothing, and waits for a user who is asked to
// unlock the credential store.
func Import(root string, to paths.Home, now time.Time, open func(paths.Home) (*keys.Keys, error)) (r Report, err error) {
	r = Report{From: root}
	src := filepath.Join(root, "data")
	if isFile(filepath.Join(to.DataDir, stateFile)) {
		return r, ErrHasState
	}
	if sameDir(src, to.DataDir) || sameDir(root, to.Root) {
		return r, errors.New("that is this TradeCraft's own folder")
	}
	if !isFile(filepath.Join(src, stateFile)) {
		return r, ErrNotTradeCraft
	}
	if err := to.Ensure(); err != nil {
		return r, err
	}
	custom := to.CustomDir
	if custom == "" {
		custom = filepath.Join(to.Root, "custom")
	}

	var files [][2]string // from, to
	var names []string
	add := func(from, dst, name string) { files = append(files, [2]string{from, dst}); names = append(names, name) }
	entries, err := os.ReadDir(src)
	if err != nil {
		return r, err
	}
	for _, e := range entries {
		n := e.Name()
		if e.Type().IsRegular() && strings.HasSuffix(n, ".json") && !slices.Contains(left, n) && n != stateFile {
			add(filepath.Join(src, n), filepath.Join(to.DataDir, n), "data/"+n)
		}
	}
	// data/imports holds files only (internal/imports): a folder or a link in it, or a link in its place, isn't
	// TradeCraft's.
	if fi, err := os.Lstat(filepath.Join(src, "imports")); err == nil && fi.IsDir() {
		entries, err := os.ReadDir(filepath.Join(src, "imports"))
		if err != nil {
			return r, err
		}
		count, size := 0, int64(0)
		for _, e := range entries {
			if !e.Type().IsRegular() {
				continue
			}
			fi, err := e.Info()
			if err != nil {
				return r, err
			}
			count, size = count+1, size+fi.Size()
			n := e.Name()
			add(filepath.Join(src, "imports", n), filepath.Join(to.DataDir, "imports", n), "data/imports/"+n)
		}
		if count > maxImportFiles || size > maxImportBytes {
			return r, fmt.Errorf("the earlier folder's data/imports holds more than %d files or %s GB, more than TradeCraft keeps there: delete some of them first",
				maxImportFiles, strconv.FormatFloat(float64(maxImportBytes)/1e9, 'f', -1, 64))
		}
	}
	if entries, err := os.ReadDir(filepath.Join(root, "custom")); err == nil {
		for _, e := range entries {
			if n := e.Name(); e.Type().IsRegular() && strings.HasSuffix(n, ".js") {
				add(filepath.Join(root, "custom", n), filepath.Join(custom, n), "custom/"+n)
			}
		}
	}
	add(filepath.Join(src, stateFile), filepath.Join(to.DataDir, stateFile), "data/"+stateFile)

	// Only an earlier import of the same folder that didn't end may have left these files.
	marker := filepath.Join(to.DataDir, FromFile)
	resuming := resumes(marker, root)
	if !resuming {
		for _, f := range files {
			if _, err := os.Lstat(f[1]); err == nil {
				return r, ErrHasState
			}
		}
	}
	if err := writeFile(marker, []byte(root+"\n"+now.UTC().Format(time.RFC3339)+"\n")); err != nil {
		return r, err
	}

	var copied []string // the files this import wrote, to take away again if it fails
	var stored []string // the providers whose keys it stored
	if resuming {
		// What the unfinished import copied is the import's too: a failure takes it away with the rest.
		for _, f := range files {
			if _, err := os.Lstat(f[1]); err == nil {
				copied = append(copied, f[1])
			}
		}
	}
	defer func() {
		if err != nil {
			if still := undo(to, open, marker, copied, stored); still != "" {
				err = fmt.Errorf("%w. %s", err, still)
			}
			r.Files, r.Keys = nil, nil
		}
	}()

	if err := copyKeys(root, to, open, &r); err != nil {
		return r, err
	}
	stored = r.Keys
	for i, f := range files {
		if err := copyFile(f[0], f[1]); err != nil {
			return r, fmt.Errorf("couldn't copy %s: %w", names[i], err)
		}
		if !slices.Contains(copied, f[1]) {
			copied = append(copied, f[1])
		}
		r.Files = append(r.Files, names[i])
	}
	slices.Sort(r.Files)
	return r, nil
}

// resumes is whether marker is an import's note that names root: that import didn't end, or the home would have
// its state.json.
func resumes(marker, root string) bool {
	b, err := os.ReadFile(marker)
	if err != nil {
		return false
	}
	first, _, _ := strings.Cut(string(b), "\n")
	return first == root
}

// undo takes away what a failed import wrote: the files it copied, the keys it stored and its note. It says what
// it couldn't, as a sentence for the screen, or "".
func undo(to paths.Home, open func(paths.Home) (*keys.Keys, error), marker string, copied, stored []string) string {
	var still []string
	for _, f := range copied {
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			if rel, err := filepath.Rel(to.Root, f); err == nil {
				f = filepath.ToSlash(rel)
			}
			still = append(still, f)
		}
	}
	os.Remove(filepath.Join(to.DataDir, "imports")) // only when empty: the import may have made it
	if len(stored) > 0 {
		k, err := open(to)
		for _, p := range stored {
			if err != nil || k.Remove(p) != nil {
				still = append(still, "the key of "+p)
			}
		}
		if err == nil {
			k.Close()
		}
	}
	if len(still) > 0 {
		// The note stays: a second import of the same folder writes over what is left.
		return fmt.Sprintf("What was copied couldn't all be taken away again, so %s still holds %s", to.Root, strings.Join(still, ", "))
	}
	if err := os.Remove(marker); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Sprintf("%s still holds data/%s, so only the same folder can be imported into it", to.Root, FromFile)
	}
	return ""
}

// copyKeys stores each key of root's data folder in to's store, and fills in r: which providers came along,
// which have a field that couldn't be read or stored, which to's store had already and kept, and why root's
// secrets.json couldn't be read.
func copyKeys(root string, to paths.Home, open func(paths.Home) (*keys.Keys, error), r *Report) error {
	srcData := filepath.Join(root, "data")
	src, err := keys.Open(keys.Options{DataDir: srcData, ID: instance.DirID(srcData), Patient: true, ReadOnly: true})
	if err != nil {
		// Its error says why without what the file holds.
		r.KeysUnread = err
		src.Close()
		return nil
	}
	defer src.Close()
	providers := src.Providers()
	if len(providers) == 0 {
		return nil
	}
	dst, err := open(to)
	if err != nil {
		return fmt.Errorf("the new folder's keys: %w", err)
	}
	defer dst.Close()
	have := dst.Providers()
	for _, p := range providers {
		if slices.Contains(have, p) {
			r.KeysKept = append(r.KeysKept, p) // a key the new home was given already, or an unfinished import stored
			continue
		}
		fields, ok := map[string]string{}, true
		for _, f := range src.Fields(p) {
			v, got := src.Stored(p, f)
			if !got {
				ok = false
				continue
			}
			fields[f] = v
		}
		if len(fields) > 0 {
			if err := dst.Set(p, fields); err != nil {
				ok = false
			}
		}
		if ok && len(fields) > 0 {
			r.Keys = append(r.Keys, p)
		} else {
			r.KeysToEnter = append(r.KeysToEnter, p)
		}
	}
	return nil
}

func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ia, err1 := os.Stat(a)
	ib, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ia, ib)
}

// copyFile copies a file for its owner only, through a temporary file beside it that is on disk before it takes
// the file's name.
func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	return place(to, func(out *os.File) error {
		_, err := io.Copy(out, in)
		return err
	})
}

// writeFile writes b as file, as copyFile does.
func writeFile(file string, b []byte) error {
	return place(file, func(out *os.File) error {
		_, err := out.Write(b)
		return err
	})
}

// place writes a file through fill, for its owner only: into a temporary file beside it, synced, then renamed,
// and the folder synced, so that a power cut leaves either the whole file or none.
func place(to string, fill func(*os.File) error) error {
	dir := filepath.Dir(to)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp := to + ".importing"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = fill(out)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, to)
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	syncDir(dir)
	return nil
}

// syncDir puts a folder's names on disk. Windows can't open a folder for it, and NTFS keeps its names in its
// journal, so an error is ignored.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
}
