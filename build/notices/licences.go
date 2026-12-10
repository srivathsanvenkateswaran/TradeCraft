package main

import (
	"embed"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// allowed is every licence identifier TradeCraft may ship, by SPDX identifier. An expression is allowed
// when every identifier in it is. Adding one is the owner's decision.
//
// HPND-sell-variant is here for the Wayland text-input protocol's notice, which Gio's Linux glue carries in
// its source (app/wayland_text_input.h). Unicode-3.0 is here for github.com/dlclark/regexp2's syntax tables, generated from Unicode's data, which
// asks only that its notice travel with them. SMLNJ is here for github.com/dop251/goja's ftoa/LICENSE_LUCENE, Lucent Technologies' 1998-99 permission
// notice for the number formatting goja ports (the Standard ML of New Jersey licence's text): permissive,
// asking only that the notice travel with the software.
var allowed = map[string]bool{
	"MIT": true, "BSD-2-Clause": true, "BSD-3-Clause": true, "ISC": true, "Apache-2.0": true,
	"Unlicense": true, "MPL-2.0": true, "OFL-1.1": true, "CC0-1.0": true, "SMLNJ": true, "Unicode-3.0": true,
	"HPND-sell-variant": true,
}

// texts are the canonical texts the matcher knows, from the SPDX licence list, one file per identifier.
// <<>> stands for up to 15 words that differ between copies (a holder's name, "and/or"); a line <<optional>>
// starts a part that a copy may have or leave out (Apache's appendix, OFL's preamble).
//
//go:embed texts/*.txt
var texts embed.FS

// canonical is a known licence text, compiled for matching.
type canonical struct {
	id       string
	required *regexp.Regexp
	optional []*regexp.Regexp
}

// order is the order texts are tried in: a text that contains another comes first, so BSD-3-Clause takes
// its words before BSD-2-Clause could match them.
var order = []string{"Apache-2.0", "MPL-2.0", "CC0-1.0", "OFL-1.1", "BSD-3-Clause", "BSD-2-Clause", "ISC", "Unlicense", "MIT"}

var canonicals = func() []canonical {
	var out []canonical
	for _, id := range order {
		b, err := texts.ReadFile(path.Join("texts", id+".txt"))
		if err != nil {
			panic(err)
		}
		parts := strings.Split(string(b), "\n<<optional>>\n")
		c := canonical{id: id, required: compile(parts[0])}
		for _, p := range parts[1:] {
			c.optional = append(c.optional, compile(p))
		}
		out = append(out, c)
	}
	return out
}()

const placeholder = "zzzplaceholderzzz"

// compile turns a canonical text into a regexp over normalize's output.
func compile(text string) *regexp.Regexp {
	var b strings.Builder
	for _, w := range strings.Fields(normalize(strings.ReplaceAll(text, "<<>>", " "+placeholder+" "))) {
		if w == placeholder {
			b.WriteString(`(?: [a-z]+){0,15}?`)
		} else {
			b.WriteString(" " + w)
		}
	}
	b.WriteString(" ")
	return regexp.MustCompile(b.String())
}

var (
	// copyrightRe is a copyright line, as "Copyright (c) 2016 Dmitry Panov", "Copyright 2009 The Go Authors.",
	// "Copyright © 2007 Chris Wilson" or "Copyright [yyyy] [name of copyright owner]", but not a line of
	// the licence that starts with the word, as "copyright notice and this permission notice appear".
	copyrightRe = regexp.MustCompile(`^(copyright\s*(\(c\)|©|[0-9]|\[|<)|(\(c\)|©)\s*[0-9]|all rights reserved)`)
	urlRe       = regexp.MustCompile(`(?i)https?://\S+`)
	wordRe      = regexp.MustCompile(`[a-z]+`)
)

// normalize is a licence text as its words: lower case, letters only, & as "and", without URLs and without the lines
// that differ between copies of a licence (copyright lines and "All rights reserved"). Each word is
// preceded and followed by a space.
func normalize(text string) string {
	var keep []string
	for _, line := range strings.Split(text, "\n") {
		l := strings.ToLower(strings.TrimSpace(line))
		if copyrightRe.MatchString(l) {
			continue
		}
		keep = append(keep, strings.ReplaceAll(urlRe.ReplaceAllString(l, " "), "&", " and "))
	}
	return " " + strings.Join(wordRe.FindAllString(strings.Join(keep, "\n"), -1), " ") + " "
}

// titleWords are the words a licence file may have besides the text it matched: its title, such as "The
// MIT License (MIT)" or "The BSD 3-Clause License" (numbers aren't words here). Any other word may change
// the terms, so the file then needs a person to read it.
var titleWords = map[string]bool{"the": true, "mit": true, "license": true, "licence": true, "bsd": true,
	"clause": true, "new": true, "simplified": true, "revised": true, "modified": true, "version": true,
	"apache": true, "isc": true, "unlicense": true, "expat": true}

// leftover is how many title words a licence file may have besides its text.
const leftover = 6

var spdxRe = regexp.MustCompile(`SPDX-License-Identifier:[ \t]*([^\r\n]+)`)

// name is the SPDX expression of a licence file's text: its SPDX-License-Identifier line when it has one,
// else the one canonical text it holds. why says what is wrong when it can't name the file.
func name(text string) (expr, why string) {
	if m := spdxRe.FindStringSubmatch(text); m != nil {
		expr = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m[1]), "*/"))
		if _, err := identifiers(expr); err != nil {
			return "", fmt.Sprintf("its SPDX-License-Identifier line says %q: %v", expr, err)
		}
		return expr, ""
	}
	t := normalize(text)
	var found []string
	for _, c := range canonicals {
		loc := c.required.FindStringIndex(t)
		if loc == nil {
			continue
		}
		found = append(found, c.id)
		t = t[:loc[0]] + " " + t[loc[1]:]
		for _, o := range c.optional {
			if loc := o.FindStringIndex(t); loc != nil {
				t = t[:loc[0]] + " " + t[loc[1]:]
			}
		}
	}
	var rest []string
	titles := 0
	for _, w := range strings.Fields(t) {
		if titleWords[w] && titles < leftover {
			titles++
		} else {
			rest = append(rest, w)
		}
	}
	switch {
	case len(found) == 0:
		return "", "it matches none of the licence texts the generator knows (" + strings.Join(order, ", ") + ")"
	case len(found) > 1:
		return "", "it holds the texts of " + strings.Join(found, " and ") + ", and doesn't say whether they combine with AND or OR"
	case len(rest) > 0:
		return "", fmt.Sprintf("besides the %s text and its title it has more words (%s), which may change its terms", found[0], strings.Join(rest[:min(len(rest), 12)], " "))
	}
	return found[0], ""
}

