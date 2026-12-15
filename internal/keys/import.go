package keys

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ImportFeeds copies the keys of data/feeds.json into k, once: Alpaca's keyId, secretKey and feed, Polygon's or
// Massive's apiKey and plan (as "massive"), and OANDA's token and account. The feed, the plan and the account
// aren't secret, but the declarations read them: without them a SIP payer would fall to IEX, Massive's free
// plan would serve charts, and a live OANDA account would be asked on the practice host.
//
// The file is renamed feeds.json.imported only after everything was stored; a failure leaves it in place and
// in use. A provider that has a stored key keeps it. Nothing happens without the file, or when a
// feeds.json.imported says that this was done: a feeds.json written after that stays the user's, read after
// the store. The caller holds the data folder's lock.
func ImportFeeds(k *Keys, dataDir string) (imported []string, err error) {
	file := filepath.Join(dataDir, "feeds.json")
	done := file + ".imported"
	if _, err := os.Stat(done); err == nil {
		return nil, nil
	}
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("feeds.json can't be read: %s", fileWhy(err))
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(b, &top) != nil {
		return nil, errors.New("feeds.json isn't valid JSON, so its keys weren't moved")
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
		if json.Unmarshal(p.raw, &has) != nil || k.has(p.id) {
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
		if err := k.Set(p.id, fields); err != nil {
			return imported, fmt.Errorf("the keys in feeds.json stay there: %w", err)
		}
		imported = append(imported, p.id)
	}
	// It still has the keys: nobody else reads it.
	closeFile(file)
	if err := os.Rename(file, done); err != nil {
		return imported, fmt.Errorf("feeds.json couldn't be renamed: %s", writeWhy(err))
	}
	return imported, nil
}

// has is whether provider has a stored field.
func (k *Keys) has(provider string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.doc.Store[provider]) > 0 || len(k.doc.Keys[provider]) > 0
}
