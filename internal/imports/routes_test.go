package imports_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/server"
)

// The import routes, through the real server (same-machine and x-qt checks included).
func TestImportRoutes(t *testing.T) {
	srv := httptest.NewServer(server.New(server.Config{Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}}))
	defer srv.Close()
	post := func(path, body string, header bool) (int, map[string]any) {
		req, _ := http.NewRequest("POST", srv.URL+path, strings.NewReader(body))
		if header {
			req.Header.Set("x-qt", "1")
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		b, _ := io.ReadAll(res.Body)
		json.Unmarshal(b, &out)
		return res.StatusCode, out
	}
	var csv strings.Builder
	csv.WriteString("time,open,high,low,close,volume")
	t0 := time.Date(2026, 10, 14, 13, 30, 0, 0, time.UTC).Unix()
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&csv, "\n%d,%d,%d,%d,%d,%d", t0+int64(i)*300, 100+i, 102+i, 99+i, 101+i, i)
	}
	if st, _ := post("/api/import/bars?name=routes.csv", csv.String(), false); st != 403 {
		t.Fatalf("no x-qt header: %d", st)
	}
	st, r := post("/api/import/bars?name=first&name=route%20test.csv", csv.String(), true)
	if st != 200 || r["symbol"] != "CSV:ROUTE_TEST" || r["tf"] != "5m" || r["bars"] != 30.0 || r["skipped"] != 0.0 {
		t.Fatalf("%d %v", st, r)
	}
	st, r = post("/api/import/bars?name=bad", "time,close\nnope,1", true)
	if st != 400 || !strings.HasPrefix(r["error"].(string), `Row 2: couldn't read the time "nope".`) {
		t.Fatalf("%d %v", st, r)
	}
	st, r = post("/api/import/bars", csv.String(), true)
	if st != 400 || r["error"] != "Give the file a name made of letters or digits" {
		t.Fatalf("%d %v", st, r)
	}
	res, err := http.Get(srv.URL + "/api/imports")
	if err != nil {
		t.Fatal(err)
	}
	var list []map[string]any
	json.NewDecoder(res.Body).Decode(&list)
	res.Body.Close()
	found := false
	for _, x := range list {
		found = found || x["symbol"] == "CSV:ROUTE_TEST" && x["bars"] == 30.0
	}
	if !found {
		t.Fatalf("list %v", list)
	}
	// The signal import isn't ported yet: with no legacy server it's an unknown endpoint.
	if st, _ := post("/api/import/signal?name=x", "time,position", true); st != 404 {
		t.Fatalf("signal route %d", st)
	}
}
