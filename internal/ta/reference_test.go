package ta

// Port of quant-terminal/test/reference.test.js: every built-in indicator against a second, deliberately
// naive implementation written straight from TradingView's published Pine formulas. Nothing here uses the
// package's helpers: every window is recomputed from scratch, bar by bar, so a shared bug can't hide.
// Checked on the last 400 bars of the generated daily fixture.

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
)

type refData struct {
	bars                     []series.Candle
	n                        int
	O, H, L, C, V, HL2, HLC3 []float64
	TR                       []float64
}

func newRefData(bars []series.Candle) *refData {
	d := &refData{bars: bars, n: len(bars)}
	d.O = col(bars, func(b series.Candle) float64 { return b.Open })
	d.H = col(bars, func(b series.Candle) float64 { return b.High })
	d.L = col(bars, func(b series.Candle) float64 { return b.Low })
	d.C = col(bars, func(b series.Candle) float64 { return b.Close })
	d.V = col(bars, func(b series.Candle) float64 { return b.Volume })
	d.HL2 = col(bars, func(b series.Candle) float64 { return (b.High + b.Low) / 2 })
	d.HLC3 = col(bars, func(b series.Candle) float64 { return (b.High + b.Low + b.Close) / 3 })
	d.TR = make([]float64, len(bars))
	for i, b := range bars {
		if i == 0 {
			d.TR[i] = b.High - b.Low
		} else {
			d.TR[i] = math.Max(b.High-b.Low, math.Max(math.Abs(b.High-d.C[i-1]), math.Abs(b.Low-d.C[i-1])))
		}
	}
	return d
}

// ---- naive building blocks: each one recomputes its window from scratch ----

func rwin(s []float64, i, n int) []float64 {
	if i-n+1 < 0 {
		return nil
	}
	return s[i-n+1 : i+1]
}

func rallOk(w []float64) bool {
	if w == nil {
		return false
	}
	for _, v := range w {
		if !ok(v) {
			return false
		}
	}
	return true
}

func rmap(s []float64, f func(i int, v float64) float64) []float64 {
	out := make([]float64, len(s))
	for i, v := range s {
		out[i] = f(i, v)
	}
	return out
}

func rsum(w []float64) float64 {
	s := 0.0
	for _, v := range w {
		s += v
	}
	return s
}

func rSMA(s []float64, n int) []float64 {
	return rmap(s, func(i int, _ float64) float64 {
		if w := rwin(s, i, n); rallOk(w) {
			return rsum(w) / float64(n)
		}
		return math.NaN()
	})
}

func rSUM(s []float64, n int) []float64 {
	return rmap(s, func(i int, _ float64) float64 {
		if w := rwin(s, i, n); rallOk(w) {
			return rsum(w)
		}
		return math.NaN()
	})
}

func rWMA(s []float64, n int) []float64 {
	return rmap(s, func(i int, _ float64) float64 {
		w := rwin(s, i, n)
		if !rallOk(w) {
			return math.NaN()
		}
		a, d := 0.0, 0.0
		for k, v := range w {
			a += v * float64(k+1)
			d += float64(k + 1)
		}
		return a / d
	})
}

func rSTDEV(s []float64, n int) []float64 {
	return rmap(s, func(i int, _ float64) float64 {
		w := rwin(s, i, n)
		if !rallOk(w) {
			return math.NaN()
		}
		m := rsum(w) / float64(n)
		a := 0.0
		for _, v := range w {
			a += (v - m) * (v - m)
		}
		return math.Sqrt(a / float64(n))
	})
}

func rDEV(s []float64, n int) []float64 {
	return rmap(s, func(i int, _ float64) float64 {
		w := rwin(s, i, n)
		if !rallOk(w) {
			return math.NaN()
		}
		m := rsum(w) / float64(n)
		a := 0.0
		for _, v := range w {
			a += math.Abs(v - m)
		}
		return a / float64(n)
	})
}

func rHIGHEST(s []float64, n int) []float64 {
	return rmap(s, func(i int, _ float64) float64 {
		if w := rwin(s, i, n); rallOk(w) {
			return slices.Max(w)
		}
		return math.NaN()
	})
}

func rLOWEST(s []float64, n int) []float64 {
	return rmap(s, func(i int, _ float64) float64 {
		if w := rwin(s, i, n); rallOk(w) {
			return slices.Min(w)
		}
		return math.NaN()
	})
}

// rSmooth is Pine's ta.ema / ta.rma: seeded with an SMA of the first full window, then recursive.
func rSmooth(s []float64, n int, alpha float64) []float64 {
	out := nans(len(s))
	prev := math.NaN()
	for i := range s {
		if !ok(s[i]) {
			prev = math.NaN()
			continue
		}
		if !ok(prev) {
			w := rwin(s, i, n)
			if !rallOk(w) {
				continue
			}
			prev = rsum(w) / float64(n)
		} else {
			prev = alpha*s[i] + (1-alpha)*prev
		}
		out[i] = prev
	}
	return out
}

func rEMA(s []float64, n int) []float64 { return rSmooth(s, n, 2/float64(n+1)) }
func rRMA(s []float64, n int) []float64 { return rSmooth(s, n, 1/float64(n)) }

func rCHANGE(s []float64, n int) []float64 {
	return rmap(s, func(i int, v float64) float64 {
		if i >= n {
			return v - s[i-n]
		}
		return math.NaN()
	})
}

func (d *refData) ATR(n int) []float64 { return rRMA(d.TR, n) }

func rRSI(s []float64, n int) []float64 {
	ch := rCHANGE(s, 1)
	u := rRMA(rmap(ch, func(_ int, x float64) float64 {
		if ok(x) {
			return math.Max(x, 0)
		}
		return math.NaN()
	}), n)
	d := rRMA(rmap(ch, func(_ int, x float64) float64 {
		if ok(x) {
			return math.Max(-x, 0)
		}
		return math.NaN()
	}), n)
	return rmap(u, func(i int, x float64) float64 {
		switch {
		case d[i] == 0:
			return 100
		case x == 0:
			return 0
		}
		return 100 - 100/(1+x/d[i])
	})
}

func radd(a, b []float64) []float64 {
	return rmap(a, func(i int, v float64) float64 { return v + b[i] })
}
func rsub(a, b []float64) []float64 {
	return rmap(a, func(i int, v float64) float64 { return v - b[i] })
}
func rmul(a []float64, k float64) []float64 {
	return rmap(a, func(_ int, v float64) float64 { return v * k })
}

// chopAngle is Chop Zone's angle in whole degrees: the EMA slope as an angle, negative when the 34 EMA is
// falling. acos(1 / sqrt(1 + y^2)) is atan(|y|), so this uses the arctangent form.
func (d *refData) chopAngle() []float64 {
	e, hh, ll := rEMA(d.C, 34), rHIGHEST(d.H, 30), rLOWEST(d.L, 30)
	return rmap(d.C, func(i int, _ float64) float64 {
		if i == 0 {
			return math.NaN()
		}
		y := ((e[i-1] - e[i]) / d.HLC3[i]) * ((25 / (hh[i] - ll[i])) * ll[i])
		deg := jsRound((180 * math.Atan(math.Abs(y))) / math.Pi)
		if y > 0 {
			return -deg
		}
		return deg
	})
}

func rroc(c []float64, n int) []float64 {
	return rmap(c, func(i int, v float64) float64 {
		if i >= n {
			return (100 * (v - c[i-n])) / c[i-n]
		}
		return math.NaN()
	})
}

type refSet = map[string][]float64

