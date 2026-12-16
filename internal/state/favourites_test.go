package state

import (
	"slices"
	"strings"
	"testing"
)

// settings.favIndicators is the favourite indicators' ids in their order; a state without the key writes
// none, and a clone has its own list.
func TestFavouriteIndicatorsRoundTrip(t *testing.T) {
	st, err := Parse([]byte(`{"settings":{"theme":"dark","favIndicators":["rsi","custom:x"],"later":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(st.Settings.FavIndicators, []string{"rsi", "custom:x"}) {
		t.Fatalf("the favourites are %q", st.Settings.FavIndicators)
	}
	c := st.Clone()
	c.Settings.FavIndicators[0] = "ema"
	if st.Settings.FavIndicators[0] != "rsi" {
		t.Error("a clone shares the list")
	}
	b, err := st.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse(b)
	if err != nil || !slices.Equal(again.Settings.FavIndicators, []string{"rsi", "custom:x"}) || again.Settings.Extra["later"] == nil {
		t.Errorf("written and read again the settings are %+v (%v)", again.Settings, err)
	}
	none, _ := Parse([]byte(`{"settings":{"theme":"dark"}}`))
	if b, _ := none.Marshal(); strings.Contains(string(b), "favIndicators") {
		t.Errorf("a state without favourites writes %s", b)
	}
}
