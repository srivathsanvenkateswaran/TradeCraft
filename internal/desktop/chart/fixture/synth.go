package fixture

import (
	"math"
	"math/rand/v2"
	"strconv"
	"strings"

	"tradecraft/internal/series"
)

// Params describes one generated series. Synth is a pure function of it.
type Params struct {
	Seed1, Seed2       uint64
	Start              int64   // unix seconds of the first bar
	Step               int64   // seconds per bar
	Count              int     // bars returned
	Price              float64 // first open
	Omega, Alpha, Beta float64 // GARCH(1,1): v' = Omega + Alpha*r*r + Beta*v
	Volume             float64 // median volume of a quiet bar
	Gaps               int     // stretches with no bars, 1 to 48 steps each
}

// Hourly is the 50,000-bar series in btcusdt-1h-50k.csv.gz.
var Hourly = Params{Seed1: 2026, Seed2: 1206, Start: 1577836800, Step: 3600, Count: 50000,
	Price: 10000, Omega: 5e-7, Alpha: 0.08, Beta: 0.90, Volume: 1200, Gaps: 12}

// Daily is the series in quant-terminal/test/fixtures/btc-1d.json.
var Daily = Params{Seed1: 2026, Seed2: 1209, Start: 1577836800, Step: 86400, Count: 1000,
	Price: 10000, Omega: 1.8e-5, Alpha: 0.08, Beta: 0.90, Volume: 30000, Gaps: 0}

// The arithmetic below avoids anything that may round differently on amd64 and arm64:
// no Exp, Log or Sin, and every product is wrapped in float64(...) so the compiler
// cannot fuse it with a neighbouring addition into an FMA.

func uniform(r *rand.PCG) float64 { return float64(r.Uint64()>>11) * 0x1p-53 }

// normal is near-normal: twelve uniforms summed, minus six.
func normal(r *rand.PCG) float64 {
	s := 0.0
	for i := 0; i < 12; i++ {
		s += uniform(r)
	}
	return s - 6
}

func round2(x float64) float64 { return math.Round(float64(x*100)) / 100 }
func round3(x float64) float64 { return math.Round(float64(x*1000)) / 1000 }

// Synth returns p.Count bars with ascending times. The stretches p.Gaps asks for are
// skipped: their times pass with no bar.
func Synth(p Params) []series.Candle {
	r := rand.NewPCG(p.Seed1, p.Seed2)

	// Gap positions and lengths are drawn first: one gap per equal slice of the
	// series, 1 to 48 steps each.
	type gap struct{ at, n int }
	gaps := make([]gap, 0, p.Gaps)
	if p.Gaps > 0 {
		slice := p.Count / p.Gaps
		for i := 0; i < p.Gaps; i++ {
			at := i*slice + 1 + int(uniform(r)*float64(slice-1))
			n := 1 + int(uniform(r)*48)
			gaps = append(gaps, gap{at, n})
		}
	}

	v0 := p.Omega / (1 - p.Alpha - p.Beta)
	sd0 := math.Sqrt(v0)
	v := v0
	rPrev := 0.0
	open := p.Price
	floor := p.Price / 50
	t := p.Start
	gi := 0
	out := make([]series.Candle, 0, p.Count)
	for i := 0; i < p.Count; i++ {
		if gi < len(gaps) && gaps[gi].at == i {
			t += int64(gaps[gi].n) * p.Step
			gi++
		}
		v = float64(p.Omega + float64(float64(p.Alpha*rPrev)*rPrev) + float64(p.Beta*v))
		sd := math.Sqrt(v)
		ret := float64(sd * normal(r))
		cl := float64(open * (1 + ret))
		if cl < floor {
			cl = floor + (floor - cl)
		}
		z2 := math.Abs(normal(r))
		z3 := math.Abs(normal(r))
		hi := float64(math.Max(open, cl) * (1 + float64(float64(sd*z2)/2)))
		lo := float64(math.Min(open, cl) * (1 - float64(float64(sd*z3)/2)))
		vol := float64(float64(p.Volume*(0.5+uniform(r))) * (1 + float64(8*float64(math.Abs(ret)/sd0))))

		o2, c2 := round2(open), round2(cl)
		h2 := math.Max(round2(hi), math.Max(o2, c2))
		l2 := math.Min(round2(lo), math.Min(o2, c2))
		if l2 < 0.01 {
			l2 = 0.01
		}
		v3 := round3(vol)
		if v3 < 0.001 {
			v3 = 0.001
		}
		out = append(out, series.Candle{Time: t, Open: o2, High: h2, Low: l2, Close: c2, Volume: v3})
		open = cl
		rPrev = ret
		t += p.Step
	}
	return out
}

func fmtF(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// CSV is the uncompressed fixture file, header first.
func CSV(c []series.Candle) []byte {
	var b strings.Builder
	b.WriteString("time,open,high,low,close,volume\n")
	for _, k := range c {
		b.WriteString(strconv.FormatInt(k.Time, 10))
		for _, f := range [5]float64{k.Open, k.High, k.Low, k.Close, k.Volume} {
			b.WriteByte(',')
			b.WriteString(fmtF(f))
		}
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

// JSON is the daily fixture file: an array of {time, open, high, low, close, volume}
// with no whitespace, as the recorded file had.
func JSON(c []series.Candle) []byte {
	names := [5]string{"open", "high", "low", "close", "volume"}
	var b strings.Builder
	b.WriteByte('[')
	for i, k := range c {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"time":` + strconv.FormatInt(k.Time, 10))
		for j, f := range [5]float64{k.Open, k.High, k.Low, k.Close, k.Volume} {
			b.WriteString(`,"` + names[j] + `":` + fmtF(f))
		}
		b.WriteByte('}')
	}
	b.WriteByte(']')
	return []byte(b.String())
}
