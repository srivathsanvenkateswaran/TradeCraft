package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"testing"
)

// packedSize is the bytes that a layout and its copies take in a PATCH.
func packedSize(layout string, copies ...string) (size int, packed json.RawMessage, from []json.RawMessage) {
	packed, from = PackLayout(json.RawMessage(layout), raws(copies...))
	size = len(packed)
	for _, c := range from {
		size += len(c)
	}
	return size, packed, from
}

// What a layout's copies cost in a PATCH, beside the layout: next to nothing. A layout of 400 drawings is
// 57 KB, which a page that is being closed can just send, and each whole copy would be as much again.
func TestALayoutsCopiesCostLittle(t *testing.T) {
	const others = `"layout":"s","panes":[{"symbol":"A1","tf":"1h","drawings":[` + `{"id":"own","type":"hline","price":1.5}` + `]}],"active":0`
	list := drawnList("d", 400)
	whole := func(name, drawings, more string) string {
		return `{"name":"` + name + `",` + others + `,"drawings":{"A1":[` + drawings + `],"B1":[` + drawnList("b", 50) + `]}` + more + `}`
	}
	base := whole("a", list, "")
	// A new name: the name twice, and nothing else.
	if size, packed, from := packedSize(whole("b", list, ""), base); size > 100 {
		t.Errorf("a new name takes %d bytes: %s with %s", size, packed, from)
	}
	// One more drawing: its symbol's list once, and the copy's as one run of it.
	more := whole("a", list+","+drawnList("n", 1), "")
	size, packed, from := packedSize(more, base)
	if limit := len(list) + 400; size > limit {
		t.Errorf("one more drawing takes %d bytes, more than %d", size, limit)
	}
	if !strings.Contains(string(from[0]), `"A1":[{"same":[0,400]}]`) || strings.Contains(string(packed), `"B1"`) {
		t.Errorf("the copy is %s", from[0])
	}
	// One erased in the middle and one recoloured: two runs around them.
	edited := strings.Replace(strings.Replace(list, drawnList("d", 8)[len(drawnList("d", 7))+1:]+",", "", 1), `{"id":"d0000100","type":"trend","points":[{"time":1717200000,"price":67000.5},{"time":1719792000,"price":71000}],"color":"#2962ff"`, `{"id":"d0000100","type":"trend","points":[{"time":1717200000,"price":67000.5},{"time":1719792000,"price":71000}],"color":"#ff0000"`, 1)
	if edited == list || strings.Contains(edited, "d0000007") {
		t.Fatal("the list wasn't edited")
	}
	size, _, from = packedSize(whole("a", edited, ""), base)
	if limit := len(list) + 1000; size > limit {
		t.Errorf("an erased and a recoloured drawing take %d bytes, more than %d: %.300s", size, limit, from[0])
	}
	// Several copies, as after PATCHes that got no answer, each cost as little.
	size, _, _ = packedSize(more, base, whole("x", list, ""), whole("y", list+","+drawnList("n", 1), ""))
	if limit := len(list) + 1200; size > limit {
		t.Errorf("one more drawing with three copies takes %d bytes, more than %d", size, limit)
	}
	// With a draft, which has the drawings a second time, the copies cost little more than without them.
	draft := `,"draft":{` + others + `,"drawings":{"A1":[` + list + "," + drawnList("n", 1) + `],"B1":[` + drawnList("b", 50) + `]}}`
	drafted := whole("a", list, draft)
	size, _, _ = packedSize(drafted, base)
	if limit := len(drafted) + 600; size > limit {
		t.Errorf("a layout with a draft takes %d bytes with its copy, more than %d: the layout alone is %d", size, limit, len(drafted))
	}
	// A layout that the sender made goes whole, with null for what it is an edit of.
	if size, packed, from := packedSize(base, `null`); size != len(base)+4 || string(from[0]) != "null" || string(packed) != base {
		t.Errorf("a new layout is packed: %d bytes", size)
	}
}

