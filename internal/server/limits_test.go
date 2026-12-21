package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/httpx"
	"tradecraft/internal/store"
	"tradecraft/internal/ta"
)

// ---------- what a paired browser may do ----------

// A signal file becomes a custom indicator for the host only, under the cleaned name.
func TestASignalImportIsTheHosts(t *testing.T) {
	s := accessServer(t)
	tablet := pairedLaptop(t, s)
	csv := "time,position\n1700000000,1\n1700086400,0"
	if w := tablet.do(s, "POST", "/api/import/signal?name=mine", csv, "x-qt", "1"); w.Code != 403 {
		t.Errorf("a paired browser: %d %s", w.Code, w.Body)
	}
	if files, _ := os.ReadDir(s.cfg.CustomDir); len(files) != 0 {
		t.Errorf("it wrote %v", files)
	}
	t.Cleanup(func() { ta.Unregister("custom:signal-a_b_1") })
	w := host.do(s, "POST", "/api/import/signal?name=a.b-1.csv", csv, "x-qt", "1")
	b, err := os.ReadFile(filepath.Join(s.cfg.CustomDir, "signal-a_b_1.js"))
	if w.Code != 200 || err != nil || !strings.HasPrefix(string(b), "// Position signal imported from A_B_1 on ") {
		t.Errorf("the host: %d %s, %v, %.80q", w.Code, w.Body, err, b)
	}
}