// ---- TradingView's formulas, one per indicator; nil where another test below covers it ----
func (d *refData) refs() map[string]func() refSet {
	C, H, L, O, V, HL2, HLC3, TR, N := d.C, d.H, d.L, d.O, d.V, d.HL2, d.HLC3, d.TR, d.n
	bars := d.bars
	var refs map[string]func() refSet
	dmi := func() refSet {
		up := rCHANGE(H, 1)
		dn := rmap(rCHANGE(L, 1), func(_ int, x float64) float64 { return -x })
		pdm := rmap(up, func(i int, u float64) float64 {
			if !ok(u) {
				return math.NaN()
			}
			if u > dn[i] && u > 0 {
				return u
			}
			return 0
		})
		mdm := rmap(dn, func(i int, x float64) float64 {
			if !ok(x) {
				return math.NaN()
			}
			if x > up[i] && x > 0 {
				return x
			}
			return 0
		})
		tr := rRMA(rmap(TR, func(i int, t float64) float64 {
			if i == 0 {
				return math.NaN()
			}
			return t
		}), 14)
		plus := rmap(rRMA(pdm, 14), func(i int, x float64) float64 { return (100 * x) / tr[i] })
		minus := rmap(rRMA(mdm, 14), func(i int, x float64) float64 { return (100 * x) / tr[i] })
		dx := rmap(plus, func(i int, p float64) float64 {
			s := p + minus[i]
			if s == 0 {
				s = 1
			}
			return (100 * math.Abs(p-minus[i])) / s
		})
		return refSet{"adx": rRMA(dx, 14), "plus": plus, "minus": minus}
	}
	bbtrend := func() refSet {
		band := func(n int) (m, u, l []float64) {
			m, sd := rSMA(C, n), rSTDEV(C, n)
			return m, radd(m, rmul(sd, 2)), rsub(m, rmul(sd, 2))
		}
		sm, su, sl := band(20)
		_, lu, ll := band(50)
		return refSet{"value": rmap(sm, func(i int, m float64) float64 {
			return ((math.Abs(sl[i]-ll[i]) - math.Abs(su[i]-lu[i])) / m) * 100
		})}
	}
	adLine := func() []float64 {
		s := 0.0
		return col(bars, func(b series.Candle) float64 {
			if b.High != b.Low {
				s += ((2*b.Close - b.Low - b.High) / (b.High - b.Low)) * b.Volume
			}
			return s
		})
	}
	refs = map[string]func() refSet{
		"sma": func() refSet { return refSet{"value": rSMA(C, 20)} },
		"ema": func() refSet { return refSet{"value": rEMA(C, 9)} },
		"wma": func() refSet { return refSet{"value": rWMA(C, 20)} },
		"vwma": func() refSet {
			pv := rmap(C, func(i int, c float64) float64 { return c * V[i] })
			sv := rSMA(V, 20)
			return refSet{"value": rmap(rSMA(pv, 20), func(i int, x float64) float64 { return x / sv[i] })}
		},
		"hma": func() refSet {
			return refSet{"value": rWMA(rsub(rmul(rWMA(C, 10), 2), rWMA(C, 20)), int(math.Floor(math.Sqrt(20))))}
		},
		"dema": func() refSet {
			e := rEMA(C, 20)
			return refSet{"value": rsub(rmul(e, 2), rEMA(e, 20))}
		},
		"tema": func() refSet {
			e1 := rEMA(C, 20)
			e2 := rEMA(e1, 20)
			e3 := rEMA(e2, 20)
			return refSet{"value": radd(rmul(rsub(e1, e2), 3), e3)}
		},
		"smma": func() refSet { return refSet{"value": rRMA(C, 20)} },
		"alma": func() refSet {
			n, m, s := 20, 0.85*19, 20.0/6
			return refSet{"value": rmap(C, func(i int, _ float64) float64 {
				if i < n-1 {
					return math.NaN()
				}
				norm, sum := 0.0, 0.0
				for k := 0; k < n; k++ {
					w := math.Exp(-((float64(k) - m) * (float64(k) - m)) / (2 * s * s))
					norm += w
					sum += C[i-(n-1-k)] * w
				}
				return sum / norm
			})}
		},
		"lsma": func() refSet {
			return refSet{"value": rmap(C, func(i int, _ float64) float64 {
				w := rwin(C, i, 20)
				if w == nil {
					return math.NaN()
				}
				mx, my := 9.5, rsum(w)/20
				num, den := 0.0, 0.0
				for k, y := range w {
					num += (float64(k) - mx) * (y - my)
					den += (float64(k) - mx) * (float64(k) - mx)
				}
				return my + (num/den)*(19-mx)
			})}
		},
		"macross": func() refSet { return refSet{"fast": rSMA(C, 9), "slow": rSMA(C, 21)} },
		"ribbon": func() refSet {
			return refSet{"m20": rSMA(C, 20), "m50": rSMA(C, 50), "m100": rSMA(C, 100), "m200": rSMA(C, 200)}
		},
		"vwap": func() refSet { return refSet{"value": HLC3} }, // daily bars: every bar is its own session
		"bb": func() refSet {
			b, sd := rSMA(C, 20), rSTDEV(C, 20)
			return refSet{"upper": radd(b, rmul(sd, 2)), "basis": b, "lower": rsub(b, rmul(sd, 2))}
		},
		"bbpb": func() refSet {
			b, sd := rSMA(C, 20), rSTDEV(C, 20)
			return refSet{"value": rmap(C, func(i int, c float64) float64 { return (c - (b[i] - 2*sd[i])) / (4 * sd[i]) })}
		},
		"bbw": func() refSet {
			b, sd := rSMA(C, 20), rSTDEV(C, 20)
			return refSet{"value": rmap(b, func(i int, x float64) float64 { return ((4 * sd[i]) / x) * 100 })}
		},
		"kc": func() refSet {
			b, a := rEMA(C, 20), d.ATR(10)
			return refSet{"upper": radd(b, rmul(a, 2)), "basis": b, "lower": rsub(b, rmul(a, 2))}
		},
		"donchian": func() refSet {
			u, l := rHIGHEST(H, 20), rLOWEST(L, 20)
			return refSet{"upper": u, "lower": l, "basis": rmap(u, func(i int, x float64) float64 { return (x + l[i]) / 2 })}
		},
		"envelope": func() refSet {
			b := rSMA(C, 20)
			return refSet{"upper": rmul(b, 1.1), "basis": b, "lower": rmul(b, 0.9)}
		},
		"atr":   func() refSet { return refSet{"value": d.ATR(14)} },
		"stdev": func() refSet { return refSet{"value": rSTDEV(C, 20)} },
		"hv": func() refSet {
			lr := rmap(C, func(i int, c float64) float64 {
				if i == 0 {
					return math.NaN()
				}
				return math.Log(c / C[i-1])
			})
			return refSet{"value": rmap(rSTDEV(lr, 10), func(_ int, x float64) float64 { return 100 * x * math.Sqrt(365) })}
		},
		"rsi": func() refSet {
			r := rRSI(C, 14)
			return refSet{"value": r, "ma": rSMA(r, 14)}
		},
		"stoch": func() refSet {
			hh, ll := rHIGHEST(H, 14), rLOWEST(L, 14)
			k := rmap(C, func(i int, c float64) float64 { return (100 * (c - ll[i])) / (hh[i] - ll[i]) })
			return refSet{"k": k, "d": rSMA(k, 3)}
		},
		"stochrsi": func() refSet {
			r := rRSI(C, 14)
			hh, ll := rHIGHEST(r, 14), rLOWEST(r, 14)
			k := rSMA(rmap(r, func(i int, x float64) float64 { return (100 * (x - ll[i])) / (hh[i] - ll[i]) }), 3)
			return refSet{"k": k, "d": rSMA(k, 3)}
		},
		"macd": func() refSet {
			m := rsub(rEMA(C, 12), rEMA(C, 26))
			s := rEMA(m, 9)
			return refSet{"macd": m, "signal": s, "hist": rsub(m, s)}
		},
		"cci": func() refSet {
			s, dv := rSMA(HLC3, 20), rDEV(HLC3, 20)
			return refSet{"value": rmap(HLC3, func(i int, x float64) float64 { return (x - s[i]) / (0.015 * dv[i]) })}
		},
		"willr": func() refSet {
			hh, ll := rHIGHEST(H, 14), rLOWEST(L, 14)
			return refSet{"value": rmap(C, func(i int, c float64) float64 { return (100 * (c - hh[i])) / (hh[i] - ll[i]) })}
		},
		"roc": func() refSet { return refSet{"value": rroc(C, 9)} },
		"mom": func() refSet { return refSet{"value": rCHANGE(C, 10)} },
		"mfi": func() refSet {
			ch := rCHANGE(HLC3, 1)
			flow := func(take func(float64) bool) []float64 {
				return rmap(HLC3, func(i int, x float64) float64 {
					if take(ch[i]) {
						return x * V[i]
					}
					if ok(ch[i]) {
						return 0
					}
					return math.NaN()
				})
			}
			up := rSUM(flow(func(c float64) bool { return c > 0 }), 14)
			dn := rSUM(flow(func(c float64) bool { return c < 0 }), 14)
			return refSet{"value": rmap(up, func(i int, u float64) float64 { return 100 - 100/(1+u/dn[i]) })}
		},
		"cmo": func() refSet {
			m := rCHANGE(C, 1)
			s1 := rSUM(rmap(m, func(_ int, x float64) float64 { return math.Max(x, 0) }), 9)
			s2 := rSUM(rmap(m, func(_ int, x float64) float64 { return math.Max(-x, 0) }), 9)
			return refSet{"value": rmap(s1, func(i int, a float64) float64 { return (100 * (a - s2[i])) / (a + s2[i]) })}
		},
		"trix": func() refSet {
			lc := rmap(C, func(_ int, c float64) float64 { return math.Log(c) })
			return refSet{"value": rmul(rCHANGE(rEMA(rEMA(rEMA(lc, 18), 18), 18), 1), 10000)}
		},
		"ao": func() refSet { return refSet{"value": rsub(rSMA(HL2, 5), rSMA(HL2, 34))} },
		"uo": func() refSet {
			pc := rmap(C, func(i int, _ float64) float64 {
				if i == 0 {
					return math.NaN()
				}
				return C[i-1]
			})
			lo := rmap(L, func(i int, l float64) float64 { return jsMin(l, pc[i]) })
			hi := rmap(H, func(i int, h float64) float64 { return jsMax(h, pc[i]) })
			bp := rmap(C, func(i int, c float64) float64 { return c - lo[i] })
			tr := rmap(hi, func(i int, h float64) float64 { return h - lo[i] })
			avg := func(n int) []float64 {
				st := rSUM(tr, n)
				return rmap(rSUM(bp, n), func(i int, x float64) float64 { return x / st[i] })
			}
			a7, a14, a28 := avg(7), avg(14), avg(28)
			return refSet{"value": rmap(a7, func(i int, x float64) float64 { return (100 * (4*x + 2*a14[i] + a28[i])) / 7 })}
		},
		"tsi": func() refSet {
			pc := rCHANGE(C, 1)
			ds := func(s []float64) []float64 { return rEMA(rEMA(s, 25), 13) }
			den := ds(rmap(pc, func(_ int, x float64) float64 { return math.Abs(x) }))
			t := rmap(ds(pc), func(i int, x float64) float64 { return (100 * x) / den[i] })
			return refSet{"value": t, "signal": rEMA(t, 13)}
		},
		"ppo": func() refSet {
			f, s := rEMA(C, 12), rEMA(C, 26)
			v := rmap(f, func(i int, x float64) float64 { return (100 * (x - s[i])) / s[i] })
			return refSet{"value": v, "signal": rEMA(v, 9)}
		},
		"coppock": func() refSet { return refSet{"value": rWMA(radd(rroc(C, 14), rroc(C, 11)), 10)} },
		"elder": func() refSet {
			e := rEMA(C, 13)
			return refSet{"bull": rsub(H, e), "bear": rsub(L, e)}
		},
		"bop": func() refSet {
			return refSet{"value": rmap(C, func(i int, c float64) float64 { return (c - O[i]) / (H[i] - L[i]) })}
		},
		"dmi": dmi,
		"adx": func() refSet { return refSet{"adx": dmi()["adx"]} },
		"aroon": func() refSet {
			pos := func(s []float64, better func(v, best float64) bool) []float64 {
				return rmap(s, func(i int, _ float64) float64 {
					w := rwin(s, i, 15)
					if w == nil {
						return math.NaN()
					}
					k := 0
					for j, v := range w {
						if better(v, w[k]) {
							k = j
						}
					}
					return (100 * float64(k)) / 14
				})
			}
			return refSet{
				"up":   pos(H, func(v, b float64) bool { return v >= b }),
				"down": pos(L, func(v, b float64) bool { return v <= b }),
			}
		},
		"vortex": func() refSet {
			vmp := rSUM(rmap(H, func(i int, h float64) float64 {
				if i == 0 {
					return math.NaN()
				}
				return math.Abs(h - L[i-1])
			}), 14)
			vmm := rSUM(rmap(L, func(i int, l float64) float64 {
				if i == 0 {
					return math.NaN()
				}
				return math.Abs(l - H[i-1])
			}), 14)
			str := rSUM(TR, 14)
			return refSet{
				"plus":  rmap(vmp, func(i int, x float64) float64 { return x / str[i] }),
				"minus": rmap(vmm, func(i int, x float64) float64 { return x / str[i] }),
			}
		},
		"chop": func() refSet {
			s, hh, ll := rSUM(TR, 14), rHIGHEST(H, 14), rLOWEST(L, 14)
			return refSet{"value": rmap(s, func(i int, x float64) float64 {
				return (100 * math.Log10(x/(hh[i]-ll[i]))) / math.Log10(14)
			})}
		},
		"mass": func() refSet {
			span := rsub(H, L)
			e1 := rEMA(span, 9)
			e2 := rEMA(e1, 9)
			return refSet{"value": rSUM(rmap(e1, func(i int, x float64) float64 { return x / e2[i] }), 10)}
		},
		"psar": nil, // matched to technicalindicators, and a step-by-step test lives in indicators.test.js
		"supertrend": func() refSet {
			a := d.ATR(10)
			up, down := make([]float64, 0, N), make([]float64, 0, N)
			pu, pl, pst := math.NaN(), math.NaN(), math.NaN()
			for i := 0; i < N; i++ {
				if !ok(a[i]) {
					up, down = append(up, math.NaN()), append(down, math.NaN())
					continue
				}
				u, l := HL2[i]+3*a[i], HL2[i]-3*a[i]
				if ok(pl) && !(l > pl || C[i-1] < pl) {
					l = pl
				}
				if ok(pu) && !(u < pu || C[i-1] > pu) {
					u = pu
				}
				var dir float64
				switch {
				case !ok(pst):
					dir = 1
				case pst == pu:
					dir = 1
					if C[i] > u {
						dir = -1
					}
				default:
					dir = -1
					if C[i] < l {
						dir = 1
					}
				}
				st := u
				if dir == -1 {
					st = l
				}
				if dir == -1 {
					up, down = append(up, st), append(down, math.NaN())
				} else {
					up, down = append(up, math.NaN()), append(down, st)
				}
				pu, pl, pst = u, l, st
			}
			return refSet{"up": up, "down": down}
		},
		"ichimoku": func() refSet {
			mid := func(n int) []float64 {
				h, l := rHIGHEST(H, n), rLOWEST(L, n)
				return rmap(h, func(i int, x float64) float64 { return (x + l[i]) / 2 })
			}
			return refSet{"conversion": mid(9), "base": mid(26)}
		},
		"pivots": func() refSet {
			// Daily bars, auto period = month: levels for a month come from the previous calendar month.
			mk := func(t int64) int {
				u := time.Unix(t, 0).UTC()
				return u.Year()*12 + int(u.Month()) - 1
			}
			out := refSet{}
			keys := []string{"p", "r1", "s1", "r2", "s2", "r3", "s3"}
			for _, k := range keys {
				out[k] = make([]float64, 0, N)
			}
			for _, b := range bars {
				var prev []series.Candle
				for _, x := range bars {
					if mk(x.Time) == mk(b.Time)-1 {
						prev = append(prev, x)
					}
				}
				if len(prev) == 0 || mk(bars[0].Time) == mk(b.Time)-1 {
					for _, k := range keys {
						out[k] = append(out[k], math.NaN())
					}
					continue
				}
				h, l := math.Inf(-1), math.Inf(1)
				for _, x := range prev {
					h, l = math.Max(h, x.High), math.Min(l, x.Low)
				}
				c := prev[len(prev)-1].Close
				P := (h + l + c) / 3
				out["p"] = append(out["p"], P)
				out["r1"] = append(out["r1"], 2*P-l)
				out["s1"] = append(out["s1"], 2*P-h)
				out["r2"] = append(out["r2"], P+h-l)
				out["s2"] = append(out["s2"], P-(h-l))
				out["r3"] = append(out["r3"], h+2*(P-l))
				out["s3"] = append(out["s3"], l-2*(h-P))
			}
			return out
		},
		"volume": func() refSet { return refSet{"value": V, "ma": rSMA(V, 20)} },
		"obv": func() refSet {
			s := 0.0
			return refSet{"value": rmap(C, func(i int, c float64) float64 {
				switch {
				case i == 0:
				case c > C[i-1]:
					s += V[i]
				case c < C[i-1]:
					s -= V[i]
				}
				return s
			})}
		},
		"cmf": func() refSet {
			ad := col(bars, func(b series.Candle) float64 {
				if b.High == b.Low {
					return 0
				}
				return ((2*b.Close - b.Low - b.High) / (b.High - b.Low)) * b.Volume
			})
			sv := rSUM(V, 20)
			return refSet{"value": rmap(rSUM(ad, 20), func(i int, x float64) float64 { return x / sv[i] })}
		},
		"ad": func() refSet { return refSet{"value": adLine()} },
		"pvt": func() refSet {
			s := 0.0
			return refSet{"value": rmap(C, func(i int, c float64) float64 {
				if i == 0 {
					return math.NaN()
				}
				s += ((c - C[i-1]) / C[i-1]) * V[i]
				return s
			})}
		},
		"eom": func() refSet {
			ch := rCHANGE(HL2, 1)
			return refSet{"value": rSMA(rmap(ch, func(i int, x float64) float64 { return (10000 * x * (H[i] - L[i])) / V[i] }), 14)}
		},
		"patterns": nil, // markers, not a series
		"rsibars":  nil, // candle colours, checked in indicators_test.go
		"vpvr":     nil, // drawn by the chart, checked in the volume profile test below
		"markov":   nil, // checked in the Markov regime test below
		"avwap":    nil, // checked in the anchored VWAP test below
		"svp":      nil, // drawn by the chart, checked in the session volume profile test below
		"frvp":     nil, // drawn by the chart, checked in the fixed range volume profile test below
		"pdhl": func() refSet {
			// Daily bars, period = day: each bar shows the bar before it.
			return refSet{
				"high": rmap(H, func(i int, _ float64) float64 {
					if i == 0 {
						return math.NaN()
					}
					return H[i-1]
				}),
				"low": rmap(L, func(i int, _ float64) float64 {
					if i == 0 {
						return math.NaN()
					}
					return L[i-1]
				}),
			}
		},
		"chaikinosc": func() refSet {
			adl := adLine()
			return refSet{"value": rsub(rEMA(adl, 3), rEMA(adl, 10))}
		},
		"cks": func() refSet {
			a := d.ATR(10)
			fh := rmap(rHIGHEST(H, 10), func(i int, x float64) float64 { return x - a[i] })
			fl := rmap(rLOWEST(L, 10), func(i int, x float64) float64 { return x + a[i] })
			return refSet{"stopShort": rHIGHEST(fh, 9), "stopLong": rLOWEST(fl, 9)}
		},
		"chopzone": func() refSet { // the colours are checked below
			return refSet{"value": rmap(d.chopAngle(), func(_ int, a float64) float64 {
				if ok(a) {
					return 1
				}
				return math.NaN()
			})}
		},
		"crsi": func() refSet {
			// Streak by looking back for the run of same-direction closes, rather than carrying a counter.
			streak := rmap(C, func(i int, c float64) float64 {
				dd := 0.0
				if i > 0 {
					dd = jsSign(c - C[i-1])
				}
				k := 0
				for dd != 0 && i-k >= 1 && jsSign(C[i-k]-C[i-k-1]) == dd {
					k++
				}
				return dd * float64(k)
			})
			roc1 := rmap(C, func(i int, c float64) float64 {
				if i == 0 {
					return math.NaN()
				}
				return (100 * (c - C[i-1])) / C[i-1]
			})
			rank := rmap(roc1, func(i int, x float64) float64 {
				if i < 100 {
					return math.NaN()
				}
				w := roc1[i-100 : i]
				if !rallOk(w) {
					return math.NaN()
				}
				n := 0
				for _, y := range w {
					if y <= x {
						n++
					}
				}
				return float64(n)
			})
			a, b := rRSI(C, 3), rRSI(streak, 2)
			return refSet{"value": rmap(C, func(i int, _ float64) float64 { return (a[i] + b[i] + rank[i]) / 3 })}
		},
		"dpo": func() refSet {
			ma := rSMA(C, 21) // close - the average from floor(21 / 2) + 1 = 11 bars back
			return refSet{"value": rmap(C, func(i int, c float64) float64 {
				if i < 11 {
					return math.NaN()
				}
				return c - ma[i-11]
			})}
		},
		"efi": func() refSet {
			return refSet{"value": rEMA(rmap(rCHANGE(C, 1), func(i int, x float64) float64 { return x * V[i] }), 13)}
		},
		"fisher": func() refSet {
			hi, lo := rHIGHEST(HL2, 9), rLOWEST(HL2, 9)
			fisher := nans(N)
			v, f := 0.0, 0.0
			for i := 0; i < N; i++ {
				if !ok(hi[i]) {
					continue
				}
				r := 0.0
				if hi[i] != lo[i] {
					r = (HL2[i] - lo[i]) / (hi[i] - lo[i])
				}
				v = 0.66*(r-0.5) + 0.67*v
				if v > 0.99 {
					v = 0.999
				} else if v < -0.99 {
					v = -0.999
				}
				f = math.Atanh(v) + 0.5*f // 0.5 * ln((1 + v) / (1 - v)) is atanh(v)
				fisher[i] = f
			}
			return refSet{"fisher": fisher, "trigger": rmap(fisher, func(i int, _ float64) float64 {
				if i == 0 {
					return math.NaN()
				}
				return fisher[i-1]
			})}
		},
		"kvo": func() refSet {
			sv := rmap(rCHANGE(HLC3, 1), func(i int, x float64) float64 {
				if x >= 0 {
					return V[i]
				}
				return -V[i]
			})
			k := rsub(rEMA(sv, 34), rEMA(sv, 55))
			return refSet{"kvo": k, "signal": rEMA(k, 13)}
		},
		"kst": func() refSet {
			sr := func(r, s int) []float64 { return rSMA(rroc(C, r), s) }
			k := radd(radd(sr(10, 10), rmul(sr(15, 10), 2)), radd(rmul(sr(20, 10), 3), rmul(sr(30, 15), 4)))
			return refSet{"kst": k, "signal": rSMA(k, 9)}
		},
		"mcginley": func() refSet {
			e := rEMA(C, 14)
			mg := math.NaN()
			return refSet{"value": rmap(C, func(i int, c float64) float64 {
				if ok(mg) {
					mg = mg + (c-mg)/(14*math.Pow(c/mg, 4))
				} else {
					mg = e[i]
				}
				return mg
			})}
		},
		"netvol": func() refSet {
			return refSet{"value": rmap(C, func(i int, c float64) float64 {
				switch {
				case i > 0 && c > C[i-1]:
					return V[i]
				case i > 0 && c < C[i-1]:
					return -V[i]
				}
				return 0
			})}
		},
		"pivotshl": nil, // markers, checked in the pivot high/low test below
		"rvgi": func() refSet {
			sw := func(s []float64) []float64 {
				return rmap(s, func(i int, _ float64) float64 {
					if i < 3 {
						return math.NaN()
					}
					return (s[i-3] + 2*s[i-2] + 2*s[i-1] + s[i]) / 6
				})
			}
			num, den := rSUM(sw(rsub(C, O)), 10), rSUM(sw(rsub(H, L)), 10)
			v := rmap(num, func(i int, x float64) float64 { return x / den[i] })
			return refSet{"value": v, "signal": sw(v)}
		},
		"rvi": func() refSet {
			sd, ch := rSTDEV(C, 10), rCHANGE(C, 1)
			up := rEMA(rmap(ch, func(i int, x float64) float64 {
				if x <= 0 {
					return 0
				}
				return sd[i]
			}), 14)
			dn := rEMA(rmap(ch, func(i int, x float64) float64 {
				if x > 0 {
					return 0
				}
				return sd[i]
			}), 14)
			return refSet{"value": rmap(up, func(i int, u float64) float64 { return (100 * u) / (u + dn[i]) })}
		},
		"rci": func() refSet {
			// These closes never tie inside a 9-bar window, so Spearman's 6 * sum(d^2) form is exact here.
			return refSet{"value": rmap(C, func(i int, _ float64) float64 {
				w := rwin(C, i, 9)
				if w == nil {
					return math.NaN()
				}
				d2 := 0.0
				for k, x := range w {
					rank := 1
					for _, y := range w {
						if y < x {
							rank++
						}
					}
					diff := float64(rank - (k + 1))
					d2 += diff * diff
				}
				return 100 * (1 - (6*d2)/(9*(81-1)))
			})}
		},
		"smiergodic": func() refSet {
			pc := rCHANGE(C, 1)
			num := rEMA(rEMA(pc, 5), 20)
			den := rEMA(rEMA(rmap(pc, func(_ int, x float64) float64 { return math.Abs(x) }), 5), 20)
			smi := rmap(num, func(i int, x float64) float64 { return x / den[i] })
			sig := rEMA(smi, 5)
			return refSet{"smi": smi, "signal": sig, "osc": rsub(smi, sig)}
		},
		"vstop": func() refSet {
			a := d.ATR(20)
			up, down := nans(N), nans(N)
			hiC, loC, trendUp, stop := C[0], C[0], true, math.NaN()
			for i := 0; i < N; i++ {
				m := TR[i]
				if ok(a[i]) {
					m = 2 * a[i]
				}
				hiC, loC = math.Max(hiC, C[i]), math.Min(loC, C[i])
				switch {
				case !ok(stop):
					stop = C[i]
				case trendUp:
					stop = math.Max(stop, hiC-m)
				default:
					stop = math.Min(stop, loC+m)
				}
				nowUp := C[i]-stop >= 0
				if nowUp != trendUp {
					hiC, loC = C[i], C[i]
					if nowUp {
						stop = hiC - m
					} else {
						stop = loC + m
					}
				}
				trendUp = nowUp
				if trendUp {
					up[i] = stop
				} else {
					down[i] = stop
				}
			}
			return refSet{"up": up, "down": down}
		},
		"volosc": func() refSet {
			f, s := rEMA(V, 5), rEMA(V, 10)
			return refSet{"value": rmap(f, func(i int, x float64) float64 { return (100 * (x - s[i])) / s[i] })}
		},
		"alligator": func() refSet {
			// Each line is drawn that many bars ahead of the bar it was computed on.
			ahead := func(s []float64, k int) []float64 {
				return rmap(s, func(i int, _ float64) float64 {
					if i >= k {
						return s[i-k]
					}
					return math.NaN()
				})
			}
			return refSet{"jaw": ahead(rRMA(HL2, 13), 8), "teeth": ahead(rRMA(HL2, 8), 5), "lips": ahead(rRMA(HL2, 5), 3)}
		},
		"fractals": nil, // markers, checked in the Williams fractals test below
		"zigzag":   nil, // checked in the Zig Zag tests below
		"twap": func() refSet { // daily bars: every bar is its own day
			return refSet{"value": col(bars, func(b series.Candle) float64 { return (b.Open + b.High + b.Low + b.Close) / 4 })}
		},
		"bbtrend": bbtrend,
		"trendstrength": func() refSet {
			// r = (n*sum(xy) - sum(x)*sum(y)) / sqrt((n*sum(x^2) - sum(x)^2) * (n*sum(y^2) - sum(y)^2)), x = 0..13
			return refSet{"value": rmap(C, func(i int, _ float64) float64 {
				w := rwin(C, i, 14)
				if w == nil {
					return math.NaN()
				}
				var sx, sy, sxy, sxx, syy float64
				for x, y := range w {
					fx := float64(x)
					sx += fx
					sy += y
					sxy += fx * y
					sxx += fx * fx
					syy += y * y
				}
				return (14*sxy - sx*sy) / math.Sqrt((14*sxx-sx*sx)*(14*syy-sy*sy))
			})}
		},
		"guppy": func() refSet {
			out := refSet{}
			for _, n := range []int{3, 5, 8, 10, 12, 15, 30, 35, 40, 45, 50, 60} {
				out["ema"+strconv.Itoa(n)] = rEMA(C, n)
			}
			return out
		},
	}
	return refs
}

