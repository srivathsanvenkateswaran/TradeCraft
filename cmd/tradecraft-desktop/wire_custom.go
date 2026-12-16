package main

import (
	"context"
	"slices"
	"sync"
	"time"

	"tradecraft/internal/desktop/shell"
)

// The indicator editor's files: the server's own custom folder, in this process, so that what the editor
// saves is registered here and the pages hear of it (internal/server/custom_host.go). The folder watches
// nothing: while an editor listens, the files' times are looked at every customLook, and a file that
// another program wrote is loaded and told as a save is (P: the plan's 2 s).

func init() {
	addWiring(func(c *shell.Config, d *desktop, _ *deskTab) {
		if d.srv != nil && d.srv.CustomDir() != "" {
			c.Custom = customOf(d)
		}
	})
}

// customLook is how often the folder is looked at while an editor is open.
var customLook = 2 * time.Second

// deskCustom is the shell's Custom on the process's server.
type deskCustom struct {
	d *desktop

	mu        sync.Mutex
	listeners map[int]func(name string)
	next      int
	stop      chan struct{} // closes the look's goroutine; nil while nobody listens
}

var deskCustoms sync.Map // *desktop to *deskCustom: one for the process's every shell

func customOf(d *desktop) *deskCustom {
	if v, ok := deskCustoms.Load(d); ok {
		return v.(*deskCustom)
	}
	v, _ := deskCustoms.LoadOrStore(d, &deskCustom{d: d, listeners: map[int]func(string){}})
	return v.(*deskCustom)
}

// customListeners is how many editors listen for changes on disk.
func customListeners(d *desktop) int {
	c := customOf(d)
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.listeners)
}

func (c *deskCustom) List(context.Context) ([]string, error) {
	list, err := c.d.srv.CustomList()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(list))
	for _, e := range list {
		names = append(names, e.File)
	}
	slices.Sort(names)
	return names, nil
}

func (c *deskCustom) Read(_ context.Context, name string) (string, error) {
	return c.d.srv.CustomRead(name)
}

func (c *deskCustom) Save(_ context.Context, name, code string) error {
	_, err := c.d.srv.CustomSave(name, code)
	return err
}

func (c *deskCustom) Delete(_ context.Context, name string) error { return c.d.srv.CustomRemove(name) }

// Changed has fn called with each file that another program wrote, added or took away, until stop. The
// first listener starts the look and the last one's stop ends it.
func (c *deskCustom) Changed(fn func(name string)) (stop func()) {
	c.mu.Lock()
	id := c.next
	c.next++
	c.listeners[id] = fn
	if c.stop == nil {
		c.stop = make(chan struct{})
		go c.look(c.stop)
	}
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.listeners, id)
		if len(c.listeners) == 0 && c.stop != nil {
			close(c.stop)
			c.stop = nil
		}
	}
}

// look looks at the folder every customLook until stop closes.
func (c *deskCustom) look(stop chan struct{}) {
	t := time.NewTicker(customLook)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		names := c.d.srv.CustomRefresh()
		if len(names) == 0 {
			continue
		}
		c.mu.Lock()
		fns := make([]func(string), 0, len(c.listeners))
		for _, fn := range c.listeners {
			fns = append(fns, fn)
		}
		c.mu.Unlock()
		for _, name := range names {
			for _, fn := range fns {
				fn(name)
			}
		}
	}
}
