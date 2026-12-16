//go:build js && wasm

package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"sync"
	"syscall/js"
	"time"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/desktop/sounds"
	"tradecraft/internal/webclient"
)

// pageNotifier is the page's Notifier: our sounds through Web Audio, rendered from the same tables as the
// desktop's, and the browser's Notification API. A browser plays nothing before the page's first click or
// key, so the first sound waits for it and a toast says so once (webclient.SoundGate).
//
// It previews for the dialogs. About an event it notifies only when the page's host has no desktop
// process that does, or the page is on another machine (webclient.PageNotifies); the alerts' and the
// trading panel's pull requests call Event from the event stream.
type pageNotifier struct {
	say    func(text string) // a toast
	client *webclient.Client
	host   string // location.host
	asks   sync.Once

	mu      sync.Mutex
	gate    webclient.SoundGate
	waiting shell.Notification // the sound the gate holds
	audio   js.Value           // the AudioContext, made at the first sound
	source  js.Value           // the sound that plays
	self    bool               // the page notifies about events itself, once the host was asked
	allowed webclient.NotifyGate
}

// newPageNotifier makes the notifier and listens for the page's first gesture.
func newPageNotifier(window js.Value, client *webclient.Client, say func(string)) *pageNotifier {
	n := &pageNotifier{say: say, client: client}
	if loc := window.Get("location"); loc.Type() == js.TypeObject {
		n.host = text(loc.Get("host"))
	}
	if window.Get("addEventListener").Type() == js.TypeFunction {
		for _, ev := range []string{"pointerdown", "keydown"} {
			listenTo(window, ev, func(js.Value) { n.gesture() })
		}
	}
	return n
}

// selfNotifies is whether the page tells about events itself. The host is asked once, at the first event:
// until then a page asks nothing more of its server than it did.
func (n *pageNotifier) selfNotifies() bool {
	n.asks.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		raw := []byte("{}")
		if h, err := n.client.Health(ctx); err == nil {
			raw, _ = json.Marshal(map[string]bool{"notifies": h.Notifies})
		}
		self := webclient.PageNotifies(raw, n.host)
		n.mu.Lock()
		n.self = self
		n.mu.Unlock()
	})
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.self
}

// Sounds is the sounds' names.
func (n *pageNotifier) Sounds() []string { return sounds.Names }

// Preview plays what a dialog's row would, and shows the browser's notification when it asks for one.
func (n *pageNotifier) Preview(p shell.Notification) {
	if p.Sound != "" {
		n.mu.Lock()
		now, say := n.gate.Play(p.Sound)
		if !now {
			n.waiting = p
		}
		n.mu.Unlock()
		if say != "" && n.say != nil {
			n.say(say)
		}
		if now {
			n.play(p)
		}
	}
	if p.OS {
		n.notify(p.Title, p.Body)
	}
}

// Event tells about an alert fire or an execution, when the page is the one to tell. It asks the host
// the first time, so it is called on a goroutine that may wait.
func (n *pageNotifier) Event(p shell.Notification) {
	if n.selfNotifies() {
		p.OS = true
		n.Preview(p)
	}
}

// gesture is the page's click or key: the sound that waited plays.
func (n *pageNotifier) gesture() {
	n.mu.Lock()
	name := n.gate.Gesture()
	p := n.waiting
	n.waiting = shell.Notification{}
	n.mu.Unlock()
	if name != "" {
		n.play(p)
	}
}

// play renders the sound and plays it, in place of the one that plays.
func (n *pageNotifier) play(p shell.Notification) {
	defer func() { recover() }() // a browser without Web Audio plays nothing
	pcm := sounds.PCM(p.Sound, p.Volume, p.SoundSecs)
	if len(pcm) == 0 {
		return
	}
	n.StopSound()
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.audio.Truthy() {
		ctor := js.Global().Get("AudioContext")
		if !ctor.Truthy() {
			ctor = js.Global().Get("webkitAudioContext")
		}
		if !ctor.Truthy() {
			return
		}
		n.audio = ctor.New()
	}
	buf := n.audio.Call("createBuffer", 1, len(pcm), sounds.Rate)
	// The samples go over in one copy: a call for each would be over a million for a minute's sound.
	raw := make([]byte, 4*len(pcm))
	for i, v := range pcm {
		binary.LittleEndian.PutUint32(raw[4*i:], math.Float32bits(float32(v)/32768))
	}
	bytes := js.Global().Get("Uint8Array").New(len(raw))
	js.CopyBytesToJS(bytes, raw)
	buf.Call("copyToChannel", js.Global().Get("Float32Array").New(bytes.Get("buffer")), 0)
	src := n.audio.Call("createBufferSource")
	src.Set("buffer", buf)
	src.Call("connect", n.audio.Get("destination"))
	src.Call("start")
	n.source = src
}

// StopSound ends the sound that plays.
func (n *pageNotifier) StopSound() {
	defer func() { recover() }() // a source that has ended
	n.mu.Lock()
	src := n.source
	n.source = js.Value{}
	n.mu.Unlock()
	if src.Truthy() {
		src.Call("stop")
	}
}

// notify shows the browser's notification, asking for the permission the first time one is wanted. A
// browser that blocks it is said once, in a toast, with how to allow it; nothing asks again
// (webclient.NotifyGate).
func (n *pageNotifier) notify(title, body string) {
	defer func() { recover() }() // a browser without the Notification API
	ctor := js.Global().Get("Notification")
	permission := ""
	if ctor.Truthy() {
		permission = text(ctor.Get("permission"))
	}
	show := func() { ctor.New(title, map[string]any{"body": body}) }
	n.mu.Lock()
	now, ask, say := n.allowed.Want(permission)
	n.mu.Unlock()
	n.tell(say)
	switch {
	case now:
		show()
	case ask:
		var then js.Func
		then = js.FuncOf(func(_ js.Value, args []js.Value) any {
			defer then.Release()
			answer := ""
			if len(args) > 0 {
				answer = text(args[0])
			}
			n.mu.Lock()
			now, say := n.allowed.Answered(answer)
			n.mu.Unlock()
			n.tell(say)
			if now {
				show()
			}
			return nil
		})
		ctor.Call("requestPermission").Call("then", then)
	}
}

// tell says text in a toast, unless it is "".
func (n *pageNotifier) tell(text string) {
	if text != "" && n.say != nil {
		n.say(text)
	}
}
