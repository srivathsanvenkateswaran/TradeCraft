package state

import (
	"testing"
)

func drawing(t *testing.T, text string) Drawing {
	t.Helper()
	st, err := Parse([]byte(`{"drawings":{"S":[` + text + `]}}`))
	if err != nil {
		t.Fatal(err)
	}
	ds, ok := st.Drawings.Get("S")
	if !ok || len(ds) != 1 {
		t.Fatalf("%s isn't one drawing", text)
	}
	return ds[0]
}

func TestChangeDrawing(t *testing.T) {
	for _, c := range []struct {
		name          string
		cur, from, to string
		force         bool
		want          string
		n             int
	}{
		{"nothing changed", `{"id":"a","zz":1.50}`, `{"id":"a"}`, `{"id":"a"}`, false, `{"id":"a","zz":1.50}`, 0},
		{"a key set beside one from elsewhere", `{"id":"a","color":"#f00","zz":1.50}`, `{"id":"a"}`, `{"id":"a","text":"t"}`, false,
			`{"id":"a","text":"t","color":"#f00","zz":1.50}`, 1},
		{"a key removed", `{"id":"a","text":"t","zz":[1.0]}`, `{"id":"a","text":"t"}`, `{"id":"a"}`, false, `{"id":"a","zz":[1.0]}`, 1},
		{"a key that has another value by now stays", `{"id":"a","text":"theirs"}`, `{"id":"a","text":"t"}`, `{"id":"a","text":"mine"}`, false,
			`{"id":"a","text":"theirs"}`, 0},
		{"or is put over it", `{"id":"a","text":"theirs","locked":true}`, `{"id":"a","text":"t"}`, `{"id":"a","text":"mine"}`, true,
			`{"id":"a","text":"mine","locked":true}`, 1},
		{"a key that is there already", `{"id":"a","text":"mine"}`, `{"id":"a"}`, `{"id":"a","text":"mine"}`, false, `{"id":"a","text":"mine"}`, 0},
		{"the style's keys count one by one", `{"style":{"width":1,"dash":"dotted","x-s":1e2}}`, `{"style":{"width":1,"dash":"solid"}}`,
			`{"style":{"width":2,"dash":"dashed","fill":"#fff"}}`, false, `{"style":{"width":2,"dash":"dotted","fill":"#fff","x-s":1e2}}`, 2},
		{"points are one value", `{"points":[{"time":1,"price":2},{"time":3,"price":9}]}`, `{"points":[{"time":1,"price":2},{"time":3,"price":4}]}`,
			`{"points":[{"time":5,"price":2},{"time":3,"price":4}]}`, false, `{"points":[{"time":1,"price":2},{"time":3,"price":9}]}`, 0},
		{"an element that is no object", `7`, `7`, `{"id":"a"}`, false, `{"id":"a"}`, 1},
	} {
		got, n, err := ChangeDrawing(drawing(t, c.cur), drawing(t, c.from), drawing(t, c.to), c.force)
		if err != nil {
			t.Fatal(err)
		}
		text, err := DrawingJSON(got)
		if err != nil {
			t.Fatal(err)
		}
		if string(text) != c.want || n != c.n {
			t.Errorf("%s: %d keys, %s; want %d, %s", c.name, n, text, c.n, c.want)
		}
	}
}

func TestMergeDrawings(t *testing.T) {
	a, b, c := `{"id":"a","text":"1"}`, `{"id":"b","text":"1"}`, `{"id":"c","text":"1"}`
	noID := `{"type":"hline","points":[{"time":1,"price":7}],"zz":7.50}`
	for _, c := range []struct{ name, sent, mine, theirs, want string }{
		{"each side adds one", `[` + a + `]`, `[` + a + `,` + b + `]`, `[` + a + `,` + c + `]`, `[` + a + `,` + c + `,` + b + `]`},
		{"the page's new one keeps its place before the next", `[` + a + `,` + b + `]`, `[` + a + `,` + c + `,` + b + `]`, `[` + a + `,` + b + `,{"id":"t"}]`,
			`[` + a + `,` + c + `,` + b + `,{"id":"t"}]`},
		{"each side removes one", `[` + a + `,` + b + `,` + c + `]`, `[` + a + `,` + c + `]`, `[` + a + `,` + b + `]`, `[` + a + `]`},
		{"the page removes what they edited", `[` + a + `,` + b + `]`, `[` + b + `]`, `[{"id":"a","text":"2"},` + b + `]`, `[` + b + `]`},
		{"they remove what the page edited", `[` + a + `,` + b + `]`, `[{"id":"a","text":"2"},` + b + `]`, `[` + b + `]`, `[{"id":"a","text":"2"},` + b + `]`},
		{"both edit one drawing", `[` + a + `]`, `[{"id":"a","text":"mine"}]`, `[{"id":"a","text":"theirs","color":"#f00","zz":1.50}]`,
			`[{"id":"a","text":"mine","color":"#f00","zz":1.50}]`},
		{"both add the same id", `[]`, `[{"id":"a","text":"mine"}]`, `[{"id":"a","text":"theirs"}]`, `[{"id":"a","text":"mine"}]`},
		{"what isn't an object, and drawings without an id", `[null,` + noID + `,` + a + `]`, `[null,` + noID + `,{"id":"a","text":"2"}]`,
			`[null,7,` + noID + `,` + noID + `,` + a + `]`, `[null,7,` + noID + `,` + noID + `,{"id":"a","text":"2"}]`},
		{"the page removes one without an id", `[` + noID + `,` + a + `]`, `[` + a + `]`, `[` + noID + `,` + a + `,` + b + `]`, `[` + a + `,` + b + `]`},
		{"both edit one without an id", `[` + a + `,` + noID + `]`, `[` + a + `,{"type":"hline","text":"mine"}]`,
			`[` + a + `,{"type":"hline","points":[{"time":1,"price":7}],"zz":7.50,"color":"#f00"}]`, `[` + a + `,{"type":"hline","text":"mine","color":"#f00"}]`},
		{"the page edits one without an id", `[` + noID + `,` + a + `]`, `[{"type":"hline","text":"mine"},` + a + `]`, `[` + b + `,` + noID + `,` + a + `]`,
			`[` + b + `,{"type":"hline","text":"mine"},` + a + `]`},
		{"they remove one without an id that the page edited", `[` + noID + `,` + a + `]`, `[{"type":"hline","text":"mine"},` + a + `]`, `[` + a + `]`,
			`[{"type":"hline","text":"mine"},` + a + `]`},
		{"they put a drawing of another type where the page edited one without an id", `[` + noID + `]`, `[{"type":"hline","text":"mine"}]`,
			`[{"type":"rect","points":[{"time":1,"price":1},{"time":2,"price":2}]}]`,
			`[{"type":"rect","points":[{"time":1,"price":1},{"time":2,"price":2}]},{"type":"hline","text":"mine"}]`},
		{"the page empties the list", `[` + a + `]`, `[]`, `[` + a + `,` + b + `]`, `[` + b + `]`},
	} {
		got, ok := MergeDrawings([]byte(c.sent), []byte(c.mine), []byte(c.theirs))
		if !ok || string(got) != c.want {
			t.Errorf("%s: %s, %v; want %s", c.name, got, ok, c.want)
		}
	}
	for _, odd := range []string{`null`, `{"a":1}`, `7`} {
		if got, ok := MergeDrawings([]byte(`[]`), []byte(`[`+a+`]`), []byte(odd)); ok {
			t.Errorf("merged with %s: %s", odd, got)
		}
	}
}