// A paired browser adds, edits and removes alerts. It sees that one has a webhook, not where it goes, and
// an edit leaves the webhook as the host set it.
func TestWebhooksAreTheHosts(t *testing.T) {
	s := accessServer(t)
	tablet := pairedLaptop(t, s)
	alerts.Default().Load()
	t.Cleanup(func() { alerts.Default().Load() })
	const hook = "https://hooks.example/T0/secret"
	alert := func(w *httptest.ResponseRecorder) (a struct{ ID, Webhook, Message string }) {
		t.Helper()
		if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil || w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return a
	}
	saved := func() string {
		w := host.do(s, "GET", "/api/alerts", "")
		return w.Body.String()
	}
	a := alert(host.do(s, "POST", "/api/alerts", `{"symbol":"X","op":">","right":1,"webhook":"`+hook+`"}`, "x-qt", "1"))
	if a.Webhook != hook {
		t.Fatalf("the host sees %q", a.Webhook)
	}
	if w := tablet.do(s, "GET", "/api/alerts", ""); strings.Contains(w.Body.String(), "hooks.example") || !strings.Contains(w.Body.String(), `"webhook":"set on the host"`) {
		t.Errorf("the list on a paired browser: %s", w.Body)
	}
	for _, webhook := range []string{"", `,"webhook":""`, `,"webhook":null`, `,"webhook":"set on the host"`} {
		got := alert(tablet.do(s, "PATCH", "/api/alerts/"+a.ID, `{"message":"m`+webhook[:min(1, len(webhook))]+`"`+webhook+`}`, "x-qt", "1"))
		if got.Webhook != "set on the host" || !strings.HasPrefix(got.Message, "m") {
			t.Errorf("an edit with %q answers %+v", webhook, got)
		}
		if !strings.Contains(saved(), hook) {
			t.Fatalf("an edit with %q left %s", webhook, saved())
		}
	}
	if w := tablet.do(s, "PATCH", "/api/alerts/"+a.ID, `{"webhook":"http://127.0.0.1:1/"}`, "x-qt", "1"); w.Code != 403 || !strings.Contains(saved(), hook) {
		t.Errorf("another webhook: %d %s", w.Code, w.Body)
	}
	if w := tablet.do(s, "POST", "/api/alerts", `{"symbol":"Y","op":">","right":1,"webhook":"http://127.0.0.1:1/"}`, "x-qt", "1"); w.Code != 403 {
		t.Errorf("a new alert with a webhook: %d %s", w.Code, w.Body)
	}
	b := alert(tablet.do(s, "POST", "/api/alerts", `{"symbol":"Y","op":">","right":1,"webhook":""}`, "x-qt", "1"))
	if b.Webhook != "" {
		t.Errorf("a new alert: %+v", b)
	}
	// TradingView's notify.webhook is the host's too.
	if w := tablet.do(s, "POST", "/api/alerts", `{"symbol":"Y","op":">","right":1,"notify":{"webhook":"http://127.0.0.1:1/"}}`, "x-qt", "1"); w.Code != 403 {
		t.Errorf("a new alert with notify's webhook: %d %s", w.Code, w.Body)
	}
	if w := tablet.do(s, "PATCH", "/api/alerts/"+a.ID, `{"notify":{"webhook":"http://127.0.0.1:1/","sound":"bell"}}`, "x-qt", "1"); w.Code != 403 {
		t.Errorf("notify's webhook in an edit: %d %s", w.Code, w.Body)
	}
	c := alert(host.do(s, "POST", "/api/alerts", `{"symbol":"Z","op":">","right":1,"notify":{"webhook":"`+hook+`","sound":"bell"}}`, "x-qt", "1"))
	if w := tablet.do(s, "GET", "/api/alerts", ""); strings.Contains(w.Body.String(), "hooks.example") {
		t.Errorf("notify's webhook on a paired browser: %s", w.Body)
	}
	if w := tablet.do(s, "PATCH", "/api/alerts/"+c.ID, `{"notify":{"webhook":"set on the host","sound":"chime"}}`, "x-qt", "1"); w.Code != 200 || strings.Count(saved(), hook) != 2 || !strings.Contains(saved(), `"chime"`) {
		t.Errorf("an edit of notify that leaves its webhook: %d %s; saved %s", w.Code, w.Body, saved())
	}
	// Nor how it is sent: plain text, or no notify at all, would change what the host's webhook gets.
	tablet.do(s, "PATCH", "/api/alerts/"+c.ID, `{"notify":{"plainText":true,"sound":"bell"}}`, "x-qt", "1")
	if strings.Contains(saved(), `"plainText":true`) {
		t.Errorf("a paired browser set plainText: %s", saved())
	}
	tablet.do(s, "PATCH", "/api/alerts/"+c.ID, `{"notify":null}`, "x-qt", "1")
	if strings.Count(saved(), hook) != 2 {
		t.Errorf("a paired browser's notify null dropped the webhook: %s", saved())
	}
	for _, id := range []string{a.ID, b.ID, c.ID} {
		if w := tablet.do(s, "DELETE", "/api/alerts/"+id, "", "x-qt", "1"); w.Code != 200 {
			t.Errorf("removing: %d %s", w.Code, w.Body)
		}
	}
}

// The host's test of a webhook sends one request, to the address it names, and says what came back.
func TestTheWebhookTestFollowsNoRedirect(t *testing.T) {
	s := accessServer(t)
	var asked []string
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.Path)
		if r.URL.Path == "/moved" {
			http.Redirect(w, r, "/new", http.StatusFound)
		}
	}))
	defer hook.Close()
	w := host.do(s, "POST", "/api/webhook-test", `{"url":"`+hook.URL+`/moved"}`, "x-qt", "1")
	if want := `{"ok":false,"redirectsTo":"` + hook.URL + `/new","status":302}`; strings.TrimSpace(w.Body.String()) != want {
		t.Errorf("%d %s, want %s", w.Code, w.Body, want)
	}
	if len(asked) != 1 || asked[0] != "POST /moved" {
		t.Errorf("it asked %q", asked)
	}
}

