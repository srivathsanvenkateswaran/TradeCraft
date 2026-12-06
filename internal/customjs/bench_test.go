package customjs

import (
	"os"
	"path/filepath"
	"testing"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// Custom indicators on 50,000 bars, here and in node. Each benchmark also runs the same file in node
// (when it is installed) and reports node's time per op as node-ns/op.
//
//	go test ./internal/customjs -run '^$' -bench . -benchtime 20x

var benchFiles = map[string]string{
	// ta.ema and ta.crossover (Go-backed here) plus a JS loop over the bars.
	"ema-cross.js": `export default {
  name: 'EMA cross',
  inputs: [{ key: 'fast', type: 'int', default: 12 }, { key: 'slow', type: 'int', default: 26 }],
  outputs: [{ key: 'fast' }, { key: 'slow' }, { key: 'spread', kind: 'histogram' }],
  calc(bars, p, ta) {
    const close = ta.source(bars, 'close');
    const fast = ta.ema(close, p.fast), slow = ta.ema(close, p.slow);
    const up = ta.crossover(fast, slow);
    const spread = new Array(bars.length);
    const markers = [];
    for (let i = 0; i < bars.length; i++) {
      spread[i] = fast[i] - slow[i];
      if (up[i]) markers.push({ time: bars[i].time, position: 'belowBar', shape: 'arrowUp', text: 'X' });
    }
    return { fast, slow, spread, markers };
  },
};`,
	// The EMA itself written in JS: the interpreter does all the work.
	"ema-loop.js": `function ema(src, n) {
  const out = new Array(src.length).fill(NaN), a = 2 / (n + 1);
  let prev = NaN, sum = 0, count = 0;
  for (let i = 0; i < src.length; i++) {
    const v = src[i];
    if (Number.isNaN(prev)) { sum += v; if (++count === n) out[i] = prev = sum / n; continue; }
    out[i] = prev = a * v + (1 - a) * prev;
  }
  return out;
}
export default {
  name: 'EMA in JS',
  inputs: [{ key: 'length', type: 'int', default: 20 }],
  calc(bars, p) { return { value: ema(bars.map((b) => b.close), p.length) }; },
};`,
}

func benchCustom(b *testing.B, file string, path string) {
	bars := synth(50000)
	id := "custom:bench-" + file
	register(b, path, id)
	if _, err := ta.Compute(id, bars, nil); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ta.Compute(id, bars, nil); err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	abs, _ := filepath.Abs(path)
	out, ok := runNode(b, map[string][]series.Candle{"bars": bars}, nil, &nodeBench{File: abs, Set: "bars", Params: map[string]any{}, Runs: 20})
	if ok && out.Bench != nil {
		b.ReportMetric(out.Bench.NsPerOp, "node-ns/op")
	}
}

func writeBenchFile(b *testing.B, name string) string {
	f := filepath.Join(b.TempDir(), name)
	if err := os.WriteFile(f, []byte(benchFiles[name]), 0o644); err != nil {
		b.Fatal(err)
	}
	return f
}

func BenchmarkEMACross50k(b *testing.B) {
	benchCustom(b, "ema-cross.js", writeBenchFile(b, "ema-cross.js"))
}
func BenchmarkEMALoop50k(b *testing.B) {
	benchCustom(b, "ema-loop.js", writeBenchFile(b, "ema-loop.js"))
}
func BenchmarkTrendSignals50k(b *testing.B) {
	benchCustom(b, "trend-signals.js", trendSignalsFile)
}
