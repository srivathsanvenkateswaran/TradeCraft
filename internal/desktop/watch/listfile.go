package watch

import (
	"slices"
	"strconv"
	"strings"

	"tradecraft/internal/state"
)

// A list's sections and its file, in TradingView's format (overview, decision 25; P until TM2): a section is
// an entry "###NAME" among the symbols, which heads the symbols after it up to the next one, and a list's
// file is its entries separated by commas, as TradingView's "Export list…" writes a .txt.

// sectionMark starts a section's entry.
const sectionMark = "###"

// IsSection is whether a list's entry is a section's heading rather than a symbol.
func IsSection(entry string) bool { return strings.HasPrefix(entry, sectionMark) }

// SectionName is the name a section's entry gives it.
func SectionName(entry string) string { return strings.TrimPrefix(entry, sectionMark) }

// ParseList is the entries of a list's file: separated by commas or line ends, each trimmed, the empty ones
// and a section without a name dropped. A symbol that comes twice is kept once, where it came first, as a list
// keeps it; a section whose name came before gets a number, " 2" and up, as AddSection names it, since two
// sections of one name couldn't be told apart (P).
func ParseList(text string) []string {
	fields := strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' })
	var out []string
	for _, f := range fields {
		e := strings.TrimSpace(f)
		if IsSection(e) {
			name := strings.TrimSpace(SectionName(e))
			if name == "" {
				continue
			}
			out = append(out, uniqueSection(out, name))
			continue
		}
		if e != "" && !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	return out
}

// FormatList is a list's file: its entries separated by commas, sections as "###NAME".
func FormatList(entries []string) string { return strings.Join(entries, ",") }

// uniqueSection is the entry of a section called name that entries doesn't have: "###name", or with the
// first number from 2 that makes it new.
func uniqueSection(entries []string, name string) string {
	e := sectionMark + name
	for n := 2; slices.Contains(entries, e); n++ {
		e = sectionMark + name + " " + strconv.Itoa(n)
	}
	return e
}

// AddSection puts a section called name into the list after its entry after, or at its end when after is ""
// or isn't in it, and returns the section's entry: "###name", numbered when the list has that one. It reports
// false, changing nothing, when list isn't a list or name is empty.
func AddSection(l *state.Ordered[[]string], list, name, after string) (string, bool) {
	entries, ok := l.Get(list)
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return "", false
	}
	e := uniqueSection(entries, name)
	at := len(entries)
	if i := slices.Index(entries, after); after != "" && i >= 0 {
		at = i + 1
	}
	l.Set(list, slices.Insert(slices.Clone(entries), at, e))
	return e, true
}