func TestReferenceCoversEveryBuiltin(t *testing.T) {
	refs := newRefData(btc(t)).refs()
	var missing []string
	for _, d := range All() {
		if _, has := refs[d.ID]; !has && !strings.HasPrefix(d.ID, "custom:") {
			missing = append(missing, d.ID)
		}
	}
	if len(missing) > 0 {
		t.Errorf("no reference for %v", missing)
	}
}

func TestReferenceMatchesTradingViewFormulas(t *testing.T) {
	bars := btc(t)
	d := newRefData(bars)
	refs := d.refs()
	ids := make([]string, 0, len(refs))
	for id := range refs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		ref := refs[id]
		if ref == nil {
			continue
		}
		t.Run(id, func(t *testing.T) {
			ours := mustCompute(t, id, bars, nil)
			for key, want := range ref() {
				got, has := ours.Series[key]
				if !has {
					t.Errorf("%s.%s missing", id, key)
					continue
				}
				compared := 0
				for i := d.n - 400; i < d.n; i++ {
					if !ok(want[i]) {
						continue
					}
					if !ok(got[i]) {
						t.Errorf("%s.%s[%d] is %v, expected %v", id, key, i, got[i], want[i])
						continue
					}
					if math.Abs(got[i]-want[i]) > 1e-7*math.Max(1, math.Abs(want[i])) {
						t.Errorf("%s.%s[%d] = %v, expected %v", id, key, i, got[i], want[i])
					}
					compared++
				}
				if compared <= 100 {
					t.Errorf("%s.%s only had %d comparable bars", id, key, compared)
				}
			}
		})
	}
}

