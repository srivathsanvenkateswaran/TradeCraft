//go:build js && wasm

package main

import (
	"context"
	"errors"
	"strings"
	"syscall/js"
)

// pageFiles is the page's shell.Files: a file is chosen through a file input, and a save is a download.
type pageFiles struct{}

// maxOpenBytes is the largest file the page reads: it is copied whole into the program's memory, and a
// file of gigabytes would run the page out of it. A CSV of bars or signals is far smaller.
const maxOpenBytes = 64 << 20

// Open shows the browser's file dialog for a file with one of exts and reads the one chosen. It waits for
// the choice, so the shell calls it on a goroutine of its own. A dialog that is dismissed gives no event
// in every browser: the wait ends with ctx.
func (pageFiles) Open(ctx context.Context, exts []string) (string, []byte, error) {
	doc := js.Global().Get("document")
	input := doc.Call("createElement", "input")
	input.Set("type", "file")
	input.Set("accept", strings.Join(exts, ","))
	type result struct {
		name string
		data []byte
		err  error
	}
	done := make(chan result, 1)
	var funcs []js.Func
	on := func(target js.Value, event string, fn func(args []js.Value)) {
		f := js.FuncOf(func(_ js.Value, args []js.Value) any { fn(args); return nil })
		funcs = append(funcs, f)
		target.Call("addEventListener", event, f)
	}
	send := func(r result) {
		select {
		case done <- r:
		default:
		}
	}
	on(input, "cancel", func([]js.Value) { send(result{err: errors.New("no file was chosen")}) })
	on(input, "change", func([]js.Value) {
		files := input.Get("files")
		if files.Length() == 0 {
			send(result{err: errors.New("no file was chosen")})
			return
		}
		file := files.Index(0)
		if size := file.Get("size"); size.Type() == js.TypeNumber && size.Float() > maxOpenBytes {
			send(result{err: errors.New("that file is larger than 64 MB, which is more than the page can read")})
			return
		}
		then := js.FuncOf(func(_ js.Value, args []js.Value) any {
			bytes := js.Global().Get("Uint8Array").New(args[0])
			data := make([]byte, bytes.Length())
			js.CopyBytesToGo(data, bytes)
			send(result{name: text(file.Get("name")), data: data})
			return nil
		})
		fail := js.FuncOf(func(_ js.Value, args []js.Value) any {
			send(result{err: errors.New(errorText(args[0]))})
			return nil
		})
		funcs = append(funcs, then, fail)
		file.Call("arrayBuffer").Call("then", then, fail)
	})
	input.Call("click")
	defer func() {
		for _, f := range funcs {
			f.Release()
		}
	}()
	select {
	case r := <-done:
		return r.name, r.data, r.err
	case <-ctx.Done():
		return "", nil, ctx.Err()
	}
}

// Save has the browser download data as name, and returns the name: where it goes is the browser's.
func (pageFiles) Save(_ context.Context, name string, data []byte) (string, error) {
	bytes := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(bytes, data)
	blob := js.Global().Get("Blob").New(js.ValueOf([]any{bytes}), map[string]any{"type": "application/octet-stream"})
	url := js.Global().Get("URL").Call("createObjectURL", blob)
	doc := js.Global().Get("document")
	a := doc.Call("createElement", "a")
	a.Set("href", url)
	a.Set("download", name)
	doc.Get("body").Call("appendChild", a)
	a.Call("click")
	a.Call("remove")
	js.Global().Get("URL").Call("revokeObjectURL", url)
	return name, nil
}
