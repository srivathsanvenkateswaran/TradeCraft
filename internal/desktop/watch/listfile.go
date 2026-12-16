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

// MaxEntries is the most entries a list's file gives, and MaxEntryLen the longest entry it keeps, in bytes: an
// upload is one change of the state, and each symbol of it is looked up (P: TradingView's own limit wasn't
// seen).
const (
	MaxEntries  = 1000
	MaxEntryLen = 100
)

// ParseList is the entries of a list's file: separated by commas or line ends, each trimmed, the empty ones,
// those longer than MaxEntryLen and a section without a name dropped, and none after the first MaxEntries. A
// symbol that comes twice is kept once, where it came first, as a list keeps it; a section whose name came
// before gets a number, " 2" and up, as AddSection names it, since two sections of one name couldn't be told
// apart (P). It takes a time in proportion to the text.
func ParseList(text string) []string {
	var out []string
	seen := map[string]bool{}
	next := map[string]int{} // a section's name: the number its next copy tries first
	for rest := text; rest != "" && len(out) < MaxEntries; {
		end := strings.IndexAny(rest, ",\n\r")
		if end < 0 {
			end = len(rest)
		}
		e := strings.TrimSpace(rest[:end])
		rest = rest[min(end+1, len(rest)):]
		if e == "" || len(e) > MaxEntryLen {
			continue
		}
		if IsSection(e) {
			name := strings.TrimSpace(SectionName(e))
			if name == "" {
				continue
			}
			e = sectionMark + name
			if seen[e] {
				n := max(next[name], 2)
				for seen[sectionMark+name+" "+strconv.Itoa(n)] {
					n++
				}
				next[name] = n + 1
				e = sectionMark + name + " " + strconv.Itoa(n)
			}
		} else if seen[e] {
			continue
		}
		seen[e] = true
		out = append(out, e)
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
