package server_test

import (
	"net"
	"testing"

	"tradecraft/internal/server"
)

func TestListenTakesTheNextFreePort(t *testing.T) {
	ln, p, err := server.Listen("127.0.0.1", 0, 20)
	if err != nil || p == 0 {
		t.Fatalf("port 0: %d, %v", p, err)
	}
	defer ln.Close()
	next, q, err := server.Listen("127.0.0.1", p, 20)
	if err != nil {
		t.Fatalf("from the busy port %d: %v", p, err)
	}
	defer next.Close()
	if q <= p || q > p+20 || next.Addr().(*net.TCPAddr).Port != q {
		t.Errorf("from the busy port %d it took %d (%v)", p, q, next.Addr())
	}
}

func TestLocalURL(t *testing.T) {
	for host, want := range map[string]string{
		"127.0.0.1": "http://127.0.0.1:3790",
		"0.0.0.0":   "http://127.0.0.1:3790",
		"":          "http://127.0.0.1:3790",
		"::":        "http://127.0.0.1:3790",
		"[::]":      "http://127.0.0.1:3790",
		"::1":       "http://[::1]:3790",
		"localhost": "http://localhost:3790",
	} {
		if got := server.LocalURL(host, 3790); got != want {
			t.Errorf("%q: %s, want %s", host, got, want)
		}
	}
}