// Another machine's browser isn't told the folders of this one, in an answer or in an error.
func TestFoldersAreTheHosts(t *testing.T) {
	s := accessServer(t)
	s.cfg.Root = filepath.Dir(store.DataDir)
	tablet := pairedLaptop(t, s)
	if b := host.do(s, "GET", "/api/health", "").Body.String(); !strings.Contains(b, `"dataDir"`) || !strings.Contains(b, `"root"`) {
		t.Errorf("the host gets %s", b)
	}
	b := tablet.do(s, "GET", "/api/health", "").Body.String()
	if strings.Contains(b, `"dataDir"`) || strings.Contains(b, `"root"`) || strings.Contains(b, s.cfg.Root) || !strings.Contains(b, `"dataDirId"`) {
		t.Errorf("a paired browser gets %s", b)
	}
	failed := fmt.Errorf("open %s: permission denied", filepath.Join(store.DataDir, "alerts.json"))
	for _, c := range []*caller{&host, tablet} {
		r := httptest.NewRequest("GET", "http://"+c.host+"/", nil)
		r.RemoteAddr = c.addr
		w := httptest.NewRecorder()
		s.writeErr(w, r, failed)
		var answer struct{ Error string } // decoded: JSON writes a Windows path's backslashes twice
		if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil || answer.Error == "" {
			t.Fatalf("%v: %s", err, w.Body)
		}
		if told := strings.Contains(answer.Error, store.DataDir); told != (c == &host) {
			t.Errorf("%s: %s", c.addr, w.Body)
		}
	}
}

// Over HTTPS, also through a proxy, the pairing cookie is Secure and the browser keeps it for this host
// only. Pairing over plain HTTP beside it goes on working, and unpairing ends both.
func TestThePairingCookieOverHTTPS(t *testing.T) {
	s := accessServer(t)
	form := func(c *caller, path, scheme string) *httptest.ResponseRecorder {
		return c.do(s, "POST", path, "code="+code(t, s), "Content-Type", "application/x-www-form-urlencoded", "Origin", scheme+"://"+c.host)
	}
	l := laptop
	form(&l, "/pair", "https")
	if len(l.cookies) != 1 || !l.cookies[0].Secure || !strings.HasPrefix(l.cookies[0].Name, "__Host-") || l.cookies[0].Path != "/" || l.cookies[0].Domain != "" {
		t.Fatalf("over HTTPS: %v", l.cookies)
	}
	if w := l.do(s, "GET", "/api/health", ""); w.Code != 200 {
		t.Errorf("paired over HTTPS: %d", w.Code)
	}
	form(&l, "/pair", "http")
	if len(l.cookies) != 2 || l.cookies[1].Secure {
		t.Fatalf("over HTTP: %v", l.cookies)
	}
	plain := caller{addr: l.addr, host: l.host, cookies: l.cookies[1:]}
	if w := plain.do(s, "GET", "/api/health", ""); w.Code != 200 {
		t.Errorf("paired over HTTP: %d", w.Code)
	}
	both := l.cookies
	form(&l, "/pair/unpair", "https")
	if len(l.cookies) != 0 || len(s.Pairing().Browsers()) != 0 {
		t.Errorf("after unpairing: %v, %v", l.cookies, s.Pairing().Browsers())
	}
	old := caller{addr: l.addr, host: l.host, cookies: both}
	if w := old.do(s, "GET", "/api/health", ""); w.Code != 401 {
		t.Errorf("the cookies after unpairing: %d", w.Code)
	}
}

// ---------- connections ----------

// fakeConn is a connection from addr.
type fakeConn struct {
	net.Conn
	addr   string
	closed bool
}

func (c *fakeConn) RemoteAddr() net.Addr { return fakeAddr(c.addr) }
func (c *fakeConn) Close() error         { c.closed = true; return nil }

type fakeAddr string

func (fakeAddr) Network() string  { return "tcp" }
func (a fakeAddr) String() string { return string(a) }

