package server_test

import (
	"net"
	"strings"
	"testing"

	"tradecraft/internal/server"
)

func TestListenTakesTheNextFreePort(t *testing.T) {
	ln, p, err := server.Listen("127.0.0.1", 0, 20)
	if err != nil || p == 0 {
		t.Fatalf("port 0: %d, %v", p, err)
	}
	defer ln.Close()
	if p == 65535 {
		t.Skip("the system gave the last port, which has none after it")
	}
	next, q, err := server.Listen("127.0.0.1", p, 20)
	if err != nil {
		t.Fatalf("from the busy port %d: %v", p, err)
	}
	defer next.Close()
	if q <= p || q > min(p+20, 65535) || next.Addr().(*net.TCPAddr).Port != q {
		t.Errorf("from the busy port %d it took %d (%v)", p, q, next.Addr())
	}
}

// Ports past 65535 aren't tried: from the last port with that one taken there is nothing to take.
func TestListenStopsAtTheLastPort(t *testing.T) {
	last, err := net.Listen("tcp", "127.0.0.1:65535")
	if err != nil {
		t.Skip("port 65535 is in use here")
	}
	defer last.Close()
	if ln, p, err := server.Listen("127.0.0.1", 65535, 20); err == nil {
		ln.Close()
		t.Fatalf("Listen took port %d", p)
	} else if !strings.Contains(err.Error(), "65535") {
		t.Errorf("the error %q isn't about port 65535", err)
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