// Volume profile: every bar's volume lands in the rows its range covers, and the value area holds at
// least the asked-for share of the total.
func TestVolumeProfileConservesVolume(t *testing.T) {
	bars := btc(t)
	sample := bars[len(bars)-200:]
	prof := VolumeProfileOf(sample, 24, 70)
	if prof == nil {
		t.Fatal("no profile")
	}
	total, want := rsum(prof.Total), 0.0
	for _, b := range sample {
		want += b.Volume
	}
	if math.Abs(total-want)/want >= 1e-9 {
		t.Errorf("volume lost or invented: %v vs %v", total, want)
	}
	if va := rsum(prof.Total[prof.VALow : prof.VAHigh+1]); va/total < 0.7 {
		t.Errorf("value area holds %v", va/total)
	}
	if !(prof.VALow <= prof.POC && prof.POC <= prof.VAHigh) {
		t.Errorf("POC %d outside the value area %d..%d", prof.POC, prof.VALow, prof.VAHigh)
	}
	if prof.Total[prof.POC] != slices.Max(prof.Total) {
		t.Error("POC is not the busiest row")
	}
}

// VolumeProfileInto gives what VolumeProfileOf gives, in the slices the profile has when they are long
// enough, so that a chart can compute one in every frame without garbage.
func TestVolumeProfileIntoReusesItsSlices(t *testing.T) {
	bars := btc(t)
	var p Profile
	for _, span := range [][2]int{{0, 200}, {200, 260}, {300, 301}, {0, 0}} {
		sample := bars[len(bars)-400+span[0] : len(bars)-400+span[1]]
		want := VolumeProfileOf(sample, 24, 70)
		ok := VolumeProfileInto(&p, sample, 24, 70)
		if ok != (want != nil) {
			t.Fatalf("bars %v: ok %v, VolumeProfileOf %v", span, ok, want)
		}
		if ok && !reflect.DeepEqual(p, *want) {
			t.Errorf("bars %v: %+v, want %+v", span, p, *want)
		}
	}
	sample := bars[len(bars)-200:]
	VolumeProfileInto(&p, sample, 24, 70)
	if n := testing.AllocsPerRun(20, func() { VolumeProfileInto(&p, sample, 24, 70) }); n != 0 {
		t.Errorf("%v allocations with slices long enough", n)
	}
}