// One address has maxConns connections, and a place is free again when one closes. Others and the host
// aren't concerned.
func TestConnectionsPerAddress(t *testing.T) {
	hs := accessServer(t).HTTPServer()
	open := func(addr string) *fakeConn {
		c := &fakeConn{addr: addr}
		hs.ConnState(c, http.StateNew)
		return c
	}
	var all []*fakeConn
	for i := range maxConns {
		c := open(fmt.Sprintf("192.168.1.20:%d", 1000+i))
		if c.closed {
			t.Fatalf("connection %d was closed", i+1)
		}
		all = append(all, c)
	}
	over := open("192.168.1.20:9999")
	if !over.closed {
		t.Error("one too many stayed open")
	}
	hs.ConnState(over, http.StateClosed)
	if open("192.168.1.21:1").closed {
		t.Error("another address was refused")
	}
	for i := range 2 * maxConns {
		if open(fmt.Sprintf("127.0.0.1:%d", i+1)).closed || open(fmt.Sprintf("[::1]:%d", i+1)).closed {
			t.Fatal("the host was refused")
		}
	}
	hs.ConnState(all[0], http.StateIdle)
	if c := open("192.168.1.20:9998"); !c.closed {
		t.Error("an idle connection freed a place")
	} else {
		hs.ConnState(c, http.StateClosed)
	}
	hs.ConnState(all[0], http.StateClosed)
	if open("192.168.1.20:9997").closed {
		t.Error("a closed connection kept its place")
	}
	for i := range maxConns + 1 { // one IPv6 network counts as one address
		if c := open(fmt.Sprintf("[2001:db8:1:2::%x]:1", i+1)); c.closed != (i == maxConns) {
			t.Fatalf("connection %d of a /64: closed is %v", i+1, c.closed)
		}
	}
}

// serveHTTP serves s as the app does, on a free loopback port.
func serveHTTP(t *testing.T, s *Server) (addr string, hs *http.Server) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	hs = s.HTTPServer()
	go hs.Serve(ln)
	t.Cleanup(func() { hs.Close() })
	return ln.Addr().String(), hs
}

