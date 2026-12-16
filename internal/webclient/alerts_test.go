package webclient

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"tradecraft/internal/alerts"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
)

func jsonField(t *testing.T, raw json.RawMessage, key string) any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("%s isn't an object: %v", raw, err)
	}
	return m[key]
}

// The page's alerts are the server's routes: the list, the log, POST, PATCH of the changed keys and DELETE,
// and a refusal comes back with the server's words.
func TestAlertsOverHTTP(t *testing.T) {
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = oldDir })
	s := server.New(server.Config{Web: fstest.MapFS{}})
	alerts.Default().Stop()
	srv := httptest.NewServer(s)
	t.Cleanup(func() { srv.Close(); s.State().Close() })
	a := (&Client{Fetch: httpFetcher{base: srv.URL}}).Alerts()
	ctx := context.Background()

	if list, err := a.List(ctx); err != nil || len(list) != 0 {
		t.Fatalf("an empty server lists %s, %v", list, err)
	}
	made, err := a.Add(ctx, json.RawMessage(`{"symbol":"BINANCE:BTCUSDT","tf":"1h","left":"close","op":"crosses","right":100000,"trigger":"once","name":"BTC","expires":null,"later":7}`))
	if err != nil {
		t.Fatal(err)
	}
	id, _ := jsonField(t, made, "id").(string)
	if id == "" || jsonField(t, made, "active") != true || jsonField(t, made, "name") != "BTC" {
		t.Fatalf("the alert made is %s", made)
	}
	patched, err := a.Update(ctx, id, json.RawMessage(`{"right":101000}`))
	if err != nil || jsonField(t, patched, "right") != 101000.0 || jsonField(t, patched, "name") != "BTC" || jsonField(t, patched, "fired") != 0.0 {
		t.Fatalf("the patched alert is %s, %v", patched, err)
	}
	if _, err := a.Update(ctx, id, json.RawMessage(`{"op":"sideways"}`)); err == nil || !strings.Contains(err.Error(), "Unknown operator") {
		t.Errorf("a bad operator is answered %v", err)
	}
	if _, err := a.Update(ctx, "nobody", json.RawMessage(`{"right":1}`)); err == nil || !strings.Contains(err.Error(), "No such alert") {
		t.Errorf("an edit of no alert is answered %v", err)
	}
	list, err := a.List(ctx)
	if err != nil || len(list) != 1 || jsonField(t, list[0], "right") != 101000.0 {
		t.Fatalf("the list is %s, %v", list, err)
	}
	if log, err := a.Log(ctx); err != nil || len(log) != 0 {
		t.Errorf("the log is %s, %v", log, err)
	}
	if err := a.Remove(ctx, id); err != nil {
		t.Fatal(err)
	}
	if list, _ := a.List(ctx); len(list) != 0 {
		t.Errorf("after the removal the list is %s", list)
	}
}

// The stream's "alert" events reach everybody who listens, until they stop; what isn't JSON is dropped.
func TestFiredFromTheEventStream(t *testing.T) {
	c := &Client{}
	a := c.Alerts()
	if c.Alerts() != a {
		t.Fatal("a client has one alerts")
	}
	var one, two []string
	stopOne := a.Fired(func(ev json.RawMessage) { one = append(one, string(ev)) })
	stopTwo := a.Fired(func(ev json.RawMessage) { two = append(two, string(ev)) })
	c.AlertEvent([]byte(`{"id":"e1","text":"Alert: x"}`))
	c.AlertEvent([]byte(`not json`))
	stopOne()
	stopOne()
	c.AlertEvent([]byte(`{"id":"e2"}`))
	stopTwo()
	c.AlertEvent([]byte(`{"id":"e3"}`))
	if len(one) != 1 || one[0] != `{"id":"e1","text":"Alert: x"}` || len(two) != 2 || two[1] != `{"id":"e2"}` {
		t.Errorf("the listeners got %q and %q", one, two)
	}
}

// What a page says about a fire when it is the one to notify: the event's text, and the alert's sound at the
// alert volume of Settings › Alerts.
func TestAPagesNotificationOfAFire(t *testing.T) {
	list := []json.RawMessage{
		json.RawMessage(`{"id":"a1","notify":{"sound":"Chime","soundSecs":2}}`),
		json.RawMessage(`{"id":"a2"}`),
	}
	body, sound, secs, vol := AlertNotification(json.RawMessage(`{"id":"e1","alertId":"a1","text":"Alert: BTC crossed"}`), list, []byte(`{"settings":{"alerts":{"volume":40}}}`))
	if body != "Alert: BTC crossed" || sound != "Chime" || secs != 2 || vol != 0.4 {
		t.Errorf("the notification is %q with %q for %v s at %v", body, sound, secs, vol)
	}
	body, sound, _, vol = AlertNotification(json.RawMessage(`{"id":"e2","alertId":"a2","text":"t"}`), list, []byte(`{}`))
	if body != "t" || sound != "" || vol != 0.8 {
		t.Errorf("an alert without a sound notifies %q with %q at %v", body, sound, vol)
	}
}
