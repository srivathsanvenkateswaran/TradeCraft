//go:build !js

package live

import (
	"context"
	"net/http"
	"time"

	"github.com/coder/websocket"
)

// dialTimeout is how long Dial waits for a socket to open before the next host is tried.
const dialTimeout = 10 * time.Second

// HTTPClient is the client that Dial opens its sockets with, nil for the library's default. The desktop app
// sets it to httpx.Client, so that a socket takes the proxy that the data requests take (decision 18): this
// package doesn't import httpx itself, which the shell, that imports this one, may not be made of in a
// browser. It must be set before the first Dial.
var HTTPClient *http.Client

// Dial opens a WebSocket to url with github.com/coder/websocket, through HTTPClient. It isn't in a js
// build: the browser page brings its own WebSocket as a Conn.
func Dial(ctx context.Context, url string) (Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	c, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: HTTPClient})
	if err != nil {
		return nil, err
	}
	return wsConn{c}, nil
}

type wsConn struct{ c *websocket.Conn }

// Read returns the next text message. The library answers the server's pings while it reads.
func (w wsConn) Read(ctx context.Context) ([]byte, error) {
	for {
		typ, b, err := w.c.Read(ctx)
		if err != nil {
			return nil, err
		}
		if typ == websocket.MessageText {
			return b, nil
		}
	}
}

// Ping sends a ping and waits for the pong, which a Read under way reads: the feed always has one.
func (w wsConn) Ping(ctx context.Context) error { return w.c.Ping(ctx) }

// Close closes the socket without the close handshake, which would wait up to 5 s for a server that may
// be gone (the network that dropped is why the feed closes it).
func (w wsConn) Close() { w.c.CloseNow() }
