package watch

import (
	"slices"
	"testing"
)

// A TradingView export with sections comes back as the same text.
func TestParseAndFormatRoundTrip(t *testing.T) {
	text := "###INDICES,TVC:SPX,TVC:NDQ,###STOCKS,NASDAQ:AAPL,NASDAQ:TSLA,###CRYPTO,BINANCE:BTCUSDT"
	entries := ParseList(text)
	want := []string{"###INDICES", "TVC:SPX", "TVC:NDQ", "###STOCKS", "NASDAQ:AAPL", "NASDAQ:TSLA", "###CRYPTO", "BINANCE:BTCUSDT"}
	if !slices.Equal(entries, want) {
		t.Fatalf("parsed %q", entries)
	}
	if got := FormatList(entries); got != text {
		t.Errorf("formatted %q", got)
	}
}

// What a file may have besides: lines, spaces, empty entries, a symbol twice, two sections of one name, a
// section named with spaces.
func TestParseListTidies(t *testing.T) {
	got := ParseList(" TVC:SPX ,\r\n\nNASDAQ:AAPL,,TVC:SPX,###My stocks ,NASDAQ:TSLA,###My stocks,###\n")
	want := []string{"TVC:SPX", "NASDAQ:AAPL", "###My stocks", "NASDAQ:TSLA", "###My stocks 2"}
	if !slices.Equal(got, want) {
		t.Errorf("parsed %q, want %q", got, want)
	}
}

// A section is put after an entry, once per name in a list: a second one of the name gets a number.
func TestAddSection(t *testing.T) {
	l := Default()
	name, ok := AddSection(l, "Main", "TECH", "US:AAPL")
	got, _ := l.Get("Main")
	if !ok || name != "###TECH" || slices.Index(got, "###TECH") != slices.Index(got, "US:AAPL")+1 {
		t.Fatalf("added %q %v: %q", name, ok, got)
	}
	name, _ = AddSection(l, "Main", "TECH", "")
	got, _ = l.Get("Main")
	if name != "###TECH 2" || got[len(got)-1] != "###TECH 2" {
		t.Errorf("the second is %q: %q", name, got)
	}
	if _, ok := AddSection(l, "Nope", "X", ""); ok {
		t.Error("a section was added to a list that isn't there")
	}
	if _, ok := AddSection(l, "Main", "  ", ""); ok {
		t.Error("a section without a name was added")
	}
}

// IsSection and SectionName read an entry.
func TestSectionEntries(t *testing.T) {
	if !IsSection("###A") || IsSection("US:AAPL") || SectionName("###Big tech") != "Big tech" {
		t.Error("an entry is misread")
	}
}
