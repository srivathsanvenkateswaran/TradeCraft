package customjs

import (
	"fmt"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// reuser keeps its typed arrays from one call to the next, as an indicator does that saves allocations.
const reuser = `
const buf = new Float64Array(300), small = new Int32Array(1), map = new Map([["k", small]]);
export default { name: "Reuser", calc: (bars) => {
	bars.forEach((b, i) => { buf[i] = b.close; });
	small[0] = bars[0].close;
	const res = { value: buf.subarray(0, bars.length), deep: { list: [small, "s"] }, map };
	res.self = res;
	return res;
} };`

// flat is 300 bars of which every price is p.
func flat(p float64) []series.Candle {
	bars := make([]series.Candle, 300)
	for i := range bars {
		bars[i] = series.Candle{Time: 60 * int64(i+1), Open: p, High: p, Low: p, Close: p}
	}
	return bars
}

// A result is the caller's: the next call, which runs in the same runtime, doesn't change it.
func TestAResultIsntTheRuntimesMemory(t *testing.T) {
	spec, err := LoadSource(filepath.Join(t.TempDir(), "reuser.js"), "custom:reuser", reuser)
	if err != nil {
		t.Fatal(err)
	}
	calc := spec["calc"].(ta.RawCalcFunc)
	first, err := calc(flat(1), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := calc(flat(2), nil); err != nil {
		t.Fatal(err)
	}
	res := first.(map[string]any)
	if v := res["value"].([]float64); len(v) != 300 || v[0] != 1 || v[299] != 1 {
		t.Errorf("the line starts with %v and has %d values", v[0], len(v))
	}
	if got := res["deep"].(map[string]any)["list"]; !reflect.DeepEqual(got, []any{[]int32{1}, "s"}) {
		t.Errorf("in a list: %v", got)
	}
	if got := res["map"]; !reflect.DeepEqual(got, [][2]any{{"k", []int32{1}}}) {
		t.Errorf("in a Map: %v", got)
	}
	if self := res["self"].(map[string]any); reflect.ValueOf(self).Pointer() != reflect.ValueOf(res).Pointer() {
		t.Error("the object that has itself has another")
	}
}

// Charts that compute the same indicator at once each get their own values. With -race this also finds a
// result that is read while its runtime has gone on.
func TestConcurrentCallsOfAReuser(t *testing.T) {
	registerCode(t, "custom:test-reuser", reuser)
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for g := range 16 {
		wg.Go(func() {
			bars := flat(float64(g + 1))
			for range 60 {
				res, err := ta.Compute("custom:test-reuser", bars, nil)
				if err != nil {
					errs <- err
					return
				}
				for i, v := range res.Series["value"] {
					if v != float64(g+1) {
						errs <- fmt.Errorf("chart %d has %v at bar %d", g+1, v, i)
						return
					}
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}
