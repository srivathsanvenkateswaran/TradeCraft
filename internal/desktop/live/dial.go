//go:build !js

package live

import (
	"context"
	"time"

	"github.com/coder/websocket"
)

// dialTimeout is how long Dial waits for a socket to open before the next host is tried.
const dialTimeout = 10 * time.Second

// Dial opens a WebSocket to url with github.com/coder/websocket. It isn't in a js build: the browser
// page brings its own WebSocket as a Conn.
func Dial(ctx context.Context, url string) (Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	c, _, err := websocket.Dial(ctx, url, nil)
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
