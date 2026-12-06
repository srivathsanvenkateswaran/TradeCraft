package quant

import (
	"math"
	"runtime"
)

// fmaHardware reports whether clang contracts a*b + c for this CPU by default: arm64 always has FMA;
// x86-64 builds of node and Chrome target a baseline without it.
func fmaHardware() bool {
	switch runtime.GOARCH {
	case "arm64", "ppc64", "ppc64le", "s390x", "riscv64", "loong64":
		return true
	}
	return false
}

// V8 computes Math.log and Math.exp with fdlibm (src/base/ieee754.cc), compiled by clang, which
// contracts a*b + c inside one C expression into a fused multiply-add where the CPU has one
// (-ffp-contract=on, the default; arm64 always has FMA). Go's math.Log is a shortened fdlibm and its
// own fusing follows different rules, so it can be an ulp off. These are fdlibm's e_log.c and e_exp.c
// as V8 has them, with math.FMA exactly where clang contracts (the multiply on the left of + or -
// first, else the one on the right) on a CPU with FMA, and every other product rounded on its own.
// TestMathParityWithJS checks them against node: on arm64, exp matches to the bit, and log on all
// but about 2 in 10,000 inputs, where it is one ulp off (some contraction V8's build makes that
// isn't modelled here).

// fma is true where clang contracts for the CPU by default: V8 on arm64. x86-64 builds of node
// target a baseline without FMA, so there the plain expressions are used.
var fma = fmaHardware()

func hiWord(x float64) int32  { return int32(math.Float64bits(x) >> 32) }
func loWord(x float64) uint32 { return uint32(math.Float64bits(x)) }

func withHiWord(x float64, hi uint32) float64 {
	return math.Float64frombits(uint64(hi)<<32 | math.Float64bits(x)&0xffffffff)
}

// madd is a*b + c as clang compiles it: fused when contracting, else rounded twice.
func madd(a, b, c float64) float64 {
	if fma {
		return math.FMA(a, b, c)
	}
	return float64(a*b) + c
}

// jsLog is Math.log.
func jsLog(x float64) float64 {
	const (
		ln2Hi = 6.93147180369123816490e-01
		ln2Lo = 1.90821492927058770002e-10
		two54 = 1.80143985094819840000e+16
		lg1   = 6.666666666666735130e-01
		lg2   = 3.999999999940941908e-01
		lg3   = 2.857142874366239149e-01
		lg4   = 2.222219843214978396e-01
		lg5   = 1.818357216161805012e-01
		lg6   = 1.531383769920937332e-01
		lg7   = 1.479819860511658591e-01
	)
	hx, lx := hiWord(x), loWord(x)
	k := int32(0)
	if hx < 0x00100000 { // x < 2**-1022
		if (hx&0x7fffffff)|int32(lx) == 0 {
			return math.Inf(-1)
		}
		if hx < 0 {
			return math.NaN()
		}
		k -= 54
		x *= two54 // subnormal, scale up
		hx = hiWord(x)
	}
	if hx >= 0x7ff00000 {
		return x + x
	}
	k += (hx >> 20) - 1023
	hx &= 0x000fffff
	i := (hx + 0x95f64) & 0x100000
	x = withHiWord(x, uint32(hx|(i^0x3ff00000))) // normalize x or x/2
	k += i >> 20
	f := x - 1.0
	dk := float64(k)
	if (0x000fffff & (2 + hx)) < 3 { // -2**-20 <= f < 2**-20
		if f == 0 {
			if k == 0 {
				return 0
			}
			return madd(dk, ln2Hi, float64(dk*ln2Lo))
		}
		R := float64(f*f) * madd(-0.33333333333333333, f, 0.5)
		if k == 0 {
			return f - R
		}
		return madd(dk, ln2Hi, -(madd(-dk, ln2Lo, R) - f))
	}
	s := f / (2.0 + f)
	z := s * s
	i = hx - 0x6147a
	w := z * z
	j := 0x6b851 - hx
	t1 := w * madd(w, madd(w, lg6, lg4), lg2)
	t2 := z * madd(w, madd(w, madd(w, lg7, lg5), lg3), lg1)
	i |= j
	R := t2 + t1
	if i > 0 {
		hfsq := float64(0.5*f) * f
		if k == 0 {
			return f - madd(-s, hfsq+R, hfsq)
		}
		return madd(dk, ln2Hi, -((hfsq - madd(s, hfsq+R, float64(dk*ln2Lo))) - f))
	}
	if k == 0 {
		return madd(-s, f-R, f)
	}
	return madd(dk, ln2Hi, -(madd(s, f-R, -float64(dk*ln2Lo)) - f))
}

// jsExp is Math.exp.
func jsExp(x float64) float64 {
	const (
		oThreshold = 7.09782712893383973096e+02
		uThreshold = -7.45133219101941108420e+02
		invln2     = 1.44269504088896338700e+00
		p1         = 1.66666666666666019037e-01
		p2         = -2.77777777770155933842e-03
		p3         = 6.61375632143793436117e-05
		p4         = -1.65339022054652515390e-06
		p5         = 4.13813679705723846039e-08
		e          = 2.718281828459045
		twom1000   = 9.33263618503218878990e-302
		two1023    = 8.988465674311579539e307
	)
	halF := [2]float64{0.5, -0.5}
	ln2HI := [2]float64{6.93147180369123816490e-01, -6.93147180369123816490e-01}
	ln2LO := [2]float64{1.90821492927058770002e-10, -1.90821492927058770002e-10}

	hx := uint32(math.Float64bits(x) >> 32)
	xsb := int32(hx>>31) & 1
	hx &= 0x7fffffff
	var hi, lo float64
	k := int32(0)
	if hx >= 0x40862E42 { // |x| >= 709.78...
		if hx >= 0x7ff00000 {
			if (hx&0xfffff)|loWord(x) != 0 {
				return x + x // NaN
			}
			if xsb == 0 {
				return x
			}
			return 0
		}
		if x > oThreshold {
			return math.Inf(1)
		}
		if x < uThreshold {
			return 0
		}
	}
	switch {
	case hx > 0x3fd62e42: // |x| > 0.5 ln2
		if hx < 0x3FF0A2B2 { // and |x| < 1.5 ln2
			if x == 1.0 {
				return e
			}
			hi = x - ln2HI[xsb]
			lo = ln2LO[xsb]
			k = 1 - xsb - xsb
		} else {
			k = int32(madd(invln2, x, halF[xsb]))
			t := float64(k)
			hi = madd(-t, ln2HI[0], x) // t*ln2HI is exact here
			lo = t * ln2LO[0]
		}
		x = hi - lo
	case hx < 0x3e300000: // |x| < 2**-28
		return 1 + x
	}
	t := x * x
	var twopk float64
	if k >= -1021 {
		twopk = math.Float64frombits(uint64(0x3ff00000+(k<<20)) << 32)
	} else {
		twopk = math.Float64frombits(uint64(0x3ff00000+((k+1000)<<20)) << 32)
	}
	c := madd(-t, madd(t, madd(t, madd(t, madd(t, p5, p4), p3), p2), p1), x)
	if k == 0 {
		return 1 - (float64(x*c)/(c-2.0) - x)
	}
	y := 1 - ((lo - float64(x*c)/(2.0-c)) - hi)
	if k >= -1021 {
		if k == 1024 {
			return y * 2.0 * two1023
		}
		return y * twopk
	}
	return y * twopk * twom1000
}
