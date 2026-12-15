package state

import (
	"encoding/json"
	"testing"
)

// merged is MergeLayout of three layouts, checked against want as JSON values.
func merged(t *testing.T, base, mine, theirs, want string) {
	t.Helper()
	got, ok := MergeLayout(json.RawMessage(base), json.RawMessage(mine), json.RawMessage(theirs))
	if !ok {
		t.Fatalf("MergeLayout(%s, %s, %s) merged nothing", base, mine, theirs)
	}
	if same, err := SameJSON(got, []byte(want)); err != nil || !same {
		t.Errorf("MergeLayout\n base   %s\n mine   %s\n theirs %s\n is     %s\n want   %s", base, mine, theirs, got, want)
	}
}

func TestMergeLayoutByField(t *testing.T) {
	const base = `{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0,"opened":1}`
	// Opening a layout writes its time, and what was drawn in it elsewhere meanwhile stays.
	merged(t, base,
		`{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0,"opened":2}`,
		`{"name":"a","layout":"s","panes":[{"symbol":"A1","drawings":[{"id":"d1"}]}],"active":0,"opened":1,"drawings":{"X":[{"id":"g1"}]}}`,
		`{"name":"a","layout":"s","panes":[{"symbol":"A1","drawings":[{"id":"d1"}]}],"active":0,"opened":2,"drawings":{"X":[{"id":"g1"}]}}`)
	// A field that both changed is the writer's: its edit is the later one.
	merged(t, base,
		`{"name":"mine","layout":"s","panes":[{"symbol":"A1"}],"active":0,"opened":1}`,
		`{"name":"theirs","layout":"s","panes":[{"symbol":"A1"}],"active":1,"opened":1}`,
		`{"name":"mine","layout":"s","panes":[{"symbol":"A1"}],"active":1,"opened":1}`)
	// A field that either removed is gone, and one that the writer never had stays absent.
	merged(t, base,
		`{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"opened":1}`,
		`{"layout":"s","panes":[{"symbol":"A1"}],"active":0,"opened":1}`,
		`{"layout":"s","panes":[{"symbol":"A1"}],"opened":1}`)
	// The sync switches count one by one, with a key that nobody here knows.
	merged(t, `{"sync":{"symbol":false,"new":1}}`,
		`{"sync":{"symbol":true,"new":1}}`,
		`{"sync":{"symbol":false,"new":1,"time":true},"future":{"x":1}}`,
		`{"sync":{"symbol":true,"new":1,"time":true},"future":{"x":1}}`)
	if _, ok := MergeLayout(json.RawMessage(`null`), json.RawMessage(`{}`), json.RawMessage(`{}`)); ok {
		t.Error("a base that is no layout was merged")
	}
}

func TestMergeLayoutPanesByIndexAndField(t *testing.T) {
	const base = `{"panes":[{"symbol":"A1","tf":"1h"},{"symbol":"A2","tf":"1h"}]}`
	// The writer changes one chart's interval while the other side adds an indicator, a compare with its
	// options, heights and a drawing to the same chart, and edits the other chart.
	merged(t, base,
		`{"panes":[{"symbol":"A1","tf":"4h"},{"symbol":"A2","tf":"1h"}]}`,
		`{"panes":[{"symbol":"A1","tf":"1h","indicators":[{"uid":"r","id":"rsi"}],"compare":["ETH"],"compareOpts":{"ETH":{"scale":"price"}},"heights":{"":3,"r":1},"drawings":[{"id":"own1"}],"future":7},{"symbol":"B2","tf":"1h"}]}`,
		`{"panes":[{"symbol":"A1","tf":"4h","indicators":[{"uid":"r","id":"rsi"}],"compare":["ETH"],"compareOpts":{"ETH":{"scale":"price"}},"heights":{"":3,"r":1},"drawings":[{"id":"own1"}],"future":7},{"symbol":"B2","tf":"1h"}]}`)
	// Both draw on the same chart: the two lists are merged drawing by drawing.
	merged(t, `{"panes":[{"symbol":"A1","drawings":[{"id":"d0"}]}]}`,
		`{"panes":[{"symbol":"A1","drawings":[{"id":"d0"},{"id":"mine"}]}]}`,
		`{"panes":[{"symbol":"A1","drawings":[{"id":"d0"},{"id":"theirs"}]}]}`,
		`{"panes":[{"symbol":"A1","drawings":[{"id":"d0"},{"id":"theirs"},{"id":"mine"}]}]}`)
	// A chart without drawings on either side gets no empty list.
	merged(t, base,
		`{"panes":[{"symbol":"A1","tf":"4h"},{"symbol":"A2","tf":"1h"}]}`,
		`{"panes":[{"symbol":"A1","tf":"1h","log":true},{"symbol":"A2","tf":"1h"}]}`,
		`{"panes":[{"symbol":"A1","tf":"4h","log":true},{"symbol":"A2","tf":"1h"}]}`)
}