// An idle connection and a form that never arrives end; a stream and an upload that takes its time don't.
func TestConnectionsThatWait(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the form's deadline")
	}
	s := accessServer(t)
	old := stallTime
	stallTime = 2 * time.Second
	t.Cleanup(func() { stallTime = old })
	addr, hs := serveHTTP(t, s)
	if hs.IdleTimeout <= 2*time.Minute || hs.IdleTimeout > 3*time.Minute || hs.ReadHeaderTimeout <= 0 || hs.ReadTimeout != 0 || hs.WriteTimeout != 0 {
		t.Errorf("%+v", hs)
	}
	tablet := pairedLaptop(t, s)
	dial := func(head string) (net.Conn, *bufio.Reader) {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		io.WriteString(c, head)
		return c, bufio.NewReader(c)
	}
	cookie := tablet.cookies[0].Name + "=" + tablet.cookies[0].Value
	// Paired, from beyond a proxy on this machine.
	in := "Host: pi.local\r\nX-Forwarded-For: 192.168.1.20\r\nx-qt: 1\r\nCookie: " + cookie + "\r\n"

	began := time.Now()
	_, form := dial("POST /pair HTTP/1.1\r\nHost: pi.local\r\nX-Forwarded-For: 192.168.1.9\r\nOrigin: http://pi.local\r\nContent-Type: application/x-www-form-urlencoded\r\nContent-Length: 40\r\n\r\ncode=")
	_, api := dial("POST /api/import/bars HTTP/1.1\r\nHost: pi.local\r\nX-Forwarded-For: 192.168.1.9\r\nContent-Length: 40\r\n\r\nx")
	_, name := dial("POST /api/state HTTP/1.1\r\nHost: other.example\r\nContent-Length: 40\r\n\r\nx")
	stream, events := dial("GET /api/events HTTP/1.1\r\n" + in + "\r\n")
	if line, err := events.ReadString('\n'); err != nil || !strings.Contains(line, "200") {
		t.Fatalf("the stream: %q %v", line, err)
	}

	// An upload that goes on for longer than stallTime in all, and one that stops.
	csv := "time,open,high,low,close,volume\n"
	for i := range 11 {
		csv += fmt.Sprintf("%d,1,2,0.5,1.5,10\n", 1700000000+86400*i)
	}
	slow, answer := dial(fmt.Sprintf("POST /api/import/bars?name=slow HTTP/1.1\r\n%sContent-Length: %d\r\n\r\n", in, len(csv)))
	for part := csv; part != ""; {
		n := min(len(csv)/5, len(part))
		io.WriteString(slow, part[:n])
		part = part[n:]
		time.Sleep(500 * time.Millisecond)
	}
	if line, err := answer.ReadString('\n'); err != nil || !strings.Contains(line, "200") {
		t.Errorf("the slow upload: %q %v", line, err)
	}
	stopped := time.Now()
	_, stalled := dial("POST /api/import/bars?name=stalled HTTP/1.1\r\n" + in + "Content-Length: 4000\r\n\r\ntime")
	time.Sleep(200 * time.Millisecond)
	if w := tablet.do(s, "POST", "/api/import/bars?name=second", csv, "x-qt", "1"); w.Code != 429 {
		t.Errorf("a second import at once: %d %s", w.Code, w.Body)
	}
	if line, err := stalled.ReadString('\n'); err != nil || !strings.Contains(line, "400") || time.Since(stopped) > 10*time.Second {
		t.Errorf("the stalled upload: %q %v after %v", line, err, time.Since(stopped))
	}
	if w := tablet.do(s, "POST", "/api/import/bars?name=second", csv, "x-qt", "1"); w.Code != 200 {
		t.Errorf("after it: %d %s", w.Code, w.Body)
	}

	for name, r := range map[string]*bufio.Reader{"the form": form, "an upload that isn't let in": api, "one to another name": name} {
		if _, err := io.ReadAll(r); err != nil && !strings.Contains(err.Error(), "reset") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if took := time.Since(began); took > doorTime+5*time.Second {
		t.Errorf("they ended after %v", took)
	}
	// The stream is older than every limit at the door and still brings what happens.
	time.Sleep(time.Until(began.Add(doorTime + time.Second)))
	s.Events().Broadcast("alert", map[string]string{"text": "still here"})
	stream.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		line, err := events.ReadString('\n')
		if err != nil {
			t.Fatalf("the stream: %v", err)
		}
		if strings.Contains(line, "still here") {
			break
		}
	}
}

// ---------- backtests and scans ----------

// A backtest and a scan take maxIndicators indicators and maxRules conditions.
func TestARunHasASize(t *testing.T) {
	s := accessServer(t)
	inds := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, `,"i%d":{"id":"sma","params":{"length":%d}}`, i, i+2)
		}
		return "{" + strings.TrimPrefix(b.String(), ",") + "}"
	}
	rule := `{"left":"close","op":">","right":"i1"}`
	rules := func(n int) string { return "[" + strings.TrimSuffix(strings.Repeat(rule+",", n), ",") + "]" }
	for name, tc := range map[string]struct {
		path, body string
		want       int
	}{
		"a full backtest":          {"/api/backtest", `{"symbol":"BTCUSDT","strategy":{"indicators":` + inds(maxIndicators) + `,"entryLong":` + rules(2) + `,"exitLong":[],"entryShort":[],"exitShort":[]}}`, 200},
		"an indicator too many":    {"/api/backtest", `{"symbol":"BTCUSDT","strategy":{"indicators":` + inds(maxIndicators+1) + `,"entryLong":` + rules(2) + `}}`, 400},
		"a condition too many":     {"/api/backtest", `{"symbol":"BTCUSDT","strategy":{"indicators":{},"entryLong":` + rules(maxRules) + `,"exitLong":` + rules(1) + `}}`, 400},
		"a full scan":              {"/api/scan", `{"symbols":["BTCUSDT"],"indicators":` + inds(maxIndicators) + `,"rules":` + rules(2) + `}`, 200},
		"a scan with one too many": {"/api/scan", `{"symbols":["BTCUSDT"],"indicators":` + inds(maxIndicators+1) + `,"rules":` + rules(2) + `}`, 400},
	} {
		if w := host.do(s, "POST", tc.path, tc.body, "x-qt", "1"); w.Code != tc.want {
			t.Errorf("%s: %d %.200s", name, w.Code, w.Body)
		}
	}
}

