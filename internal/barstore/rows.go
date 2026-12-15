package barstore

import (
	"math"
	"slices"

	"tradecraft/internal/series"
)

// appendRows adds cs as 48-byte records: the time and five float64s, little-endian.
func appendRows(b []byte, cs []series.Candle) []byte {
	for _, c := range cs {
		b = le.AppendUint64(b, uint64(c.Time))
		for _, v := range [...]float64{c.Open, c.High, c.Low, c.Close, c.Volume} {
			b = le.AppendUint64(b, math.Float64bits(v))
		}
	}
	return b
}

func fromRows(cs []series.Candle, b []byte) {
	for i := range cs {
		r := b[i*recordLen:][:recordLen]
		cs[i] = series.Candle{Time: int64(le.Uint64(r)), Open: number(r[8:]), High: number(r[16:]), Low: number(r[24:]),
			Close: number(r[32:]), Volume: number(r[40:])}
	}
}

func number(b []byte) float64 { return math.Float64frombits(le.Uint64(b)) }

// appendPacked adds cs as a compressed file has them, in as many bytes as appendRows, but so that gzip makes
// less of them and reads them in half the time: a number is kept as the bits that differ from one near it (an
// open from the close before, the other prices from the open, a time as the seconds since the last), and the
// first bytes of all numbers of a column stand together, then the second ones, and so on. Nothing is rounded.
func appendPacked(b []byte, cs []series.Candle) []byte {
	n, at := len(cs), len(b)
	b = slices.Grow(b, n*recordLen)[:at+n*recordLen]
	var time, last uint64
	for i, c := range cs {
		open := math.Float64bits(c.Open)
		close := math.Float64bits(c.Close)
		for col, v := range [...]uint64{uint64(c.Time) - time, open ^ last, math.Float64bits(c.High) ^ open,
			math.Float64bits(c.Low) ^ open, close ^ open, math.Float64bits(c.Volume)} {
			for j := range 8 {
				b[at+(col*8+j)*n+i] = byte(v >> (8 * j))
			}
		}
		time, last = uint64(c.Time), close
	}
	return b
}

// fromPacked needs room for six numbers a bar in bits.
func fromPacked(cs []series.Candle, b []byte, bits []uint64) {
	n := len(cs)
	var cols [6][]uint64
	column := func(col int, out []uint64) {
		p := b[col*8*n:][:8*n]
		p0, p1, p2, p3 := p[:n], p[n:][:n], p[2*n:][:n], p[3*n:][:n]
		p4, p5, p6, p7 := p[4*n:][:n], p[5*n:][:n], p[6*n:][:n], p[7*n:][:n]
		for i := range out {
			out[i] = uint64(p0[i]) | uint64(p1[i])<<8 | uint64(p2[i])<<16 | uint64(p3[i])<<24 |
				uint64(p4[i])<<32 | uint64(p5[i])<<40 | uint64(p6[i])<<48 | uint64(p7[i])<<56
		}
	}
	for col := range cols {
		cols[col] = bits[col*n:][:n]
		column(col, cols[col])
	}
	var time, last uint64
	for i := range cs {
		time += cols[0][i]
		open := cols[1][i] ^ last
		last = cols[4][i] ^ open
		cs[i] = series.Candle{Time: int64(time), Open: math.Float64frombits(open), High: math.Float64frombits(cols[2][i] ^ open),
			Low: math.Float64frombits(cols[3][i] ^ open), Close: math.Float64frombits(last), Volume: math.Float64frombits(cols[5][i])}
	}
}