// The copies are put back as they were, and a list that could be read as a run isn't written as one.
func TestPackedCopiesAreUnpacked(t *testing.T) {
	const (
		mine = `{"name":"m","panes":[{"symbol":"A","drawings":[{"id":"p1","text":"a long enough drawing to stand for"},{"id":"p2","text":"another long enough drawing"},{"id":"new","text":"x"}]},{"symbol":"B"}],` +
			`"drawings":{"X":[{"id":"x1","text":"a long enough drawing to stand for"},{"id":"x2","text":"a long enough drawing as well"}],"Y":[{"id":"y1","note":"same","text":"a long enough drawing to stand for"}]},` +
			`"draft":{"panes":[{"symbol":"A","drawings":[{"id":"p1","text":"a long enough drawing to stand for"}]}],"drawings":{"X":[{"id":"x2","text":"a long enough drawing as well"}]}}}`
		base = `{"name":"b","panes":[{"symbol":"A","drawings":[{"id":"p2","text":"another long enough drawing"},{"id":"gone","text":"y"},{"id":"p1","text":"a long enough drawing to stand for"}]},{"symbol":"B","drawings":[{"id":"q"}]}],` +
			`"drawings":{"X":[{"id":"x1","text":"a long enough drawing to stand for"},{"id":"x2","text":"a long enough drawing as well"}],"Y":[{"id":"y1","note":"same","text":"a long enough drawing to stand for"}],"Z":[{"id":"z1","text":"a long enough drawing to stand for"}]},` +
			`"draft":{"panes":[{"symbol":"A","drawings":[{"id":"p1","text":"a long enough drawing to stand for"}]}],"drawings":{"X":[{"id":"x2","text":"a long enough drawing as well"}]}}}`
	)
	layout, copies := PackLayout(json.RawMessage(mine), raws(base))
	isJSON(t, "the layout", layout, mine)
	isJSON(t, "the copy", copies[0], `{"name":"b","panes":[{"symbol":"A","drawings":[{"same":[1,1]},{"id":"gone","text":"y"},{"same":[0,1]}]},{"symbol":"B","drawings":[{"id":"q"}]}],`+
		`"drawings":{"X":[{"same":[0,2]}],"Y":[{"id":"y1","note":"same","text":"a long enough drawing to stand for"}],"Z":[{"id":"z1","text":"a long enough drawing to stand for"}]},`+
		`"draft":{"panes":[{"symbol":"A","drawings":[{"same":[0,1]}]}],"drawings":{"X":[{"same":[0,1]}]}}}`)
	whole, err := unpackCopy(readNode(copies[0]), readNode(layout))
	if err != nil {
		t.Fatal(err)
	}
	isJSON(t, "the copy, put back", whole, base)
}

// The store takes a packed layout as it takes the whole one.
func TestAPackedLayoutInAPatch(t *testing.T) {
	st, _ := layoutsStore(t)
	list := drawnList("d", 5)
	mustPatch(t, st, `{"layouts":{"A":{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0,"drawings":{"A1":[`+list+`],"B1":[{"id":"b"}]}}}}`)
	// Elsewhere: another name and a drawing on B1.
	st.Update("desktop", func(s *State) {
		a, _ := s.Layouts.Get("A")
		a.Name = ptr("theirs")
		by := a.Drawings.Clone(func(l []Drawing) []Drawing { return l })
		l, _ := by.Get("B1")
		by.Set("B1", append(l, Drawing{ID: ptr("b2")}))
		a.Drawings = by
		s.Layouts.Set("A", a)
	})
	// The page erased the first drawing of A1, of a copy from before that.
	rest := list[strings.Index(list, `,{"id":"d0000001"`)+1:]
	mustPatch(t, st, `{"layouts":{"A":{"drawings":{"A1":[`+rest+`]}}},"layoutsFrom":{"A":[{"drawings":{"A1":[`+drawnList("d", 1)+`,{"same":[0,4]}]}}]}}`)
	isJSON(t, "A", []byte(layoutText(t, st, "A")), `{"name":"theirs","layout":"s","panes":[{"symbol":"A1"}],"active":0,"drawings":{"A1":[`+rest+`],"B1":[{"id":"b"},{"id":"b2"}]}}`)
}

