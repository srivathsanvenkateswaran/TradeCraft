package server_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/server"
)

type event = struct{ Type, Data string }

// events reads the server's /api/events stream until the test ends and returns what arrived. The stream
// is in the hub when events returns, so nothing that happens after it is missed. The channel is closed
// when the stream ends.
func events(t *testing.T, srv *httptest.Server, client ...string) <-chan event {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	path := "/api/events"
	if len(client) > 0 { // the stream of the page with this id
		path += "?client=" + client[0]
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+path, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	out, done := make(chan event, 100), make(chan struct{})
	go func() {
		defer close(done)
		defer close(out)
		defer res.Body.Close()
		for r := bufio.NewReader(res.Body); ; {
			e, err := readEvent(r)
			if err != nil {
				return
			}
			select {
			case out <- e:
			case <-ctx.Done():
				return
			}
		}
	}()
	t.Cleanup(func() { cancel(); <-done })
	return out
}

// readEvent is the next event of a stream, without its comments and retry times.
func readEvent(r *bufio.Reader) (e event, err error) {
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return e, err
		}
		line = strings.TrimSuffix(line, "\n")
		if v, ok := strings.CutPrefix(line, "event: "); ok {
			e.Type = v
		} else if v, ok := strings.CutPrefix(line, "data: "); ok {
			e.Data = v
		} else if line == "" && e.Type != "" {
			return e, nil
		}
	}
}

// next is the next event, or a failure after 2 s.
func next(t *testing.T, ev <-chan event) event {
	t.Helper()
	select {
	case e, ok := <-ev:
		if !ok {
			t.Fatal("the stream ended")
		}
		return e
	case <-time.After(2 * time.Second):
		t.Fatal("no event came")
	}
	panic("not reached")
}

// A client that doesn't read for so long that it would miss an event gets what was in line for it, and
// then the end of its stream: it connects again and asks for what it shows, which it wouldn't after a gap.
func TestAStreamHasNoGaps(t *testing.T) {
	h := server.NewEvents()
	srv := httptest.NewServer(h)
	defer srv.Close()
	res, err := (&http.Client{Timeout: 20 * time.Second}).Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	const sent = 2000
	for i := range sent {
		h.Broadcast("n", fmt.Sprint(i, strings.Repeat(" ", 20_000)))
	}
	n := 0
	for r := bufio.NewReader(res.Body); ; n++ {
		e, err := readEvent(r)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(e.Data, fmt.Sprintf(`"%d `, n)) {
			t.Fatalf("event %d is %.10s", n, e.Data)
		}
	}
	if n == 0 || n == sent {
		t.Errorf("%d of %d events came", n, sent)
	}
}

func TestEventsClose(t *testing.T) {
	h := server.NewEvents()
	srv := httptest.NewServer(h)
	defer srv.Close()
	client := &http.Client{Timeout: 5 * time.Second}
	open := func() io.ReadCloser {
		t.Helper()
		res, err := client.Get(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		return res.Body
	}
	before := open()
	h.Close()
	h.Close()
	for name, body := range map[string]io.ReadCloser{"open before": before, "opened after": open()} {
		if _, err := io.ReadAll(body); err != nil {
			t.Errorf("a stream %s Close didn't end: %v", name, err)
		}
		body.Close()
	}
}
