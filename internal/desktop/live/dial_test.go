//go:build !js

package live

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestDialReadsFromALocalServer(t *testing.T) {
	msgs := []string{kline1, kline2}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept: %v", err)
			return
		}
		defer c.CloseNow()
		if r.URL.Path != "/ws/btcusdt@kline_1h" {
			t.Errorf("the client asked for %s", r.URL.Path)
		}
		ctx := r.Context()
		c.Write(ctx, websocket.MessageBinary, []byte("not text")) // skipped: the streams send text
		for _, m := range msgs {
			if err := c.Write(ctx, websocket.MessageText, []byte(m)); err != nil {
				t.Errorf("write: %v", err)
				return
			}
		}
		c.Read(ctx) // until the client closes
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws/btcusdt@kline_1h")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, want := range msgs {
		got, err := c.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("read %s, want %s", got, want)
		}
	}
}

func TestDialFailsWithoutAServer(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	if c, err := Dial(context.Background(), "ws://"+addr+"/ws/btcusdt@kline_1h"); err == nil {
		c.Close()
		t.Fatal("Dial opened a socket with no server")
	}
}

// Close returns at once, without waiting for the server to answer the close.
func TestCloseDoesntWaitForTheServer(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		<-block // reads nothing, so a close handshake would never be answered
	}))
	defer srv.Close()
	defer close(block)

	c, err := Dial(context.Background(), "ws"+strings.TrimPrefix(srv.URL, "http"))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	c.Close()
	if d := time.Since(start); d > time.Second {
		t.Errorf("Close took %v", d)
	}
}

// Dial's sockets answer the feed's ping: the pong comes from a server that reads, while the client reads
// too; a server that reads nothing gives none.
func TestDialsSocketsPing(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		if r.URL.Path == "/deaf" {
			<-block
			return
		}
		c.Read(r.Context()) // answers pings until the client closes
	}))
	defer srv.Close()
	defer close(block)

	ping := func(path string) error {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		c, err := Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+path)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		go c.Read(ctx) // the feed's reader, which reads the pong
		p, ok := c.(Pinger)
		if !ok {
			t.Fatal("Dial's socket isn't a Pinger")
		}
		return p.Ping(ctx)
	}
	if err := ping("/ws"); err != nil {
		t.Errorf("a server that reads didn't answer the ping: %v", err)
	}
	if err := ping("/deaf"); err == nil {
		t.Error("a server that reads nothing answered the ping")
	}
}

// Dial opens its socket with HTTPClient, which is how the desktop app gives it the proxy of the data requests
// (cmd/tradecraft-desktop, httpx.SetProxy): the proxy is asked for the socket's address.
func TestDialGoesThroughTheClient(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.String())
		mu.Unlock()
		http.Error(w, "no sockets here", http.StatusBadGateway)
	}))
	defer proxy.Close()
	pu, _ := url.Parse(proxy.URL)
	HTTPClient = &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(pu)}}
	defer func() { HTTPClient = nil }()

	if c, err := Dial(context.Background(), "ws://stream.example.test/ws/btcusdt@kline_1h"); err == nil {
		c.Close()
		t.Fatal("the proxy refused the socket and Dial opened it")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || asked[0] != "http://stream.example.test/ws/btcusdt@kline_1h" {
		t.Errorf("the proxy was asked for %v", asked)
	}
}
