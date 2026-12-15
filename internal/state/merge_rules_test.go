package state

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// raws is these texts as JSON values.
func raws(texts ...string) (out []json.RawMessage) {
	for _, s := range texts {
		out = append(out, json.RawMessage(s))
	}
	return out
}

// mergedFrom is MergeLayouts, or with under MergeLayoutsUnder, checked against want as JSON values.
func mergedFrom(t *testing.T, under bool, bases []string, mine, theirs, want string) {
	t.Helper()
	merge, name := MergeLayouts, "MergeLayouts"
	if under {
		merge, name = MergeLayoutsUnder, "MergeLayoutsUnder"
	}
	got, ok := merge(raws(bases...), json.RawMessage(mine), json.RawMessage(theirs))
	if !ok {
		t.Fatalf("%s(%s, %s, %s) merged nothing", name, bases, mine, theirs)
	}
	if same, err := SameJSON(got, []byte(want)); err != nil || !same {
		t.Errorf("%s\n bases  %s\n mine   %s\n theirs %s\n is     %s\n want   %s", name, bases, mine, theirs, got, want)
	}
}

// The sync switches, a chart's compare options, its pane heights and its look are objects that a layout or
// a chart usually doesn't have at all. When both sides give it one, each side's keys are in it: an object
// that the copy doesn't have counts as an empty one.
func TestAnObjectThatNeitherHadCountsKeyByKey(t *testing.T) {
	merged(t, `{"name":"a"}`,
		`{"name":"a","sync":{"symbol":true}}`,
		`{"name":"a","sync":{"interval":true}}`,
		`{"name":"a","sync":{"interval":true,"symbol":true}}`)
	merged(t, `{"panes":[{"compare":["ETH","SOL"]}]}`,
		`{"panes":[{"compare":["ETH","SOL"],"compareOpts":{"ETH":{"scale":"pane"}}}]}`,
		`{"panes":[{"compare":["ETH","SOL"],"compareOpts":{"SOL":{"color":"red"}}}]}`,
		`{"panes":[{"compare":["ETH","SOL"],"compareOpts":{"SOL":{"color":"red"},"ETH":{"scale":"pane"}}}]}`)
	merged(t, `{"panes":[{"symbol":"A"}]}`,
		`{"panes":[{"symbol":"A","heights":{"":3},"look":{"a":3}}]}`,
		`{"panes":[{"symbol":"A","heights":{"r":1},"look":{"b":1}}]}`,
		`{"panes":[{"symbol":"A","heights":{"r":1,"":3},"look":{"b":1,"a":3}}]}`)
	// The same key in both is the writer's, and a value that isn't an object on one side is no object to merge.
	merged(t, `{}`, `{"sync":{"symbol":true}}`, `{"sync":{"symbol":false,"time":true}}`, `{"sync":{"symbol":true,"time":true}}`)
	merged(t, `{}`, `{"sync":{"symbol":true}}`, `{"sync":7}`, `{"sync":{"symbol":true}}`)
	// With several copies, one that has the object counts with what it has.
	mergedFrom(t, false, []string{`{}`, `{"sync":{"symbol":true}}`},
		`{"sync":{"symbol":true,"time":true}}`,
		`{"sync":{"interval":true}}`,
		`{"sync":{"interval":true,"symbol":true,"time":true}}`)
}

// With autosave off an undo is held in the draft: the saved copy has the drawing and the draft doesn't. A
// writer whose copy is older than both, and that has no draft, doesn't take that draft away, or the drawing
// would be shown again.
func TestAnUndoHeldInADraftStays(t *testing.T) {
	const (
		base   = `{"name":"a","panes":[{"symbol":"A"}]}`
		theirs = `{"name":"a","panes":[{"symbol":"A","drawings":[{"id":"t"}]}],"draft":{"panes":[{"symbol":"A"}]}}`
	)
	merged(t, base, `{"name":"a","panes":[{"symbol":"A"}],"opened":4}`, theirs,
		`{"name":"a","panes":[{"symbol":"A","drawings":[{"id":"t"}]}],"opened":4,"draft":{"panes":[{"symbol":"A"}]}}`)
	// A draft that has no more than the merged saved copy is nobody's unsaved work, and isn't kept.
	merged(t, base, `{"name":"a","panes":[{"symbol":"A","tf":"4h"}]}`,
		`{"name":"a","panes":[{"symbol":"A"}],"draft":{"panes":[{"symbol":"A","tf":"4h"}]}}`,
		`{"name":"a","panes":[{"symbol":"A","tf":"4h"}]}`)
}

