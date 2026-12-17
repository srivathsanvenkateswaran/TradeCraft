package alerts

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"tradecraft/internal/backtest"
	"tradecraft/internal/series"
	"tradecraft/internal/store"
)

// A message's placeholders are filled in at the fire: {{ticker}} with the symbol without its exchange,
// {{close}} with the price that fired it and {{time}} with its bar's time. A message without any, and an
// alert without a message, say what they said.
func TestAMessagesPlaceholdersAreFilledIn(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	m := New()
	m.Now = func() time.Time { return time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC) }
	last := 100.0 // the price is at 100 when the alerts are made, and then crosses
	m.Candles = func(context.Context, string, string, int) ([]series.Candle, error) {
		bars := make([]series.Candle, 60)
		for i := range bars {
			c := 100.0
			if i == 59 {
				c = last
			}
			bars[i] = series.Candle{Time: int64(1767600000 + i*60), Open: c, High: c, Low: c, Close: c, Volume: 1}
		}
		return bars, nil
	}
	var texts []string
	m.OnFire(func(e *backtest.Object) { texts = append(texts, backtest.String(backtest.Prop(e, "text"))) })
	for _, msg := range []string{"{{ticker}} is at {{close}} since {{time}}, {{other}}", "plain words", ""} {
		if _, err := m.Add(backtest.NewObject("symbol", "BINANCE:BTCUSDT", "left", "close", "op", "crosses", "right", 110.0, "trigger", "once", "message", msg)); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Evaluate(context.Background()); err != nil {
		t.Fatal(err)
	}
	last = 120.5
	if err := m.Evaluate(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Alert: BTCUSDT is at 120.5 since 2026-01-05T08:59:00Z, {{other}} (price 120.5)",
		"Alert: plain words (price 120.5)",
		"Alert: BINANCE:BTCUSDT 1m: close Crossing 110 (price 120.5)",
	}
	if len(texts) != len(want) {
		t.Fatalf("%d fires: %q", len(texts), texts)
	}
	for i := range want {
		if texts[i] != want[i] {
			t.Errorf("fire %d says %q, want %q", i, texts[i], want[i])
		}
	}
}

// The placeholders are filled in before the text is shortened: a message of placeholders that is within
// the limit as written isn't longer than it once filled in, which a webhook such as Telegram's would refuse.
func TestAFilledMessageIsShortenedAfter(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	m := New()
	m.Now = func() time.Time { return time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC) }
	last := 100.0 // the price is at 100 when the alerts are made, and then crosses
	m.Candles = func(context.Context, string, string, int) ([]series.Candle, error) {
		bars := make([]series.Candle, 60)
		for i := range bars {
			c := 100.0
			if i == 59 {
				c = last
			}
			bars[i] = series.Candle{Time: int64(1767600000 + i*60), Open: c, High: c, Low: c, Close: c, Volume: 1}
		}
		return bars, nil
	}
	var texts []string
	m.OnFire(func(e *backtest.Object) { texts = append(texts, backtest.String(backtest.Prop(e, "text"))) })
	msg := strings.Repeat("{{time}}", MaxMessage/len("{{time}}"))
	if _, err := m.Add(backtest.NewObject("symbol", "BINANCE:BTCUSDT", "left", "close", "op", "crosses", "right", 110.0, "trigger", "once", "message", msg)); err != nil {
		t.Fatal(err)
	}
	if err := m.Evaluate(context.Background()); err != nil {
		t.Fatal(err)
	}
	last = 120.5
	if err := m.Evaluate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(texts) != 1 {
		t.Fatalf("%d fires", len(texts))
	}
	said := strings.TrimSuffix(strings.TrimPrefix(texts[0], "Alert: "), " (price 120.5)")
	if n := utf8.RuneCountInString(said); n > MaxMessage+1 || !strings.HasSuffix(said, "…") {
		t.Errorf("the filled message has %d characters, want %d and the ellipsis", n, MaxMessage)
	}
}