// identifiers is the licence identifiers of an SPDX expression, which may join them with AND and OR and
// group them with parentheses.
func identifiers(expr string) ([]string, error) {
	var ids []string
	depth, want := 0, "id" // want: "id" for an identifier or "(", "op" for AND, OR or ")"
	for _, tok := range strings.Fields(strings.NewReplacer("(", " ( ", ")", " ) ").Replace(expr)) {
		switch {
		case tok == "(" && want == "id":
			depth++
		case tok == ")" && want == "op" && depth > 0:
			depth--
		case (tok == "AND" || tok == "OR") && want == "op":
			want = "id"
		case want == "id" && idRe.MatchString(tok) && tok != "AND" && tok != "OR" && tok != "WITH":
			ids = append(ids, tok)
			want = "op"
		default:
			return nil, fmt.Errorf("%q isn't an SPDX expression of licence identifiers joined by AND or OR", expr)
		}
	}
	if want != "op" || depth != 0 {
		return nil, fmt.Errorf("%q isn't an SPDX expression of licence identifiers joined by AND or OR", expr)
	}
	return ids, nil
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+-]*$`)

// disallowed is the identifiers of expr that aren't on the allowed list.
func disallowed(expr string) []string {
	ids, err := identifiers(expr)
	if err != nil {
		return []string{expr}
	}
	var bad []string
	for _, id := range ids {
		if !allowed[id] && !slices.Contains(bad, id) {
			bad = append(bad, id)
		}
	}
	return bad
}

// allowedList is the allowed identifiers, sorted, for messages.
func allowedList() string {
	var ids []string
	for id := range allowed {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return strings.Join(ids, ", ")
}

// and joins expressions with AND, each once, in parentheses when it has an OR of its own. An expression of
// identifiers joined only by AND joins as its identifiers, so that each appears once.
func and(exprs []string) string {
	var seen []string
	for _, e := range exprs {
		parts := []string{e}
		if !strings.Contains(e, " OR ") && !strings.Contains(e, "(") {
			parts = strings.Split(e, " AND ")
		}
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" && !slices.Contains(seen, p) {
				seen = append(seen, p)
			}
		}
	}
	if len(seen) == 1 {
		return seen[0]
	}
	out := make([]string, len(seen))
	for i, e := range seen {
		if strings.Contains(e, " ") {
			e = "(" + e + ")"
		}
		out[i] = e
	}
	return strings.Join(out, " AND ")
}
