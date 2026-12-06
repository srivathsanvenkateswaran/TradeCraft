package jsonx

import (
	"math"
	"testing"
)

func TestNumMatchesJS(t *testing.T) {
	cases := map[float64]string{
		0: "0", 1.5: "1.5", -2: "-2", 1e6: "1000000", 1.5e-7: "1.5e-7",
		1e21: "1e+21", 123456.789: "123456.789", 1e-6: "0.000001",
		math.NaN(): "null", math.Inf(1): "null",
	}
	for v, want := range cases {
		if got := string(Num(v)); got != want {
			t.Errorf("Num(%v) = %s, want %s", v, got, want)
		}
	}
}

func TestMarshalKeepsAmpersand(t *testing.T) {
	b, err := Marshal(map[string]any{"name": "Bajaj Holdings & Investment", "v": F(math.NaN())})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"name":"Bajaj Holdings & Investment","v":null}`; string(b) != want {
		t.Errorf("got %s, want %s", b, want)
	}
}
