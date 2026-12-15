package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	headerTime = 10 * time.Second // for a request's headers
	// A connection may wait this long for its next request: longer than common proxies keep one, so that
	// none sends a request on a connection that is being closed.
	idleTime = 150 * time.Second
	// A caller that isn't let in yet sends its request in doorTime and takes the answer in doorReply.
	doorTime  = 10 * time.Second
	doorReply = 30 * time.Second
	// maxConns is the connections one address (an IPv6 /64) may have open. A browser opens 6 to a server,
	// for all its tabs together, so a household behind one address has room. Loopback has no limit: a
	// reverse proxy on this machine brings every visitor from there.
	maxConns = 128
)

// stallTime is how long an upload may send nothing. An upload that goes on may take as long as it needs.
var stallTime = 60 * time.Second

// HTTPServer is an HTTP server that answers for s, with the limits on connections that a server other
// machines reach should have. It has no limit on a whole request or answer, which would cut off a slow
// import or the event stream.
func (s *Server) HTTPServer() *http.Server {
	c := &conns{open: map[string]int{}}
	return &http.Server{Handler: s, ReadHeaderTimeout: headerTime, IdleTimeout: idleTime, ConnState: c.changed}
}

// conns counts the open connections by address.
type conns struct {
	mu   sync.Mutex
	open map[string]int
}

// changed is the http.Server's ConnState. It closes a connection that is one too many before anything is
// read from it.
func (c *conns) changed(conn net.Conn, state http.ConnState) {
	host, _, err := net.SplitHostPort(conn.RemoteAddr().String())
	if err != nil {
		return
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return
	}
	key := limitKey(host)
	c.mu.Lock()
	defer c.mu.Unlock()
	switch state {
	case http.StateNew:
		c.open[key]++
		if c.open[key] > maxConns {
			conn.Close() // StateClosed follows
		}
	case http.StateClosed, http.StateHijacked:
		if c.open[key]--; c.open[key] <= 0 {
			delete(c.open, key)
		}
	}
}

// atTheDoor gives a request that is not let in yet little time; letIn lifts that. A test's ResponseWriter
// has no deadlines, and needs none.
func atTheDoor(w http.ResponseWriter) {
	c := http.NewResponseController(w)
	c.SetReadDeadline(time.Now().Add(doorTime))
	c.SetWriteDeadline(time.Now().Add(doorReply))
}

// letIn lifts atTheDoor's limits, also those that an earlier request left on the connection. From here on
// the body may take its time, as long as it keeps coming and its browser stays paired.
func letIn(w http.ResponseWriter, r *http.Request) {
	c := http.NewResponseController(w)
	c.SetWriteDeadline(time.Time{})
	if r.Body == nil || r.Body == http.NoBody {
		c.SetReadDeadline(time.Time{})
		return
	}
	c.SetReadDeadline(time.Now().Add(stallTime))
	r.Body = &steadyBody{ReadCloser: r.Body, ctx: r.Context(), conn: c}
}

// steadyBody is a request's body that fails once nothing came for stallTime, or the request's context ended.
// The deadline stays until the whole body is there: the server reads what a handler left of it, and would
// wait for that without end.
type steadyBody struct {
	io.ReadCloser
	ctx  context.Context
	conn *http.ResponseController
}

func (b *steadyBody) Read(p []byte) (int, error) {
	if err := b.ctx.Err(); err != nil {
		b.conn.SetReadDeadline(time.Now())
		return 0, err
	}
	b.conn.SetReadDeadline(time.Now().Add(stallTime))
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		b.conn.SetReadDeadline(time.Time{}) // it would end the request while it is being answered
	}
	return n, err
}
