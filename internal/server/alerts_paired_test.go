package server

import (
	"encoding/json"
	"testing"
)

// An alert that a paired browser made or edited is marked, whatever its body says, so that its webhook
// messages have their own pace; the host's edit takes the mark off.
func TestAPairedBrowsersAlertIsMarked(t *testing.T) {
	s := accessServer(t)
	tablet := pairedLaptop(t, s)
	mark := func(id string) any {
		t.Helper()
		var list []map[string]any
		json.Unmarshal(host.do(s, "GET", "/api/alerts", "").Body.Bytes(), &list)
		for _, a := range list {
			if a["id"] == id {
				return a["pairedEdit"]
			}
		}
		t.Fatalf("no alert %s", id)
		return nil
	}
	made := func(c *caller, body string) string {
		t.Helper()
		w := c.do(s, "POST", "/api/alerts", body, "x-qt", "1")
		var a struct{ ID string }
		if json.Unmarshal(w.Body.Bytes(), &a); w.Code != 200 || a.ID == "" {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return a.ID
	}
	rule := `"symbol":"BTCUSDT","tf":"1D","left":"close","op":">","right":1`
	if id := made(tablet, `{`+rule+`,"pairedEdit":false}`); mark(id) != true {
		t.Errorf("a paired browser's new alert: %v", mark(id))
	}
	id := made(&host, `{`+rule+`,"pairedEdit":true}`)
	if mark(id) != nil {
		t.Errorf("the host's new alert: %v", mark(id))
	}
	if w := tablet.do(s, "PATCH", "/api/alerts/"+id, `{"message":"hi","pairedEdit":false}`, "x-qt", "1"); w.Code != 200 || mark(id) != true {
		t.Errorf("a paired browser's edit: %d, %v", w.Code, mark(id))
	}
	if w := host.do(s, "PATCH", "/api/alerts/"+id, `{"message":"mine"}`, "x-qt", "1"); w.Code != 200 || mark(id) != nil {
		t.Errorf("the host's edit: %d, %v", w.Code, mark(id))
	}
}