// Markov regime: states follow the trailing-return rule, odds are probabilities, and no bar uses a
// transition that hadn't happened yet.
func TestMarkovRegimeNeverLooksAhead(t *testing.T) {
	bars := btc(t)
	params := map[string]any{"lookback": 20, "threshold": 5, "minHistory": 50}
	r := mustCompute(t, "markov", bars, params)
	state, signal, pbull, pbear := r.Get("state"), r.Get("signal"), r.Get("pbull"), r.Get("pbear")
	for i := 20; i < len(bars); i++ {
		ret := bars[i].Close/bars[i-20].Close - 1
		want := 0.0
		if ret >= 0.05 {
			want = 1
		} else if ret <= -0.05 {
			want = -1
		}
		if state[i] != want {
			t.Errorf("state[%d] = %v, want %v", i, state[i], want)
		}
		if ok(signal[i]) {
			if !(pbull[i] >= 0 && pbull[i] <= 1 && pbear[i] >= 0 && pbear[i] <= 1) {
				t.Errorf("odds at %d are not probabilities", i)
			}
			if math.Abs(signal[i]-(pbull[i]-pbear[i])) >= 1e-12 {
				t.Errorf("signal[%d] is not pbull - pbear", i)
			}
		}
	}
	cut := mustCompute(t, "markov", bars[:600], params).Get("signal")
	for i := 0; i < 600; i++ {
		if ok(cut[i]) && math.Abs(cut[i]-signal[i]) >= 1e-12 {
			t.Errorf("bar %d changed when later bars were added", i)
		}
	}
}