// Paired browsers' runs wait for one another, not the host for them, and one whose browser leaves ends.
func TestRunsWaitForRoom(t *testing.T) {
	s := accessServer(t)
	tablet := pairedLaptop(t, s)
	for range cap(heavy.paired) {
		heavy.paired <- struct{}{}
	}
	a := access{method: "POST", path: "/api/scan", body: `{"symbols":["BTCUSDT"],"rules":[{"left":"close","op":">","right":1}]}`}
	if got := a.ask(s, host); got != 200 {
		t.Errorf("the host: %d", got)
	}
	done := make(chan int)
	go func() { done <- a.ask(s, *tablet) }()
	select {
	case got := <-done:
		t.Errorf("a run had room: %d", got)
	case <-time.After(100 * time.Millisecond):
	}
	for range cap(heavy.paired) {
		<-heavy.paired
	}
	if got := <-done; got != 200 {
		t.Errorf("once there is room: %d", got)
	}
}

// A backtest and a scan end with the request that asked for them.
func TestARunEndsWithItsRequest(t *testing.T) {
	accessServer(t)
	for path, body := range map[string]string{
		"/api/backtest": `{"symbol":"BTCUSDT","strategy":{"indicators":{},"entryLong":[{"left":"close","op":">","right":1}],"exitLong":[],"entryShort":[],"exitShort":[]}}`,
		"/api/scan":     `{"symbols":["BTCUSDT"],"rules":[{"left":"close","op":">","right":1}]}`,
	} {
		ctx, leave := context.WithCancel(t.Context())
		defer leave()
		for _, want := range []int{200, 503} {
			r := httptest.NewRequestWithContext(ctx, "POST", "http://"+host.host+path, strings.NewReader(body))
			r.RemoteAddr = host.addr
			v, err := heavyRoute(map[string]func(context.Context, *backtest.Object) (any, error){"/api/backtest": Backtest, "/api/scan": Scan}[path])(r)
			got := 200
			var he *HTTPError
			if errors.As(err, &he) {
				got = he.Status
			}
			if got != want || (want == 200) != (v != nil) {
				t.Errorf("%s: %d %v", path, got, err)
			}
			leave()
		}
	}
}

// asked counts the requests that go out.
type asked struct {
	nothingThere
	n atomic.Int32
}

func (a *asked) RoundTrip(r *http.Request) (*http.Response, error) {
	a.n.Add(1)
	return a.nothingThere.RoundTrip(r)
}

// With QT_OFFLINE the probe asks no source, and says so for each.
func TestTheProbeStaysOffline(t *testing.T) {
	s := accessServer(t)
	out := &asked{}
	Online(t, out)
	httpx.Offline = true
	w := host.do(s, "GET", "/api/probe", "")
	if w.Code != 200 || out.n.Load() != 0 || !strings.Contains(w.Body.String(), "QT_OFFLINE") {
		t.Errorf("%d requests, %d %s", out.n.Load(), w.Code, w.Body)
	}
}