// A grid change adds charts, or leaves some beyond the grid. The other side's edit of a chart stays at its
// index, and no merge removes a chart.
func TestMergeLayoutWithAGridChangeOnOneSide(t *testing.T) {
	const base = `{"layout":"s","panes":[{"symbol":"A1","tf":"1h"}]}`
	// They go to two charts while the writer edits the first.
	merged(t, base,
		`{"layout":"s","panes":[{"symbol":"A1","tf":"4h"}]}`,
		`{"layout":"2h","panes":[{"symbol":"A1","tf":"1h"},{"symbol":"A1","tf":"1h"}],"splits":[1,1]}`,
		`{"layout":"2h","panes":[{"symbol":"A1","tf":"4h"},{"symbol":"A1","tf":"1h"}],"splits":[1,1]}`)
	// The writer goes to two charts while they edit the first.
	merged(t, base,
		`{"layout":"2h","panes":[{"symbol":"A1","tf":"1h"},{"symbol":"NEW"}]}`,
		`{"layout":"s","panes":[{"symbol":"A1","tf":"1h","drawings":[{"id":"d1"}]}]}`,
		`{"layout":"2h","panes":[{"symbol":"A1","tf":"1h","drawings":[{"id":"d1"}]},{"symbol":"NEW"}]}`)
	// Both add a second chart: the writer's fields go over theirs, and what only theirs has stays.
	merged(t, base,
		`{"layout":"2h","panes":[{"symbol":"A1","tf":"1h"},{"symbol":"MINE"}]}`,
		`{"layout":"2v","panes":[{"symbol":"A1","tf":"1h"},{"symbol":"THEIRS","tf":"1D"}]}`,
		`{"layout":"2h","panes":[{"symbol":"A1","tf":"1h"},{"symbol":"MINE","tf":"1D"}]}`)
	const two = `{"layout":"2h","panes":[{"symbol":"A1"},{"symbol":"A2"},{"symbol":"A3"}]}`
	// The writer's list is shorter. Their charts beyond it stay up to the last one that they changed.
	merged(t, two,
		`{"layout":"s","panes":[{"symbol":"A1"}]}`,
		`{"layout":"2h","panes":[{"symbol":"A1"},{"symbol":"A2","tf":"1D"},{"symbol":"A3"}]}`,
		`{"layout":"s","panes":[{"symbol":"A1"},{"symbol":"A2","tf":"1D"}]}`)
	merged(t, two,
		`{"layout":"s","panes":[{"symbol":"A1"}]}`,
		`{"layout":"2h","panes":[{"symbol":"A1","log":true},{"symbol":"A2"},{"symbol":"A3"}],"active":1}`,
		`{"layout":"s","panes":[{"symbol":"A1","log":true}],"active":1}`)
	// Theirs is shorter. A chart beyond it that the writer edited is back with the ones before it, at its
	// index; without such an edit their list stays as it is.
	merged(t, two,
		`{"layout":"2h","panes":[{"symbol":"A1"},{"symbol":"A2"},{"symbol":"A3","tf":"4h"}]}`,
		`{"layout":"s","panes":[{"symbol":"T1"}]}`,
		`{"layout":"s","panes":[{"symbol":"T1"},{"symbol":"A2"},{"symbol":"A3","tf":"4h"}]}`)
	merged(t, two,
		`{"layout":"2h","panes":[{"symbol":"M1"},{"symbol":"A2"},{"symbol":"A3"}]}`,
		`{"layout":"s","panes":[{"symbol":"A1","log":true}]}`,
		`{"layout":"s","panes":[{"symbol":"M1","log":true}]}`)
	// A layout that goes whole over the one it was made from is that layout.
	merged(t, two, `{"name":"n","panes":[{"symbol":"Z"}]}`, two, `{"name":"n","panes":[{"symbol":"Z"}]}`)
	merged(t, two, `{"name":"n"}`, two, `{"name":"n"}`)
}