func TestAnchoredVWAP(t *testing.T) {
	bars := btc(t)
	a := 200
	r := mustCompute(t, "avwap", bars, map[string]any{"anchor": bars[a].Time, "source": "hlc3", "band1": 1, "band2": 2})
	for i := 0; i < a; i++ {
		if !math.IsNaN(r.Get("value")[i]) {
			t.Errorf("nothing before the anchor (bar %d)", i)
		}
	}
	h := func(b series.Candle) float64 { return (b.High + b.Low + b.Close) / 3 }
	if math.Abs(r.Get("value")[a]-h(bars[a])) >= 1e-9 {
		t.Error("the anchor bar is its own price")
	}
	pv, pv2, v := 0.0, 0.0, 0.0
	for i := a; i < a+60; i++ {
		pv += h(bars[i]) * bars[i].Volume
		pv2 += h(bars[i]) * h(bars[i]) * bars[i].Volume
		v += bars[i].Volume
		vw := pv / v
		sd := math.Sqrt(math.Max(0, pv2/v-vw*vw))
		if math.Abs(r.Get("value")[i]-vw) >= 1e-6*vw {
			t.Errorf("value at %d", i)
		}
		if !(math.Abs(r.Get("upper1")[i]-(vw+sd)) < 1e-6*vw && math.Abs(r.Get("lower2")[i]-(vw-2*sd)) < 1e-6*vw) {
			t.Errorf("bands at %d", i)
		}
	}
	later := mustCompute(t, "avwap", bars, map[string]any{"anchor": bars[len(bars)-1].Time + 86400, "source": "hlc3", "band1": 1, "band2": 0})
	for _, x := range later.Get("value") {
		if !math.IsNaN(x) {
			t.Fatal("an anchor after the last bar draws nothing")
		}
	}
	none := mustCompute(t, "avwap", bars, map[string]any{"anchor": 0, "source": "hlc3", "band1": 0, "band2": 0})
	if first := slices.IndexFunc(none.Get("value"), func(x float64) bool { return !math.IsNaN(x) }); first != len(bars)-150 {
		t.Errorf("no anchor yet: starts at %d, want 150 bars back", first)
	}
	for _, x := range none.Get("upper1") {
		if !math.IsNaN(x) {
			t.Fatal("band 0 is off")
		}
	}
}

func TestSessionVolumeProfile(t *testing.T) {
	bars := btc(t)
	// Daily bars grouped by month: every session is one calendar month and they tile the bars with no gaps
	// or overlaps.
	sessions := ProfileSessions(bars, "month")
	if len(sessions) <= 12 {
		t.Errorf("only %d monthly sessions", len(sessions))
	}
	for i, s := range sessions {
		if PeriodKey(bars[s.From].Time, "month") != PeriodKey(bars[s.To].Time, "month") {
			t.Errorf("session %d spans months", i)
		}
		if i > 0 && s.From != sessions[i-1].To+1 {
			t.Errorf("session %d doesn't start right after the last", i)
		}
	}
	if sessions[len(sessions)-1].To != len(bars)-1 {
		t.Error("the last session doesn't end at the last bar")
	}
	// A session's profile is the same as a plain profile of just its bars.
	s := sessions[5]
	prof := VolumeProfileOf(bars[s.From:s.To+1], 24, 70)
	if prof == nil || !(prof.POC >= prof.VALow && prof.POC <= prof.VAHigh) {
		t.Error("POC sits inside the value area")
	}
	// Auto picks days for intraday charts, months on the daily chart, years on weekly and slower.
	for _, c := range []struct {
		choice string
		tf     int64
		want   string
	}{{"Auto", 3600, "day"}, {"Auto", 86400, "month"}, {"Auto", 7 * 86400, "year"}, {"Week", 3600, "week"}} {
		if got := ProfilePeriod(c.choice, c.tf); got != c.want {
			t.Errorf("ProfilePeriod(%q, %d) = %q, want %q", c.choice, c.tf, got, c.want)
		}
	}
}

func TestFixedRangeVolumeProfile(t *testing.T) {
	bars := btc(t)
	r := mustCompute(t, "frvp", bars, map[string]any{"from": bars[100].Time, "to": bars[160].Time, "rows": 24, "width": 100, "valueArea": 70})
	if r.RangeProfile == nil || r.RangeProfile.From != float64(bars[100].Time) {
		t.Errorf("rangeProfile %+v", r.RangeProfile)
	}
	span := func(from, to int64) any {
		s, ok := RangeSpan(bars, from, to)
		if !ok {
			return nil
		}
		return s
	}
	if got := span(bars[100].Time, bars[160].Time); got != (Span{100, 160}) {
		t.Errorf("span %v", got)
	}
	// Same as a plain profile of just those bars.
	if a := VolumeProfileOf(bars[100:161], 24, 70); a == nil || !(a.POC >= a.VALow && a.POC <= a.VAHigh) {
		t.Error("POC inside the value area")
	}
	// End left at 0 makes it anchored: from the start to the latest bar.
	if got := span(bars[100].Time, 0); got != (Span{100, len(bars) - 1}) {
		t.Errorf("anchored span %v", got)
	}
	// Ends given the wrong way round still work; a start after the last bar draws nothing.
	if got := span(bars[160].Time, bars[100].Time); got != (Span{100, 160}) {
		t.Errorf("swapped span %v", got)
	}
	if got := span(bars[len(bars)-1].Time+86400, 0); got != nil {
		t.Errorf("late start: %v", got)
	}
	// No start picked yet: the last 150 bars, like Anchored VWAP.
	if got := span(0, 0); got != (Span{len(bars) - 150, len(bars) - 1}) {
		t.Errorf("no start: %v", got)
	}
}

func breakIndexes(b []bool) []int {
	out := []int{}
	for i, x := range b {
		if x {
			out = append(out, i)
		}
	}
	return out
}

func TestPreviousDayHighLowOnIntradayBars(t *testing.T) {
	t0 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC).Unix()
	hl := [][2]float64{{10, 5}, {12, 7}, {11, 6}, {9, 4}, {20, 15}, {18, 16}, {17, 14}, {19, 13}, {30, 25}}
	six := make([]series.Candle, len(hl))
	for i, x := range hl {
		six[i] = series.Candle{Time: t0 + int64(i)*6*3600, Open: x[1], High: x[0], Low: x[1], Close: x[0], Volume: 1}
	}
	r := mustCompute(t, "pdhl", six, nil)
	for _, x := range r.Get("high")[:4] {
		if !math.IsNaN(x) {
			t.Error("nothing before day two")
		}
	}
	if got := r.Get("high")[4:8]; !reflect.DeepEqual(got, []float64{12, 12, 12, 12}) {
		t.Errorf("high %v", got)
	}
	if got := r.Get("low")[4:8]; !reflect.DeepEqual(got, []float64{4, 4, 4, 4}) {
		t.Errorf("low %v", got)
	}
	if r.Get("high")[8] != 20 || r.Get("low")[8] != 13 {
		t.Errorf("day three: %v %v", r.Get("high")[8], r.Get("low")[8])
	}
	if got := breakIndexes(r.Breaks); !reflect.DeepEqual(got, []int{0, 4, 8}) {
		t.Errorf("breaks %v", got)
	}
	w := mustCompute(t, "pdhl", six, map[string]any{"period": "week"})
	for _, x := range w.Get("high") {
		if !math.IsNaN(x) {
			t.Error("one week of bars has no previous week")
		}
	}
}

func TestHistogramColoursFollowTheirRules(t *testing.T) {
	bars := btc(t)
	d := newRefData(bars)
	chop, ang := mustCompute(t, "chopzone", bars, nil), d.chopAngle()
	up := []struct {
		t float64
		c string
	}{{5, "#26C6DA"}, {3.57, "#43A047"}, {2.14, "#A5D6A7"}, {0.71, "#009688"}}
	down := []struct {
		t float64
		c string
	}{{-5, "#D50000"}, {-3.57, "#E91E63"}, {-2.14, "#FF6D00"}, {-0.71, "#FFB74D"}}
	want := func(a float64) string {
		for _, u := range up {
			if a >= u.t {
				return u.c
			}
		}
		for _, x := range down {
			if a <= x.t {
				return x.c
			}
		}
		return "#FDD835"
	}
	palette := map[string]bool{}
	for i := 0; i < d.n; i++ {
		if ok(ang[i]) {
			if chop.Colors[i] != want(ang[i]) {
				t.Errorf("chopzone colour at %d: %s, want %s", i, chop.Colors[i], want(ang[i]))
			}
			palette[chop.Colors[i]] = true
		}
	}
	if len(palette) < 5 {
		t.Errorf("the fixture should visit most of the palette, saw %d", len(palette))
	}

	nv := mustCompute(t, "netvol", bars, nil)
	for i := 1; i < d.n; i++ {
		if d.C[i] == d.C[i-1] {
			continue
		}
		rose := d.C[i] > d.C[i-1]
		wantV, wantC := -d.V[i], "rgba(239,83,80,0.6)"
		if rose {
			wantV, wantC = d.V[i], "rgba(38,166,154,0.6)"
		}
		if nv.Get("value")[i] != wantV || nv.Colors[i] != wantC {
			t.Errorf("netvol at %d: %v %s", i, nv.Get("value")[i], nv.Colors[i])
		}
	}

	bt, ref := mustCompute(t, "bbtrend", bars, nil), d.refs()["bbtrend"]()["value"]
	for i := 0; i < d.n; i++ {
		if !ok(ref[i]) {
			continue
		}
		wantC := "#ef5350"
		if ref[i] >= 0 {
			wantC = "#26a69a"
		}
		if bt.Colors[i] != wantC {
			t.Errorf("bbtrend colour at %d", i)
		}
	}
}

