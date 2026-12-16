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
	"maps"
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
// time>\n", then a "key: <provider>" line for each key it stores, written before the key is) first, as the mark
// of an import under way.
//
// Nothing that to holds is written over: a home with any of the files to copy (a state.json, an alerts.json or a
// custom indicator the CLI wrote) is refused with ErrHasState, and a provider whose key to's store has already is
// left as it is. Only an import that stopped part way is taken up again, when imported-from.txt names the same
// root and every file to copy that the home has holds the same bytes as the earlier folder's; its keys are the
// providers its note names whose stored values are the earlier folder's, and its temporary files are taken away. state.json is copied last, and every file is on disk before the next, so a home with a state.json holds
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

	// Only an earlier import of the same folder that didn't end may have left these files, and only as it copied
	// them: a file that differs from the one it would be copied from was written after that try (the CLI's alert,
	// the user's own edit), or the earlier folder changed since. Either way the retry is refused before it copies
	// or takes away anything.
	marker := filepath.Join(to.DataDir, FromFile)
	resuming, recorded := resumes(marker, root)
	var copied []string // the files this import wrote, to take away again if it fails
	for _, f := range files {
		if _, err := os.Lstat(f[1]); err == nil {
			if !resuming || !sameBytes(f[0], f[1]) {
				return r, ErrHasState
			}
			copied = append(copied, f[1]) // the unfinished import's: a failure takes it away with the rest
		}
	}
	RemoveTemp(to) // what an import that stopped in the middle of a file left
	note := root + "\n" + now.UTC().Format(time.RFC3339) + "\n"
	if err := writeFile(marker, []byte(note+keyLines(recorded))); err != nil {
		return r, err
	}

	var stored []string // the providers whose keys it stored
	defer func() {
		if err != nil {
			if still := undo(to, open, marker, copied, stored); still != "" {
				err = fmt.Errorf("%w. %s", err, still)
			}
			r.Files, r.Keys = nil, nil
		}
	}()

	stored, err = copyKeys(root, to, open, &r, recorded, func(providers []string) error {
		return writeFile(marker, []byte(note+keyLines(providers)))
	})
	if err != nil {
		return r, err
	}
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

// keyLine starts a line of the note that names a provider whose key the import stores. It is written before the
// key is stored, so that a retry after a crash knows the key for the import's own.
const keyLine = "key: "

// resumes is whether marker is an import's note that names root: that import didn't end, or the home would have
// its state.json. recorded is the providers whose keys that import was storing.
func resumes(marker, root string) (same bool, recorded []string) {
	b, err := os.ReadFile(marker)
	if err != nil {
		return false, nil
	}
	lines := strings.Split(string(b), "\n")
	if lines[0] != root {
		return false, nil
	}
	for _, l := range lines[1:] {
		if p, ok := strings.CutPrefix(l, keyLine); ok && p != "" && !slices.Contains(recorded, p) {
			recorded = append(recorded, p)
		}
	}
	return true, recorded
}

// keyLines is the note's lines for providers.
func keyLines(providers []string) string {
	var b strings.Builder
	for _, p := range providers {
		b.WriteString(keyLine + p + "\n")
	}
	return b.String()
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
// secrets.json couldn't be read. recorded is the providers an unfinished import of root was storing: a key of one
// that holds the earlier folder's values is that import's, and comes along. note writes the providers this
// import stores, and is called before each is stored. A key is stored only while to's store has none for the
// provider, checked under the store's lock (SetNew): one the CLI sets meanwhile is kept. stored is the providers
// whose keys are the import's, for a failure to take away.
func copyKeys(root string, to paths.Home, open func(paths.Home) (*keys.Keys, error), r *Report, recorded []string, note func([]string) error) (stored []string, err error) {
	srcData := filepath.Join(root, "data")
	src, err := keys.Open(keys.Options{DataDir: srcData, ID: instance.DirID(srcData), Patient: true, ReadOnly: true})
	if err != nil {
		// Its error says why without what the file holds.
		r.KeysUnread = err
		src.Close()
		return nil, nil
	}
	defer src.Close()
	providers := src.Providers()
	if len(providers) == 0 {
		return nil, nil
	}
	dst, err := open(to)
	if err != nil {
		return nil, fmt.Errorf("the new folder's keys: %w", err)
	}
	defer dst.Close()
	have := dst.Providers()
	var noted []string // the providers the note names
	for _, p := range providers {
		fields, ok := map[string]string{}, true
		names := src.Fields(p)
		for _, f := range names {
			v, got := src.Stored(p, f)
			if !got {
				ok = false
				continue
			}
			fields[f] = v
		}
		if slices.Contains(have, p) {
			if !slices.Contains(recorded, p) || !holds(dst, p, fields) {
				r.KeysKept = append(r.KeysKept, p) // a key the new home was given, by the CLI or the user
				continue
			}
			// The unfinished import's: it is the import's again, and a failure takes it away.
			noted, stored = append(noted, p), append(stored, p)
			if err := note(noted); err != nil {
				return stored, err
			}
			r.Keys = append(r.Keys, p)
			continue
		}
		if len(fields) == 0 {
			r.KeysToEnter = append(r.KeysToEnter, p)
			continue
		}
		if err := note(append(noted, p)); err != nil {
			return stored, err
		}
		set, err := dst.SetNew(p, slices.Sorted(maps.Keys(fields)), fields)
		switch {
		case err != nil: // Set put back what it had stored
			r.KeysToEnter = append(r.KeysToEnter, p)
			continue
		case !set:
			r.KeysKept = append(r.KeysKept, p) // the CLI set one in the meantime
			continue
		case ok:
			r.Keys = append(r.Keys, p)
		default: // stored, but a field couldn't be read
			r.KeysToEnter = append(r.KeysToEnter, p)
		}
		noted, stored = append(noted, p), append(stored, p)
	}
	return stored, note(noted)
}

// holds is whether dst has p's fields with exactly these values.
func holds(dst *keys.Keys, p string, fields map[string]string) bool {
	if len(fields) == 0 {
		return false
	}
	for f, v := range fields {
		if got, ok := dst.Stored(p, f); !ok || got != v {
			return false
		}
	}
	return true
}

// sameBytes is whether a and b are regular files that hold the same bytes.
func sameBytes(a, b string) bool {
	fa, err := os.Lstat(a)
	if err != nil {
		return false
	}
	fb, err := os.Lstat(b)
	if err != nil || !fa.Mode().IsRegular() || !fb.Mode().IsRegular() || fa.Size() != fb.Size() {
		return false
	}
	x, err1 := os.ReadFile(a)
	y, err2 := os.ReadFile(b)
	return err1 == nil && err2 == nil && string(x) == string(y)
}

// RemoveTemp takes away the temporary files of an import that stopped in the middle of a file (data/*.importing,
// data/imports/*.importing, custom/*.importing): the retry of that import, and the first run's Start fresh. Only
// an import writes names that end so.
func RemoveTemp(to paths.Home) {
	custom := to.CustomDir
	if custom == "" {
		custom = filepath.Join(to.Root, "custom")
	}
	for _, dir := range []string{to.DataDir, filepath.Join(to.DataDir, "imports"), custom} {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if e.Type().IsRegular() && strings.HasSuffix(e.Name(), tempSuffix) {
				os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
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

// tempSuffix ends the name of the temporary file that place writes.
const tempSuffix = ".importing"

// place writes a file through fill, for its owner only: into a temporary file beside it, synced, then renamed,
// and the folder synced, so that a power cut leaves either the whole file or none.
func place(to string, fill func(*os.File) error) error {
	dir := filepath.Dir(to)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp := to + tempSuffix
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
