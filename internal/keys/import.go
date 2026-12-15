package keys

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ImportFeeds copies the keys of data/feeds.json into k, once: Alpaca's keyId, secretKey and feed, Polygon's or
// Massive's apiKey and plan (as "massive"), and OANDA's token and account. The feed, the plan and the account
// aren't secret, but the declarations read them: without them a SIP payer would fall to IEX, Massive's free
// plan would serve charts, and a live OANDA account would be asked on the practice host.
//
// The file is renamed feeds.json.imported only after everything was stored; a failure leaves it in place and
// in use. A provider that has a stored key keeps it, and so does a setting that is stored without one. Nothing happens without the file, or when a
// feeds.json.imported says that this was done: a feeds.json written after that stays the user's, read after
// the store. The caller holds the data folder's lock.
func ImportFeeds(k *Keys, dataDir string) (imported []string, err error) {
	file := filepath.Join(dataDir, "feeds.json")
	done := file + ".imported"
	if _, err := os.Stat(done); err == nil {
		return nil, nil
	}
	was := map[string]map[string]string{} // what this run stored
	for {
		b, err := os.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			return imported, nil
		}
		if err != nil {
			return imported, fmt.Errorf("feeds.json can't be read: %s", fileWhy(err))
		}
		if err := k.importKeys(b, was); err != nil {
			return slices.Sorted(maps.Keys(was)), err
		}
		imported = slices.Sorted(maps.Keys(was))
		if again, err := k.retire(file, done, b); err != nil || !again {
			return imported, err
		}
	}
}

// retire renames feeds.json, whose keys are stored. again is true when it isn't what was read any more: storing a key
// may have waited minutes for the user, who may have edited the file meanwhile.
func (k *Keys) retire(file, done string, read []byte) (again bool, err error) {
	// Not once the process is about to free the folder: the import may have waited for the user until now.
	k.saving.Lock()
	defer k.saving.Unlock()
	if k.closed {
		return false, errClosed
	}
	if now, err := os.ReadFile(file); err != nil {
		return false, fmt.Errorf("feeds.json can't be read: %s", fileWhy(err))
	} else if !bytes.Equal(now, read) {
		return true, nil
	}
	// It still has the keys: nobody else reads it.
	closeFile(file)
	if err := renameSoon(file, done); err != nil {
		return false, fmt.Errorf("feeds.json couldn't be renamed: %s", writeWhy(err))
	}
	return false, nil
}

// importKeys stores the keys of b, a feeds.json, for the providers that have none, and notes in was what it stored. A
// key that this run stored from the file as it was before is replaced, unless somebody set another one since.
func (k *Keys) importKeys(b []byte, was map[string]map[string]string) error {
	var top map[string]json.RawMessage
	if json.Unmarshal(b, &top) != nil {
		return errors.New("feeds.json isn't valid JSON, so its keys weren't moved")
	}
	polygon := top["polygon"]
	if s := string(polygon); s == "" || s == "null" || s == `""` || s == "false" || s == "0" {
		polygon = top["massive"]
	}
	for _, p := range []struct {
		id   string
		raw  json.RawMessage
		need []string // without these the file has no key for it
		more []string
	}{
		{"alpaca", top["alpaca"], []string{"keyId", "secretKey"}, []string{"feed"}},
		{"massive", polygon, []string{"apiKey"}, []string{"plan"}},
		{"oanda", top["oanda"], []string{"token"}, []string{"account"}},
	} {
		var has map[string]any
		if json.Unmarshal(p.raw, &has) != nil {
			continue
		}
		fields, whole := map[string]string{}, true
		for _, f := range append(p.need, p.more...) {
			if v, _ := has[f].(string); v != "" {
				fields[f] = v
			}
		}
		for _, f := range p.need {
			whole = whole && fields[f] != ""
		}
		if !whole {
			continue
		}
		stored, err := false, error(nil)
		if had := was[p.id]; had == nil {
			stored, err = k.SetNew(p.id, p.need, fields)
		} else if !maps.Equal(had, fields) && k.hasStill(p.id, had) {
			next := maps.Clone(fields)
			for f := range had {
				next[f] = fields[f] // a setting that the file no longer has goes
			}
			stored, err = true, k.Set(p.id, next)
		}
		if err != nil {
			return fmt.Errorf("the keys in feeds.json stay there: %w", err)
		}
		if stored {
			was[p.id] = fields
		}
	}
	return nil
}

// hasStill is whether provider's stored fields are the ones of had. They were just stored, so no store is asked.
func (k *Keys) hasStill(provider string, had map[string]string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	for f, v := range had {
		v = strings.TrimSpace(v)
		if k.doc.Keys[provider][f] != v && k.cache[item(provider, f)] != v {
			return false
		}
	}
	return true
}
