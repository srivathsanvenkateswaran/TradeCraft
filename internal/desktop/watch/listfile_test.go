package watch

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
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

// A list's file keeps at most MaxEntries entries, each at most MaxEntryLen long: a longer one is left out.
func TestParseListIsCapped(t *testing.T) {
	var b strings.Builder
	for i := range MaxEntries + 50 {
		b.WriteString("US:S" + strconv.Itoa(i) + ",")
	}
	b.WriteString("US:" + strings.Repeat("X", MaxEntryLen))
	got := ParseList("###" + strings.Repeat("Y", MaxEntryLen) + ",US:LAST," + b.String())
	if len(got) != MaxEntries || got[0] != "US:LAST" || got[1] != "US:S0" {
		t.Errorf("%d entries from %q on, want %d from US:LAST", len(got), got[:2], MaxEntries)
	}
}

// A file of a megabyte parses in a moment, whatever it repeats: a symbol or a section's name.
func TestParseListIsLinear(t *testing.T) {
	for what, field := range map[string]string{"section": "###A,", "symbol": "US:A,"} {
		text := strings.Repeat(field, 1<<20/len(field))
		start := time.Now()
		got := ParseList(text + "US:B")
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("a file of one %s repeated took %v", what, took)
		}
		if what == "section" && (len(got) != MaxEntries || got[1] != "###A 2" || got[MaxEntries-1] != "###A "+strconv.Itoa(MaxEntries)) {
			t.Errorf("the sections are %q … %q", got[:2], got[len(got)-1])
		}
		if what == "symbol" && !slices.Equal(got, []string{"US:A", "US:B"}) {
			t.Errorf("the symbols are %q", got)
		}
	}
	// A numbered name in the file is taken too.
	if got := ParseList("###A,###A 2,###A"); !slices.Equal(got, []string{"###A", "###A 2", "###A 3"}) {
		t.Errorf("parsed %q", got)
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