func TestDPOCentered(t *testing.T) {
	bars := btc(t)
	d := newRefData(bars)
	ma := rSMA(d.C, 21)
	r := mustCompute(t, "dpo", bars, map[string]any{"centered": "On"}).Get("value")
	if len(r) != d.n {
		t.Fatalf("%d values", len(r))
	}
	for i := d.n - 400; i < d.n-11; i++ {
		if !near(r[i], d.C[i]-ma[i+11], 1e-7) {
			t.Errorf("dpo[%d] = %v", i, r[i])
		}
	}
	for _, x := range r[d.n-11:] {
		if !math.IsNaN(x) {
			t.Error("the newest 11 bars have no average ahead of them yet")
		}
	}
}

func TestAlligatorRunsPastTheLastBar(t *testing.T) {
	bars := btc(t)
	d := newRefData(bars)
	N := d.n
	r := mustCompute(t, "alligator", bars, nil)
	if r.ExtendBars == nil || *r.ExtendBars != 8 {
		t.Errorf("extendBars %v", r.ExtendBars)
	}
	if got := []int{len(r.Get("jaw")), len(r.Get("teeth")), len(r.Get("lips"))}; !reflect.DeepEqual(got, []int{N + 8, N + 5, N + 3}) {
		t.Errorf("lengths %v", got)
	}
	for _, c := range []struct {
		key    string
		length int
		k      int
	}{{"jaw", 13, 8}, {"teeth", 8, 5}, {"lips", 5, 3}} {
		line := rRMA(d.HL2, c.length)
		for j := 0; j < c.k; j++ {
			if !near(r.Get(c.key)[N+j], line[N-c.k+j], 1e-7) {
				t.Errorf("%s tail %d", c.key, j)
			}
		}
	}
}

func TestTWAPStartsOverEachPeriod(t *testing.T) {
	t0 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC).Unix() // a Monday
	px := []float64{10, 20, 30, 40, 100, 200, 300, 400, 1000}
	hours := []int64{0, 6, 12, 18, 24, 30, 36, 42, 7 * 24}
	six := make([]series.Candle, len(px))
	for i, p := range px {
		six[i] = series.Candle{Time: t0 + hours[i]*3600, Open: p, High: p, Low: p, Close: p, Volume: 1}
	}
	day := mustCompute(t, "twap", six, nil)
	if !reflect.DeepEqual(day.Get("value"), []float64{10, 15, 20, 25, 100, 150, 200, 250, 1000}) {
		t.Errorf("day %v", day.Get("value"))
	}
	if got := breakIndexes(day.Breaks); !reflect.DeepEqual(got, []int{4, 8}) {
		t.Errorf("day breaks %v", got)
	}
	week := mustCompute(t, "twap", six, map[string]any{"anchor": "week"})
	rounded := make([]float64, 8)
	for i, x := range week.Get("value")[:8] {
		rounded[i] = jsRound(x*1e6) / 1e6
	}
	if !reflect.DeepEqual(rounded, []float64{10, 15, 20, 25, 40, 66.666667, 100, 137.5}) {
		t.Errorf("week %v", rounded)
	}
	if week.Get("value")[8] != 1000 {
		t.Errorf("week[8] = %v", week.Get("value")[8])
	}
	if got := breakIndexes(week.Breaks); !reflect.DeepEqual(got, []int{8}) {
		t.Errorf("week breaks %v", got)
	}
	month := mustCompute(t, "twap", six, map[string]any{"anchor": "month"})
	if !near(month.Get("value")[8], 2100.0/9, 1e-7) {
		t.Errorf("month[8] = %v", month.Get("value")[8])
	}
	if got := breakIndexes(month.Breaks); len(got) != 0 {
		t.Errorf("month breaks %v", got)
	}
}

func TestVWAPOnDailyBars(t *testing.T) {
	t0 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC).Unix() // a Monday
	daily := make([]series.Candle, 6)
	for i := range daily {
		p := float64(10 * (i + 1))
		daily[i] = series.Candle{Time: t0 + int64(i)*86400, Open: p, High: p, Low: p, Close: p, Volume: 1}
	}
	day := mustCompute(t, "vwap", daily, nil)
	if !reflect.DeepEqual(day.Get("value"), []float64{10, 20, 30, 40, 50, 60}) {
		t.Errorf("day %v", day.Get("value"))
	}
	if len(breakIndexes(day.Breaks)) != 0 {
		t.Error("no breaks when each session is one bar")
	}
	week := mustCompute(t, "vwap", daily, map[string]any{"anchor": "week"})
	if !reflect.DeepEqual(week.Get("value"), []float64{10, 15, 20, 25, 30, 35}) {
		t.Errorf("week %v", week.Get("value"))
	}
	hourly := make([]series.Candle, 4)
	for i, h := range []int64{0, 6, 24, 30} {
		p := float64(i + 1)
		hourly[i] = series.Candle{Time: t0 + h*3600, Open: p, High: p, Low: p, Close: p, Volume: 1}
	}
	if got := mustCompute(t, "vwap", hourly, nil).Breaks; !reflect.DeepEqual(got, []bool{false, false, true, false}) {
		t.Errorf("hourly breaks %v", got)
	}
}

func markerIndex(bars []series.Candle, m Marker) int {
	return slices.IndexFunc(bars, func(b series.Candle) bool { return b.Time == m.Time })
}

func TestPivotPointsHighLow(t *testing.T) {
	b := hand([]float64{5, 6, 9, 7, 6, 6, 8, 10, 10, 7, 7}, []float64{4, 5, 8, 6, 5, 5, 7, 9, 3, 6, 6})
	var got []string
	for _, m := range mustCompute(t, "pivotshl", b, map[string]any{"left": 2, "right": 2}).Markers {
		got = append(got, fmt.Sprintf("%d %s %s", markerIndex(b, m), m.Position, m.Text))
	}
	want := []string{
		"2 aboveBar 9",
		"4 belowBar 5",  // bar 5 has the same low, but the earlier bar wins
		"7 aboveBar 10", // so does bar 8 with the same high
		"8 belowBar 3",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("pivots %v, want %v", got, want)
	}
	// On the fixture data every marker is the extreme of its own window of left + right + 1 bars.
	bars := btc(t)
	ms := mustCompute(t, "pivotshl", bars, nil).Markers
	if len(ms) <= 10 {
		t.Errorf("only %d pivots", len(ms))
	}
	for _, k := range ms {
		c := markerIndex(bars, k)
		if !(c >= 10 && c+10 < len(bars)) {
			t.Errorf("pivot at %d needs ten bars on each side", c)
			continue
		}
		w := bars[c-10 : c+11]
		text, _ := strconv.ParseFloat(k.Text, 64)
		if k.Position == "aboveBar" {
			if slices.Max(col(w, func(x series.Candle) float64 { return x.High })) != text {
				t.Errorf("pivot high at %d is not the window's highest", c)
			}
		} else if slices.Min(col(w, func(x series.Candle) float64 { return x.Low })) != text {
			t.Errorf("pivot low at %d is not the window's lowest", c)
		}
	}
}

func TestWilliamsFractals(t *testing.T) {
	b := hand(
		[]float64{15, 16, 19, 17, 16, 16, 18, 18, 17, 16, 15, 14},
		[]float64{6, 5, 4, 5, 3, 4, 5, 5, 2, 2, 4, 5},
	)
	var got []string
	for _, m := range mustCompute(t, "fractals", b, nil).Markers {
		got = append(got, fmt.Sprintf("%d %s %s", markerIndex(b, m), m.Position, m.Shape))
	}
	want := []string{
		"2 aboveBar arrowDown",
		"4 belowBar arrowUp",
		"7 aboveBar arrowDown", // bar 6 matches its high, bar 7 still counts
		"9 belowBar arrowUp",   // bar 8 matches its low, bar 9 still counts
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fractals %v, want %v", got, want)
	}
	// Bar 6 (high 18) is not a fractal: bar 7 is no lower. Bar 8 (low 2) is not either: bar 9 is no higher.
	for _, g := range got {
		if strings.HasPrefix(g, "6 ") || strings.HasPrefix(g, "8 ") {
			t.Errorf("bar 6 or 8 marked: %s", g)
		}
	}
	bars := btc(t)
	real := mustCompute(t, "fractals", bars, nil).Markers
	if len(real) <= 50 {
		t.Errorf("only %d fractals", len(real))
	}
	for _, m := range real {
		if markerIndex(bars, m) > len(bars)-3 {
			t.Error("the newest two bars carry no fractal")
		}
	}
}