// After two PATCHes at a time, what was changed elsewhere after both stays: also a drawing.
func TestUnderADrawingChangedElsewhereStays(t *testing.T) {
	bases := []string{`{"drawings":{"X":[]}}`, `{"drawings":{"X":[{"id":"d","color":"red"}]}}`, `{"drawings":{"X":[{"id":"d","color":"blue"}]}}`}
	const mine = `{"drawings":{"X":[{"id":"d","color":"blue"}]}}`
	// The server took the older PATCH last: the page's newer colour goes over its own older one.
	mergedFrom(t, true, bases, mine, `{"drawings":{"X":[{"id":"d","color":"red"}]}}`, mine)
	// Recoloured elsewhere after both.
	mergedFrom(t, true, bases, mine, `{"drawings":{"X":[{"id":"d","color":"green"}]}}`, `{"drawings":{"X":[{"id":"d","color":"green"}]}}`)
	// Deleted elsewhere after both: neither PATCH removed it, so no order of the two leaves the server without it.
	mergedFrom(t, true, bases, mine, `{"drawings":{"X":[]}}`, `{"drawings":{"X":[]}}`)
	// Another one added elsewhere.
	mergedFrom(t, true, bases, mine, `{"drawings":{"X":[{"id":"d","color":"blue"},{"id":"e"}]}}`, `{"drawings":{"X":[{"id":"d","color":"blue"},{"id":"e"}]}}`)
	// The older PATCH erased the drawing and the newer one put it back: the server may have taken them in
	// the other order, and the page's list goes again.
	back := []string{`{"drawings":{"X":[{"id":"d"}]}}`, `{"drawings":{"X":[]}}`, `{"drawings":{"X":[{"id":"d"}]}}`}
	mergedFrom(t, true, back, `{"drawings":{"X":[{"id":"d"}]}}`, `{"drawings":{"X":[]}}`, `{"drawings":{"X":[{"id":"d"}]}}`)
	// The newer PATCH erased it, the server has it from the older one: erased.
	gone := []string{`{"panes":[{"drawings":[]}]}`, `{"panes":[{"drawings":[{"id":"d"}]}]}`, `{"panes":[{"drawings":[]}]}`}
	mergedFrom(t, true, gone, `{"panes":[{"drawings":[]}]}`, `{"panes":[{"drawings":[{"id":"d"}]}]}`, `{"panes":[{"drawings":[]}]}`)
}

// A layout's time of opening never goes back: an edit that waited, with an older time, leaves the later one.
func TestOpenedIsTheLaterTime(t *testing.T) {
	merged(t, `{"name":"a","opened":1}`, `{"name":"b","opened":5}`, `{"name":"a","opened":9}`, `{"name":"b","opened":9}`)
	merged(t, `{"name":"a","opened":1}`, `{"name":"b","opened":9}`, `{"name":"a","opened":5}`, `{"name":"b","opened":9}`)
	merged(t, `{"name":"a"}`, `{"name":"a","opened":3}`, `{"name":"a"}`, `{"name":"a","opened":3}`)
}

// within fails the test when f takes longer than d, without waiting for f beyond that.
func within(t *testing.T, d time.Duration, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("%s took more than %v", what, d)
	}
}

// drawnList is n drawings as the elements of a list, with ids that start with pre.
func drawnList(pre string, n int) string {
	var b strings.Builder
	for i := range n {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":"%s%07d","type":"trend","points":[{"time":1717200000,"price":67000.5},{"time":1719792000,"price":71000}],"color":"#2962ff","style":{"width":2,"dash":"dashed"}}`, pre, i)
	}
	return b.String()
}

// A merge reads each value once. The bounds are many times what it takes, and a small part of what the
// merge took when every level of an object read all that was under it again: a body of a megabyte could
// hold up saving for minutes.
func TestAMergeTakesTimeInProportionToItsInput(t *testing.T) {
	deep := func(levels int, v string) json.RawMessage {
		return json.RawMessage(`{"z":` + strings.Repeat(`{"a":`, levels) + `"` + strings.Repeat("x", 200000) + v + `"` + strings.Repeat("}", levels) + `}`)
	}
	within(t, 20*time.Second, "a value 400 objects deep with a leaf of 200 KB", func() {
		got, ok := MergeLayouts([]json.RawMessage{deep(400, "1")}, deep(400, "2"), deep(400, "3"))
		if same, _ := SameJSON(got, deep(400, "2")); !ok || !same {
			t.Error("the writer's value isn't the merged one")
		}
		if got := changeMembers(deep(400, "1"), deep(400, "2")); !sameValue(got, deep(400, "2")) {
			t.Error("the changed member isn't in the settings")
		}
	})
	layout := func(list string) json.RawMessage {
		return json.RawMessage(`{"name":"a","panes":[{"symbol":"X"}],"drawings":{"X":[` + list + `]}}`)
	}
	within(t, 20*time.Second, "4000 drawings added on each side", func() {
		got, ok := MergeLayouts([]json.RawMessage{layout("")}, layout(drawnList("m", 4000)), layout(drawnList("t", 4000)))
		if same, _ := SameJSON(got, layout(drawnList("t", 4000)+","+drawnList("m", 4000))); !ok || !same {
			t.Error("the two lists aren't one after the other")
		}
	})
	wide := func(q string) json.RawMessage {
		var b strings.Builder
		for i := range 40000 {
			fmt.Fprintf(&b, `"k%d":1,`, i)
		}
		return json.RawMessage(`{"z":{` + b.String() + `"q":` + q + `}}`)
	}
	within(t, 20*time.Second, "an object of 40000 keys", func() {
		got, ok := MergeLayouts([]json.RawMessage{wide("0")}, wide("1"), wide("0"))
		if same, _ := SameJSON(got, wide("1")); !ok || !same {
			t.Error("the changed key isn't the writer's")
		}
	})
}

// Key by key goes only so deep: below that a value counts whole, and the writer's goes over one that both
// changed.
func TestKeyByKeyHasADepth(t *testing.T) {
	nest := func(levels int, inner string) string {
		return `{"z":` + strings.Repeat(`{"n":`, levels) + inner + strings.Repeat("}", levels) + `}`
	}
	merged(t, nest(3, `{"a":1,"b":1}`), nest(3, `{"a":2,"b":1}`), nest(3, `{"a":1,"b":2}`), nest(3, `{"a":2,"b":2}`))
	merged(t, nest(40, `{"a":1,"b":1}`), nest(40, `{"a":2,"b":1}`), nest(40, `{"a":1,"b":2}`), nest(40, `{"a":2,"b":1}`))
}
