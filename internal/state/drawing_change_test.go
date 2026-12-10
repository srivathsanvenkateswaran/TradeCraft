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
