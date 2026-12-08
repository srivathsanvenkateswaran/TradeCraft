package indicators

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tradecraft/internal/state"
)

func ptr[T any](v T) *T { return &v }

func TestSpecsOf(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "state", "testdata", "browser-full.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := state.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	got := SpecsOf(s.Panes[0].Indicators)
	want := []Spec{
		{UID: "imxdbxnkf0", ID: "ema", Params: map[string]any{"length": 50.0, "source": "close"}, Colors: map[string]string{"value": "#ff9800"}},
		{UID: "imxdbxnkf1", ID: "rsi", Params: map[string]any{}, Hidden: true},
		{UID: "imxdbxqd52", ID: "sma", Params: map[string]any{"length": 20.0, "source": "ind:imxdbxnkf1:value"}, Colors: map[string]string{"value": "#2962ff"}},
		{UID: "imxdbxqfx3", ID: "rsi", Params: map[string]any{"length": 14.0, "source": "close", "maLength": 14.0},
			Colors: map[string]string{"value": "#7e57c2", "ma": "#f7c600"}, TF: "1D"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SpecsOf:\n got %+v\nwant %+v", got, want)
	}
}

func TestSpecsOfLeavesOutWhatItCantRun(t *testing.T) {
	inds := []state.Indicator{
		{ID: ptr("ema")}, // no uid
		{UID: ptr("i1")}, // no id
		{UID: ptr(""), ID: ptr("ema")},
		{UID: ptr("i2"), ID: ptr("ema"), Params: json.RawMessage(`[1,2]`), Colors: json.RawMessage(`{"value":3,"x":"#fff"}`)},
	}
	got := SpecsOf(inds)
	want := []Spec{{UID: "i2", ID: "ema", Params: map[string]any{}, Colors: map[string]string{"x": "#fff"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SpecsOf:\n got %+v\nwant %+v", got, want)
	}
}
