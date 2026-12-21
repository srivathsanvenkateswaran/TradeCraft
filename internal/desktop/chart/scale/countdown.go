package scale

import (
	"fmt"
	"time"

	"tradecraft/internal/series"
)

// Countdown is the time left until the bar that opened at open (Unix seconds) closes: series.BarEnd's end,
// the open plus the timeframe, for months the first day of the month N months on, in UTC, and for a bar of
// several days the new year when that is sooner. It is false once now is not before the close. Under an hour
// it reads MM:SS, under a day HH:MM:SS, otherwise "6d 10h" with the hours rounded up, as TradingView has it.
// So a bit more than 3d 23h left is "4d 0h".
func Countdown(now time.Time, open int64, tf series.TF) (string, bool) {
	return CountdownTo(now, series.BarEnd(open, tf))
}

// CountdownTo is Countdown for a bar that closes at end (Unix seconds): a stock's bar of several days at the
// close of its last session (ta.EndOf).
func CountdownTo(now time.Time, end int64) (string, bool) {
	closeAt := time.Unix(end, 0)
	if !now.Before(closeAt) {
		return "", false
	}
	r := int64(closeAt.Sub(now) / time.Second)
	switch {
	case r < 3600:
		return fmt.Sprintf("%02d:%02d", r/60, r%60), true
	case r < 86400:
		return fmt.Sprintf("%02d:%02d:%02d", r/3600, r%3600/60, r%60), true
	}
	h := (r + 3599) / 3600
	return fmt.Sprintf("%dd %dh", h/24, h%24), true
}
