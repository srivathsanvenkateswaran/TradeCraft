package providers

import (
	"time"

	"tradecraft/internal/series"
)

// A forex day on tradingview.com runs from 17:00 New York time to 17:00 the next day, and takes the date of the
// day it ends on: FX:EURUSD's bar of Monday 21 Dec 2026 opened at 22:00 UTC on Sunday 20 Dec (21:00 UTC in New
// York's summer). Its 2h, 4h and other bars of whole hours count from that 17:00 too: 22:00, 02:00, 06:00 UTC
// in the winter. Measured 21 Dec 2026 on FX:EURUSD's 1D, 1W, 1M, 2h and 4h charts, winter and summer.
//
// fxDayStamp is the trade date of the forex day that t is in, as UTC midnight, like every daily bar in the app.
func fxDayStamp(t int64) int64 {
	l := time.Unix(t, 0).In(newYork)
	date := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
	if l.Hour() >= 17 {
		date = date.AddDate(0, 0, 1)
	}
	return date.Unix()
}

// fxDayStart is when the forex day whose trade date is stamped at UTC midnight day begins: 17:00 New York time
// the evening before.
func fxDayStart(day int64) int64 {
	d := time.Unix(day, 0).UTC().AddDate(0, 0, -1)
	return time.Date(d.Year(), d.Month(), d.Day(), 17, 0, 0, 0, newYork).Unix()
}

// fxSessionHours is whether a forex chart of tf is made from hourly bars on New York's day: 2h, 4h, 12h and the
// other whole numbers of hours that divide a day, and the daily, weekly and monthly charts.
func fxSessionHours(tf series.TF) bool {
	if tf.Seconds >= 86400 {
		return true
	}
	return tf.Seconds > 3600 && tf.Seconds%3600 == 0 && 86400%tf.Seconds == 0
}

// fxResample makes ascending hourly bars into tf's bars on forex days (fxSessionHours): days stamped with their
// trade date, then weeks and months of those days; bars within the day from each day's 17:00.
func fxResample(hours []series.Candle, tf series.TF) []series.Candle {
	if tf.Seconds < 86400 {
		return mergeBuckets(hours, func(t int64) int64 {
			start := fxDayStart(fxDayStamp(t))
			return start + (t-start)/tf.Seconds*tf.Seconds
		})
	}
	days := mergeBuckets(hours, fxDayStamp)
	if tf.Unit == "D" && tf.N == 1 {
		return days
	}
	return series.Resample(days, tf)
}

// mergeBuckets joins ascending bars whose bucket is the same into one bar stamped with it.
func mergeBuckets(bars []series.Candle, bucket func(int64) int64) []series.Candle {
	out := make([]series.Candle, 0, len(bars)/4+1)
	for _, b := range bars {
		start := bucket(b.Time)
		if n := len(out); n > 0 && out[n-1].Time == start {
			c := &out[n-1]
			c.High = max(c.High, b.High)
			c.Low = min(c.Low, b.Low)
			c.Close = b.Close
			c.Volume += b.Volume
			continue
		}
		b.Time = start
		out = append(out, b)
	}
	return out
}
