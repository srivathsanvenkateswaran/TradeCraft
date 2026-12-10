package bench

import (
	"testing"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/drawings"
)

// The generated drawings are all 17 tools, each decodes, and the ids are one each.
func TestGeneratedDrawingsDecode(t *testing.T) {
	bars, err := fixture.Load()
	if err != nil {
		t.Fatal(err)
	}
	ds := Drawings(bars, 1000)
	if len(ds) != 1000 {
		t.Fatalf("%d drawings", len(ds))
	}
	types, ids := map[string]bool{}, map[string]bool{}
	for _, d := range ds {
		dr, ok := drawings.Decode(d)
		if !ok {
			t.Fatalf("%s (%s) doesn't decode", *d.ID, *d.Type)
		}
		types[dr.Info.ID], ids[*d.ID] = true, true
	}
	if len(types) != 17 || len(ids) != 1000 {
		t.Errorf("%d types and %d ids", len(types), len(ids))
	}
	if len(Drawings(nil, 5)) != 0 {
		t.Error("drawings without bars")
	}
}