// A paired browser's run that took too long is told so in plain words.
func TestARunThatTookTooLong(t *testing.T) {
	s := accessServer(t)
	tablet := pairedLaptop(t, s)
	old := heavyTime
	heavyTime = time.Nanosecond
	t.Cleanup(func() { heavyTime = old })
	w := tablet.do(s, "POST", "/api/scan", `{"symbols":["BTCUSDT"],"rules":[{"left":"close","op":">","right":1}]}`, "x-qt", "1")
	if w.Code != 503 || !strings.Contains(w.Body.String(), "took longer") || strings.Contains(w.Body.String(), "context") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

// A paired browser's slow upload takes the place of other paired browsers' uploads, not of the host's.
func TestASlowUploadLeavesTheHostRoom(t *testing.T) {
	s := accessServer(t)
	tablet := pairedLaptop(t, s)
	csv := "time,open,high,low,close"
	for i := range 12 {
		csv += fmt.Sprintf("\n%d,1,2,0.5,1.5", 1_700_000_000+86400*i)
	}
	body, rest := io.Pipe()
	reading, done := make(chan struct{}), make(chan int)
	go func() {
		rest.Write([]byte(csv[:30]))
		close(reading)
	}()
	go func() {
		r := httptest.NewRequest("POST", "http://"+tablet.host+"/api/import/bars?name=slow", body)
		r.RemoteAddr, r.Host = tablet.addr, tablet.host
		r.Header.Set("x-qt", "1")
		for _, k := range tablet.cookies {
			r.AddCookie(k)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		done <- w.Code
	}()
	<-reading
	if w := host.do(s, "POST", "/api/import/bars?name=mine", csv, "x-qt", "1"); w.Code != 200 {
		t.Errorf("the host: %d %s", w.Code, w.Body)
	}
	if w := tablet.do(s, "POST", "/api/import/bars?name=two", csv, "x-qt", "1"); w.Code != 429 {
		t.Errorf("another paired upload: %d %s", w.Code, w.Body)
	}
	rest.Write([]byte(csv[30:]))
	rest.Close()
	if code := <-done; code != 200 {
		t.Errorf("the slow one: %d", code)
	}
	if w := tablet.do(s, "POST", "/api/import/bars?name=two", csv, "x-qt", "1"); w.Code != 200 {
		t.Errorf("after it: %d %s", w.Code, w.Body)
	}
}

// Each page's policy starts from this server only, and names where its styles and fonts come from.
func TestThePagesPolicies(t *testing.T) {
	s := accessServer(t)
	for page, also := range map[string][]string{
		"/classic": {"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com;", "font-src 'self' https://fonts.gstatic.com;"},
		"/app":     {"style-src 'self' 'unsafe-inline';"},
	} {
		csp := host.do(s, "GET", page, "").Header().Get("Content-Security-Policy")
		for _, want := range append(also, "default-src 'self';", "script-src 'self'", "object-src 'none';", "frame-ancestors 'none'") {
			if !strings.Contains(csp, want) {
				t.Errorf("%s: no %q in %q", page, want, csp)
			}
		}
	}
}

// A screen with a custom condition is a scan, and waits for room as one; one without takes no slot.
func TestACustomScreenWaitsForRoom(t *testing.T) {
	s := accessServer(t)
	tablet := pairedLaptop(t, s)
	for range cap(heavy.paired) {
		heavy.paired <- struct{}{}
	}
	plain := access{method: "POST", path: "/api/screen", body: `{"market":"crypto-pairs"}`}
	if got := plain.ask(s, *tablet); got != 200 {
		t.Errorf("a screen without a custom condition: %d", got)
	}
	custom := access{method: "POST", path: "/api/screen", body: `{"market":"crypto-pairs","filters":[{"rules":{"rules":[{"left":"close","op":">","right":1}]}}]}`}
	done := make(chan int)
	go func() { done <- custom.ask(s, *tablet) }()
	waited := true
	select {
	case got := <-done:
		t.Errorf("a custom screen had room: %d", got)
		waited = false
	case <-time.After(100 * time.Millisecond):
	}
	for range cap(heavy.paired) {
		<-heavy.paired
	}
	if got := 200; waited {
		if got = <-done; got != 200 {
			t.Errorf("once there is room: %d", got)
		}
	}
}
