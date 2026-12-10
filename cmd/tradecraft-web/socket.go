//go:build js && wasm

package main

import (
	"context"
	"errors"
	"syscall/js"
	"time"

	"tradecraft/internal/desktop/live"
)

// dialTimeout is how long dial waits for a socket to open, as the desktop's live.Dial does.
const dialTimeout = 10 * time.Second

// errSocketClosed is what Read returns once the socket has closed.
var errSocketClosed = errors.New("the socket is closed")

// socket is a live.Conn on the browser's WebSocket. The browser answers the server's pings itself, and has
// no ping of its own to send, so it is no live.Pinger: its feed takes a silent socket for dead.
type socket struct {
	ws     js.Value
	events []string // what funcs listen for, in their order
	funcs  []js.Func

	// The browser's callbacks put the messages in queue and never wait. more has a token when Read
	// should look: a message came, or the socket closed. Only one goroutine runs at a time in a page, and
	// none of this waits while it reads or changes the fields, so they need no lock.
	queue  [][]byte
	closed bool
	more   chan struct{}
}

// dial opens a WebSocket to url. It is webclient.Client's Dial.
func dial(ctx context.Context, url string) (conn live.Conn, err error) {
	defer func() {
		// The constructor throws for an address it won't open, which arrives here as a panic.
		if p := recover(); p != nil {
			conn, err = nil, errors.New("the browser didn't open the socket")
		}
	}()
	s := &socket{more: make(chan struct{}, 1)}
	opened := make(chan struct{}, 1)
	s.ws = js.Global().Get("WebSocket").New(url)
	s.on("open", func(js.Value) { signal(opened) })
	s.on("message", func(e js.Value) {
		if d := e.Get("data"); d.Type() == js.TypeString { // a text message; the feeds have no other
			s.queue = append(s.queue, []byte(d.String()))
			signal(s.more)
		}
	})
	// An error is followed by a close, which is what ends the reads.
	s.on("close", func(js.Value) {
		s.closed = true
		signal(s.more)
	})
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	select {
	case <-opened:
		return s, nil
	case <-s.more: // closed before it opened
		s.Close()
		return nil, errors.New("the socket didn't open")
	case <-ctx.Done():
		s.Close()
		return nil, ctx.Err()
	}
}

// on listens for an event of the socket's.
func (s *socket) on(event string, fn func(e js.Value)) {
	f := js.FuncOf(func(_ js.Value, args []js.Value) any {
		fn(args[0])
		return nil
	})
	s.events, s.funcs = append(s.events, event), append(s.funcs, f)
	s.ws.Call("addEventListener", event, f)
}

// signal puts a token in c unless it has one.
func signal(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// Read returns the next text message, in the order they came. Once the socket has closed, and the
// messages from before are read, it returns an error.
func (s *socket) Read(ctx context.Context) ([]byte, error) {
	for {
		if len(s.queue) > 0 {
			msg := s.queue[0]
			s.queue[0] = nil
			s.queue = s.queue[1:]
			return msg, nil
		}
		if s.closed {
			signal(s.more) // for a second reader
			return nil, errSocketClosed
		}
		select {
		case <-s.more:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// Close closes the socket and returns at once. The browser tells no more of it: a Read under way returns
// an error.
func (s *socket) Close() {
	if s.funcs == nil {
		return
	}
	for i, f := range s.funcs {
		s.ws.Call("removeEventListener", s.events[i], f)
		f.Release()
	}
	s.funcs = nil
	func() {
		defer func() { recover() }() // close throws on a socket in some states of some browsers
		s.ws.Call("close")
	}()
	s.closed = true
	signal(s.more)
}
