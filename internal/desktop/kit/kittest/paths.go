package kittest

import (
	"encoding/binary"
	"reflect"
	"unsafe"

	"gioui.org/op"
)

// Paths counts the paths that a frame gives Gio's renderer for the first time, which it then builds a vertex
// buffer for, and frees the frame after one in which they are no longer drawn (Gio v0.10.3, gpu.go: a path's
// buffer is kept under the op list it is in, its place there and the list's version, which Reset changes).
// A path recorded into the frame's own ops is a new one in every frame. One in an op list that the chart or
// the shaper keeps, and that the frame before reached as well, unchanged, is not.
//
// It reads Gio's op lists the way Gio's own reader does, so it is for Gio v0.10.3; Frame fails on lists it
// can't read to their end.
type Paths struct {
	seen map[unsafe.Pointer]listState // the op lists the last frame reached
}

// listState is what an op list was when a frame reached it.
type listState struct {
	version uint32
	size    int // the bytes of ops it had
}

// The op types of Gio v0.10.3 (internal/ops/ops.go) that Paths has to know, and the length and number of
// references of each.
const (
	opMacro = 200 + iota
	opCall
	opAux = 200 + 17
)

var opSizes = [0x100]struct{ size, refs int }{
	200: {1 + 4 + 4, 0},         // Macro
	201: {1 + 4 + 4 + 4 + 4, 1}, // Call
	202: {1, 0},                 // Defer
	203: {1 + 1 + 4*6, 0},       // Transform
	204: {1, 0},                 // PopTransform
	205: {1 + 4, 0},             // PushOpacity
	206: {1, 0},                 // PopOpacity
	207: {1 + 1, 2},             // Image
	208: {1, 0},                 // Paint
	209: {1 + 4, 0},             // Color
	210: {1 + 8*2 + 4*2, 0},     // LinearGradient
	211: {1, 0},                 // Pass
	212: {1, 0},                 // PopPass
	213: {1, 1},                 // Input
	214: {1 + 1, 1},             // KeyInputHint
	215: {1 + 4, 0},             // Save
	216: {1 + 4, 0},             // Load
	217: {1, 0},                 // Aux: the rest of its macro
	218: {1 + 4*4 + 1 + 1, 0},   // Clip
	219: {1, 0},                 // PopClip
	220: {2, 0},                 // Cursor
	221: {8 + 1, 0},             // Path
	222: {1 + 4, 0},             // Stroke
	223: {1, 1},                 // SemanticLabel
	224: {1, 1},                 // SemanticDesc
	225: {2, 0},                 // SemanticClass
	226: {2, 0},                 // SemanticSelected
	227: {2, 0},                 // SemanticEnabled
	228: {1 + 1, 0},             // ActionInput
}

// Frame is how many paths the frame whose ops are o draws for the first time, by what the frame before that
// Frame was given reached. The first frame's are all new.
func (p *Paths) Frame(t interface {
	Helper()
	Fatalf(string, ...any)
}, o *op.Ops) int {
	t.Helper()
	reached := map[unsafe.Pointer]listState{}
	n := 0
	var walk func(list reflect.Value)
	walk = func(list reflect.Value) {
		ptr := list.UnsafePointer()
		if _, ok := reached[ptr]; ok {
			return
		}
		v := list.Elem()
		data, refs := v.FieldByName("data").Bytes(), v.FieldByName("refs")
		st := listState{version: uint32(v.FieldByName("version").Uint()), size: len(data)}
		reached[ptr] = st
		from := 0 // the paths from here on are new
		if last, ok := p.seen[ptr]; ok && last.version == st.version && last.size <= st.size {
			from = last.size
		}
		var ends []int // the ends of the macros the reader is in
		ref := 0
		for pc := 0; pc < len(data); {
			for len(ends) > 0 && pc >= ends[len(ends)-1] {
				ends = ends[:len(ends)-1]
			}
			typ := data[pc]
			sz := opSizes[typ]
			if sz.size == 0 {
				t.Fatalf("an op of type %d at %d of %d bytes: not Gio v0.10.3's", typ, pc, len(data))
			}
			size := sz.size
			switch typ {
			case opMacro:
				ends = append(ends, int(binary.LittleEndian.Uint32(data[pc+1:])))
			case opAux:
				if len(ends) == 0 {
					t.Fatalf("an aux op outside a macro at %d", pc)
				}
				size = ends[len(ends)-1] - pc
				if pc >= from {
					n++
				}
			case opCall:
				if r := refs.Index(ref).Elem(); r.Type() == list.Type() {
					walk(r)
				}
			}
			pc += size
			ref += sz.refs
		}
	}
	walk(reflect.ValueOf(&o.Internal))
	p.seen = reached
	return n
}