func TestMergeLayoutDrawingsBySymbol(t *testing.T) {
	merged(t, `{"drawings":{"X":[{"id":"x0"}],"Y":[{"id":"y0"}]}}`,
		`{"drawings":{"X":[{"id":"x0"},{"id":"mine"}],"Y":[]}}`,
		`{"drawings":{"X":[{"id":"x0"},{"id":"theirs"}],"Y":[{"id":"y0"},{"id":"y1"}],"Z":[{"id":"z"}]}}`,
		`{"drawings":{"X":[{"id":"x0"},{"id":"theirs"},{"id":"mine"}],"Y":[{"id":"y1"}],"Z":[{"id":"z"}]}}`)
	// The writer's first drawing in a layout that had none, while they draw another symbol.
	merged(t, `{"name":"a"}`,
		`{"name":"a","drawings":{"X":[{"id":"mine"}]}}`,
		`{"name":"a","drawings":{"Y":[{"id":"theirs"}]}}`,
		`{"name":"a","drawings":{"Y":[{"id":"theirs"}],"X":[{"id":"mine"}]}}`)
	// Nobody has drawings: none appear.
	merged(t, `{"name":"a"}`, `{"name":"b"}`, `{"name":"a","active":1}`, `{"name":"b","active":1}`)
}

func TestMergeLayoutDraft(t *testing.T) {
	// Both edit the draft.
	merged(t, `{"panes":[{"symbol":"S"}],"draft":{"panes":[{"symbol":"D","tf":"1h"}]}}`,
		`{"panes":[{"symbol":"S"}],"draft":{"panes":[{"symbol":"D","tf":"4h"}]}}`,
		`{"panes":[{"symbol":"S"}],"draft":{"panes":[{"symbol":"D","tf":"1h","drawings":[{"id":"d1"}]}]}}`,
		`{"panes":[{"symbol":"S"}],"draft":{"panes":[{"symbol":"D","tf":"4h","drawings":[{"id":"d1"}]}]}}`)
	// Both start a draft of the saved copy, each with its own edit.
	merged(t, `{"layout":"s","panes":[{"symbol":"S","tf":"1h"}]}`,
		`{"layout":"s","panes":[{"symbol":"S","tf":"1h"}],"draft":{"layout":"s","panes":[{"symbol":"S","tf":"4h"}]}}`,
		`{"layout":"s","panes":[{"symbol":"S","tf":"1h"}],"draft":{"layout":"s","panes":[{"symbol":"S","tf":"1h","log":true}]}}`,
		`{"layout":"s","panes":[{"symbol":"S","tf":"1h"}],"draft":{"layout":"s","panes":[{"symbol":"S","tf":"4h","log":true}]}}`)
	// They started a draft while the writer drew in the layout, which had none: the drawing is in the
	// draft too, and saving the draft keeps it. The same the other way round.
	merged(t, `{"panes":[{"symbol":"S"}]}`,
		`{"panes":[{"symbol":"S"}],"drawings":{"X":[{"id":"mine"}]}}`,
		`{"panes":[{"symbol":"S"}],"draft":{"panes":[{"symbol":"S","tf":"4h"}]}}`,
		`{"panes":[{"symbol":"S"}],"drawings":{"X":[{"id":"mine"}]},"draft":{"panes":[{"symbol":"S","tf":"4h"}],"drawings":{"X":[{"id":"mine"}]}}}`)
	merged(t, `{"panes":[{"symbol":"S"}]}`,
		`{"panes":[{"symbol":"S"}],"draft":{"panes":[{"symbol":"S","tf":"4h"}]}}`,
		`{"panes":[{"symbol":"S"}],"drawings":{"X":[{"id":"theirs"}]}}`,
		`{"panes":[{"symbol":"S"}],"drawings":{"X":[{"id":"theirs"}]},"draft":{"panes":[{"symbol":"S","tf":"4h"}],"drawings":{"X":[{"id":"theirs"}]}}}`)
	// The writer saved the draft while they drew in it: their drawing stays, as a draft of the saved copy.
	// And the writer's edit of a draft that they saved meanwhile is one of what they saved.
	merged(t, `{"panes":[{"symbol":"S"}],"draft":{"panes":[{"symbol":"D"}]}}`,
		`{"panes":[{"symbol":"D"}]}`,
		`{"panes":[{"symbol":"S"}],"draft":{"panes":[{"symbol":"D","drawings":[{"id":"theirs"}]}]}}`,
		`{"panes":[{"symbol":"D"}],"draft":{"panes":[{"symbol":"D","drawings":[{"id":"theirs"}]}]}}`)
	merged(t, `{"panes":[{"symbol":"S"}],"draft":{"panes":[{"symbol":"D"}]}}`,
		`{"panes":[{"symbol":"S"}],"draft":{"panes":[{"symbol":"D","tf":"4h"}]}}`,
		`{"panes":[{"symbol":"D"}]}`,
		`{"panes":[{"symbol":"D"}],"draft":{"panes":[{"symbol":"D","tf":"4h"}]}}`)
	// They saved the draft, and the writer did nothing to it: it is gone.
	merged(t, `{"panes":[{"symbol":"S"}],"draft":{"panes":[{"symbol":"D"}]},"opened":1}`,
		`{"panes":[{"symbol":"S"}],"draft":{"panes":[{"symbol":"D"}]},"opened":2}`,
		`{"panes":[{"symbol":"D"}],"opened":1}`,
		`{"panes":[{"symbol":"D"}],"opened":2}`)
}