// A copy can have a run under every one of thousands of symbols. Its "drawings" object was written again
// for each of them, whole, so 16,000 symbols took seconds and gigabytes, inside the store's lock for
// writing. It is written once.
func TestACopyWithManySymbolsUnpacksInOnePass(t *testing.T) {
	const symbols = 16000
	var mine, theirs []string
	for i := range symbols {
		mine = append(mine, fmt.Sprintf(`"S%d":[{"id":"d"}]`, i))
		theirs = append(theirs, fmt.Sprintf(`"S%d":[{"same":[0,1]}]`, i))
	}
	layout := readNode(json.RawMessage(`{"drawings":{` + strings.Join(mine, ",") + `}}`))
	c := readNode(json.RawMessage(`{"drawings":{` + strings.Join(theirs, ",") + `}}`))
	var a, z runtime.MemStats
	runtime.ReadMemStats(&a)
	whole, err := unpackCopy(c, layout)
	runtime.ReadMemStats(&z)
	if err != nil {
		t.Fatal(err)
	}
	isJSON(t, "the copy", whole, string(layout.raw))
	if mb := (z.TotalAlloc - a.TotalAlloc) >> 20; mb > 32 {
		t.Errorf("unpacking a copy of %d KB with %d symbols allocated %d MB", len(c.raw)>>10, symbols, mb)
	}
}

// A run's start and count come from the body, each up to 1<<30, and their sum doesn't fit the int of a
// 32-bit build, the server for ARMv7 among them: it wrapped to a negative number, which is beyond no list,
// and the slice of the run panicked. The bound is checked without adding the two.
func TestARunNearTheLargestIntIsRefused(t *testing.T) {
	for _, r := range [][3]int32{{1 << 30, 1 << 30, 3}, {math.MaxInt32, 1, 3}, {1, math.MaxInt32, 3}, {math.MaxInt32, math.MaxInt32, math.MaxInt32}, {4, 1, 3}, {3, 1, 3}, {0, 4, 3}} {
		if !runOutside(r[0], r[1], r[2]) {
			t.Errorf("a run of %d from %d counts as inside a list of %d", r[1], r[0], r[2])
		}
	}
	for _, r := range [][3]int32{{0, 3, 3}, {2, 1, 3}, {0, 1, 1}, {0, math.MaxInt32, math.MaxInt32}, {math.MaxInt32 - 1, 1, math.MaxInt32}} {
		if runOutside(r[0], r[1], r[2]) {
			t.Errorf("a run of %d from %d counts as outside a list of %d", r[1], r[0], r[2])
		}
	}
	// And through the check and the unpacker, with the largest numbers that a run may have.
	layout := readNode(json.RawMessage(`{"drawings":{"X":[{"id":"a"},{"id":"b"},{"id":"c"}]},"panes":[{"symbol":"P","drawings":[{"id":"p"}]}]}`))
	for _, run := range []string{`[1073741824,1073741824]`, `[1073741823,1073741824]`, `[1073741824,1]`, `[1,1073741824]`, `[3,1]`} {
		for _, c := range []string{`{"drawings":{"X":[{"same":` + run + `}]}}`, `{"panes":[{"drawings":[{"same":` + run + `}]}]}`, `{"draft":{"drawings":{"X":[{"same":` + run + `}]}}}`} {
			p := patch{"layouts": json.RawMessage(`{"A":` + string(layout.raw) + `}`), keyLayoutsFrom: json.RawMessage(`{"A":[` + c + `]}`)}
			if err := checkPatch(p); !errors.Is(err, ErrBadPatch) {
				t.Errorf("the copy %s: %v", c, err)
			}
			if whole, err := unpackCopy(readNode(json.RawMessage(c)), layout); err == nil {
				t.Errorf("the copy %s unpacks to %s", c, whole)
			}
		}
	}
}
