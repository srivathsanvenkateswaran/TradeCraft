package shell

import (
	"image"
	"slices"
	"testing"

	"tradecraft/internal/state"
)

// favourites is the state's favourite indicators.
func favIndicatorsOf(ts *testShell) (out []string) {
	ts.store.View(func(st *state.State) {
		if st.Settings != nil {
			out = slices.Clone(st.Settings.FavIndicators)
		}
	})
	return out
}

// A row of the Indicators dialog has a star at its left under the pointer, which makes the indicator a
// favourite in one update; a favourite keeps its star. The Indicators chevron's menu lists the favourites
// above the templates, and a click on one adds it to the chart.
func TestFavouritesInTheChevronsMenu(t *testing.T) {
	ts := openPicker(t, image.Pt(1280, 800), 1, nil)
	name := "Accumulation/Distribution"
	row, ok := ts.w.Find(name)
	if !ok {
		t.Fatal("the first indicator isn't listed")
	}
	if _, ok := ts.w.FindButton("Add to favorites"); ok {
		t.Error("a star shows without the pointer on a row")
	}
	ts.w.Move(float32(row.Min.X+60), float32(row.Min.Y+5))
	ts.w.Frame()
	star, ok := ts.w.FindButton("Add to favorites")
	if !ok || star.Dx() != 22 || star.Dy() != 22 || star.Max.X > row.Min.X || star.Min.Y > row.Min.Y {
		t.Fatalf("the star is at %v (found %v), the name at %v", star, ok, row)
	}
	writes := storeWrites(t, ts)
	before := len(ts.shown.Indicators)
	ts.w.Click(float32(star.Min.X+11), float32(star.Min.Y+11))
	ts.w.Frame()
	fav := favIndicatorsOf(ts)
	if *writes != 1 || len(fav) != 1 || len(ts.shown.Indicators) != before {
		t.Fatalf("the star wrote %d times; the favourites are %q and the chart has %d indicators", *writes, fav, len(ts.shown.Indicators))
	}
	ts.w.Move(5, 5)
	ts.w.Frame()
	if _, ok := ts.w.FindButton("Remove from favorites"); !ok {
		t.Error("a favourite's star doesn't stay without the pointer")
	}
	ts.picker.dialog.Close(&ts.host)
	ts.w.Frame()
	// The chevron's menu: the favourite first, then the templates' part.
	press(t, ts.w, "Favorite indicators and indicators templates")
	ts.w.Frame()
	item, ok := ts.w.Find(name)
	save, ok2 := ts.w.Find(saveIndTplLabel)
	if !ok || !ok2 || item.Min.Y >= save.Min.Y {
		t.Fatalf("the menu has the favourite at %v (%v) and the save row at %v (%v)", item, ok, save, ok2)
	}
	ts.w.Click(float32(item.Min.X+5), float32(item.Min.Y+5))
	ts.w.Frame()
	if n := len(ts.shown.Indicators); n != before+1 || *ts.shown.Indicators[n-1].ID != fav[0] {
		t.Errorf("a click on the favourite left the chart with %d indicators", n)
	}
	if ts.host.IsOpen(&ts.tpl.ind.popup) {
		t.Error("the menu stayed open")
	}
	// The star again takes it out.
	ts.toggleFavourite(fav[0])
	if got := favIndicatorsOf(ts); len(got) != 0 {
		t.Errorf("after the second click the favourites are %q", got)
	}
	press(t, ts.w, "Favorite indicators and indicators templates")
	ts.w.Frame()
	if _, ok := ts.w.Find(name); ok {
		t.Error("the menu still lists the indicator")
	}
}