// Two PATCHes of one writer were under way at a time, and the older arrived last: the server has the older
// layout put over the newer one. The writer's layout is the newer one, and what was changed elsewhere after
// both stays.
func TestMergeLayoutsUnder(t *testing.T) {
	raw := func(texts ...string) (out []json.RawMessage) {
		for _, text := range texts {
			out = append(out, json.RawMessage(text))
		}
		return out
	}
	const first = `{"name":"c","layout":"3s","panes":[{"symbol":"Z"}],"draft":{"layout":"s","panes":[{"symbol":"W"}]}}`
	const second = `{"name":"b","layout":"2h","panes":[{"symbol":"X"},{"symbol":"Y"}],"active":1}`
	// What the server has after the second and then the first, each put over what was there.
	blend, ok := MergeLayouts(raw(`{}`), json.RawMessage(first), json.RawMessage(second))
	if !ok {
		t.Fatal("no blend")
	}
	got, ok := MergeLayoutsUnder(raw(`{}`, first, second), json.RawMessage(second), blend)
	if same, _ := SameJSON(got, []byte(second)); !ok || !same {
		t.Errorf("the writer's layout is %s; want its newer one, %s", got, second)
	}
	// Someone else renamed it and drew in it after both.
	theirs := `{"name":"theirs","layout":"3s","panes":[{"symbol":"Z","drawings":[{"id":"d"}]},{"symbol":"Y"}],"active":1}`
	got, _ = MergeLayoutsUnder(raw(`{}`, first, second), json.RawMessage(second), json.RawMessage(theirs))
	want := `{"name":"theirs","layout":"2h","panes":[{"symbol":"X","drawings":[{"id":"d"}]},{"symbol":"Y"}],"active":1}`
	if same, _ := SameJSON(got, []byte(want)); !same {
		t.Errorf("the merged layout is %s; want %s", got, want)
	}
	// The same merge for an edit that isn't sent puts the writer's name over theirs.
	got, _ = MergeLayouts(raw(`{}`, first, second), json.RawMessage(second), json.RawMessage(theirs))
	want = `{"name":"b","layout":"2h","panes":[{"symbol":"X","drawings":[{"id":"d"}]},{"symbol":"Y"}],"active":1}`
	if same, _ := SameJSON(got, []byte(want)); !same {
		t.Errorf("the merged layout is %s; want %s", got, want)
	}
}
