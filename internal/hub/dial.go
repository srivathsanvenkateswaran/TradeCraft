//go:build !js

package hub

import (
	"context"
	"net/http"

	"github.com/coder/websocket"

	"tradecraft/internal/httpx"
)

// Dial opens a WebSocket to url for Options.Dial, with the client of the data requests: a socket takes
// the saved proxy that they take, else the environment's (decision 18). h is sent with the handshake.
func Dial(ctx context.Context, url string, h http.Header) (Conn, error) {
	c, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: httpx.Client, HTTPHeader: h})
	if err != nil {
		return nil, err
	}
	return socket{c}, nil
}

type socket struct{ c *websocket.Conn }

// Read returns the next text message. The library answers the server's pings while it reads.
func (s socket) Read(ctx context.Context) ([]byte, error) {
	for {
		typ, b, err := s.c.Read(ctx)
		if err != nil {
			return nil, err
		}
		if typ == websocket.MessageText {
			return b, nil
		}
	}
}

func (s socket) Write(ctx context.Context, msg []byte) error {
	return s.c.Write(ctx, websocket.MessageText, msg)
}

// Ping sends a ping and waits for the pong, which a Read under way reads: the connection always has one.
func (s socket) Ping(ctx context.Context) error { return s.c.Ping(ctx) }

// Close closes the socket without the close handshake, which would wait up to 5 s for a server that may be
// gone.
func (s socket) Close() { s.c.CloseNow() }