func TestZigZag(t *testing.T) {
	z := func(p []float64, deviation, depth float64) []float64 {
		return mustCompute(t, "zigzag", closesToBars(p), map[string]any{"deviation": deviation, "depth": depth}).Get("value")
	}
	nan := math.NaN()
	same := func(got, want []float64) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%d values, want %d", len(got), len(want))
		}
		for i, w := range want {
			if math.IsNaN(w) != math.IsNaN(got[i]) || (!math.IsNaN(w) && !near(got[i], w, 1e-7)) {
				t.Errorf("bar %d: %v, expected %v", i, got[i], w)
			}
		}
	}
	// Pivots: high 109 (bar 3), low 94 (7), high 117 (11), then the open leg down to 99 (15).
	same(z([]float64{100, 102, 105, 109, 107, 103, 97, 94, 99, 105, 111, 117, 114, 108, 103, 99, 100, 101}, 10, 3),
		[]float64{nan, nan, nan, 109, 105.25, 101.5, 97.75, 94, 99.75, 105.5, 111.25, 117, 112.5, 108, 103.5, 99, nan, nan})
	// A 10% swing that is too close to the last pivot is ignored with depth 3 and kept with depth 1.
	same(z([]float64{100, 120, 105, 130, 100}, 10, 3), []float64{100, 110, 120, 130, 100})
	same(z([]float64{100, 120, 105, 130, 100}, 10, 1), []float64{100, 120, 105, 130, 100})
	// Falling through the last low before a pivot can be confirmed moves that low down.
	same(z([]float64{100, 120, 90, 95, 100, 105}, 10, 3), []float64{nan, nan, 90, 95, 100, 105})
	same(z([]float64{100, 120, 90, 95, 100, 105}, 10, 1), []float64{100, 120, 90, 95, 100, 105})
	same(z([]float64{100, 80, 110, 105, 100, 95}, 10, 3), []float64{nan, nan, 110, 105, 100, 95})
	same(z([]float64{100, 80, 110, 105, 100, 95}, 10, 1), []float64{100, 80, 110, 105, 100, 95})
	same(z([]float64{100, 101, 102, 101, 100}, 10, 3), []float64{nan, nan, nan, nan, nan})

	// On the fixture data the legs alternate, each is at least 5% of the pivot it leaves, and confirmed pivots sit
	// 10+ bars apart.
	bars := btc(t)
	v := mustCompute(t, "zigzag", bars, nil).Get("value")
	first := slices.IndexFunc(v, ok)
	last := len(v) - 1
	for !ok(v[last]) {
		last--
	}
	turns := []int{first}
	for i := first + 1; i < last; i++ {
		if jsSign(v[i]-v[i-1]) != jsSign(v[i+1]-v[i]) {
			turns = append(turns, i)
		}
	}
	turns = append(turns, last)
	if len(turns) <= 10 {
		t.Errorf("only %d turning points", len(turns))
	}
	for k := 0; k+1 < len(turns); k++ {
		a, b := v[turns[k]], v[turns[k+1]]
		if math.Abs(b-a)/a < 0.05-1e-9 {
			t.Errorf("leg %d moves %v%%", k, (100*(b-a))/a)
		}
		if k+2 < len(turns) {
			if turns[k+1]-turns[k] < 10 {
				t.Errorf("pivots %d and %d are %d bars apart", k, k+1, turns[k+1]-turns[k])
			}
			if jsSign(b-a) == jsSign(v[turns[k+2]]-b) {
				t.Errorf("legs %d and %d go the same way", k, k+1)
			}
		}
	}
}

func TestFisherTransformSettles(t *testing.T) {
	upP, downP := make([]float64, 80), make([]float64, 80)
	for i := range upP {
		upP[i], downP[i] = 100+float64(i), 200-float64(i)
	}
	limit := 2 * math.Atanh(0.999) // fish = atanh(0.999) + 0.5 * fish settles at twice that
	if got := mustCompute(t, "fisher", closesToBars(upP), nil).Get("fisher")[79]; !near(got, limit, 1e-7) {
		t.Errorf("up: %v, want %v", got, limit)
	}
	if got := mustCompute(t, "fisher", closesToBars(downP), nil).Get("fisher")[79]; !near(got, -limit, 1e-7) {
		t.Errorf("down: %v, want %v", got, -limit)
	}
}

func TestConnorsRSIPercentRank(t *testing.T) {
	// Alternating closes repeat the same two rates of change exactly.
	cl := []float64{100, 110, 100, 110, 100, 110, 100, 110}
	streak := []float64{0, 1, -1, 1, -1, 1, -1, 1}
	crsi := mustCompute(t, "crsi", closesToBars(cl), map[string]any{"rankLength": 2}).Get("value")
	price := mustCompute(t, "rsi", closesToBars(cl), map[string]any{"length": 3, "maLength": 0}).Get("value")
	run := mustCompute(t, "rsi", closesToBars(rmap(streak, func(_ int, s float64) float64 { return 100 + s })), map[string]any{"length": 2, "maLength": 0}).Get("value")
	// At bar 5 the move is +10%; the two before it are -9.09% and +10%, both at or below it: 100.
	if got := 3*crsi[5] - price[5] - run[5]; !near(got, 100, 1e-7) {
		t.Errorf("bar 5 rank %v, want 100", got)
	}
	// -9.09% against +10% and -9.09%: one at or below
	if got := 3*crsi[6] - price[6] - run[6]; !near(got, 50, 1e-7) {
		t.Errorf("bar 6 rank %v, want 50", got)
	}
}

func TestRankCorrelationTies(t *testing.T) {
	rci := func(cs []float64) float64 {
		return mustCompute(t, "rci", closesToBars(cs), map[string]any{"length": 4}).Get("value")[3]
	}
	// Price ranks 1, 2.5, 2.5, 4 against time ranks 1..4: r = 4.5 / sqrt(5 * 4.5) = sqrt(0.9).
	if got := rci([]float64{1, 2, 2, 3}); !near(got, 100*math.Sqrt(0.9), 1e-7) {
		t.Errorf("ties: %v", got)
	}
	if got := rci([]float64{1, 2, 3, 4}); !near(got, 100, 1e-7) {
		t.Errorf("rising: %v", got)
	}
	if got := rci([]float64{4, 3, 2, 1}); !near(got, -100, 1e-7) {
		t.Errorf("falling: %v", got)
	}
}

func TestChandeKrollStopStartsWhenBothWindowsAreFull(t *testing.T) {
	// ATR and the 10-bar extreme need 10 bars, the stop needs 9 of those
	r := mustCompute(t, "cks", btc(t), nil)
	if got := slices.IndexFunc(r.Get("stopShort"), ok); got != 17 {
		t.Errorf("stopShort starts at %d", got)
	}
	if got := slices.IndexFunc(r.Get("stopLong"), ok); got != 17 {
		t.Errorf("stopLong starts at %d", got)
	}
}

// Each line of the ribbon has the kind of average its own input says.
func TestRibbonTypes(t *testing.T) {
	bars := btc(t)
	d := newRefData(bars)
	pv := rmap(d.C, func(i int, c float64) float64 { return c * d.V[i] })
	vol := rSMA(d.V, 200)
	r := mustCompute(t, "ribbon", bars, map[string]any{"type1": "EMA", "type2": "SMMA (RMA)", "type3": "WMA", "type4": "VWMA"})
	want := refSet{
		"m20": rEMA(d.C, 20), "m50": rRMA(d.C, 50), "m100": rWMA(d.C, 100),
		"m200": rmap(rSMA(pv, 200), func(i int, x float64) float64 { return x / vol[i] }),
	}
	for key, want := range want {
		for i := 300; i < d.n; i++ {
			if got := r.Get(key)[i]; !near(got, want[i], 1e-9) {
				t.Fatalf("%s at bar %d: %v, want %v", key, i, got, want[i])
			}
		}
	}
}
