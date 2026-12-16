package kit

import "unicode/utf8"

// The code editor colours JavaScript with a tokenizer of one line at a time: it knows keywords, strings,
// template strings, numbers, comments and regular expressions, which is what a custom indicator's file is
// read by. It doesn't parse: a regular expression is told from a division by what came before it.

// tokenKind is what a stretch of a line is coloured as.
type tokenKind uint8

const (
	tokPlain tokenKind = iota
	tokKeyword
	tokString
	tokNumber
	tokComment
	tokRegex
)

// token is bytes start to end of a line.
type token struct {
	start, end int
	kind       tokenKind
}

// jsState is what a line starts in: code, a block comment or a template string that an earlier line opened.
type jsState uint8

const (
	jsCode jsState = iota
	jsComment
	jsTemplate
)

// jsKeywords is JavaScript's reserved words and the literals that read as them.
var jsKeywords = map[string]bool{
	"async": true, "await": true, "break": true, "case": true, "catch": true, "class": true, "const": true,
	"continue": true, "debugger": true, "default": true, "delete": true, "do": true, "else": true,
	"export": true, "extends": true, "false": true, "finally": true, "for": true, "function": true, "if": true,
	"import": true, "in": true, "instanceof": true, "let": true, "new": true, "null": true, "of": true,
	"return": true, "static": true, "super": true, "switch": true, "this": true, "throw": true, "true": true,
	"try": true, "typeof": true, "undefined": true, "var": true, "void": true, "while": true, "with": true,
	"yield": true,
}

// valueKeywords are the keywords after which a slash divides: they are values.
var valueKeywords = map[string]bool{"this": true, "super": true, "true": true, "false": true, "null": true, "undefined": true}

func identStart(c byte) bool {
	return c == '_' || c == '$' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c >= utf8.RuneSelf
}

func identPart(c byte) bool { return identStart(c) || '0' <= c && c <= '9' }

func digit(c byte) bool { return '0' <= c && c <= '9' }

// tokens is line in tokens that cover it in order, when it starts in state st, and the state the next line
// starts in. Stretches of plain text between two coloured ones are one token each.
func tokens(line string, st jsState) ([]token, jsState) {
	var out []token
	add := func(start, end int, kind tokenKind) {
		if end <= start {
			return
		}
		if n := len(out); n > 0 && out[n-1].kind == kind && kind == tokPlain && out[n-1].end == start {
			out[n-1].end = end
			return
		}
		out = append(out, token{start, end, kind})
	}
	n := len(line)
	i := 0
	// What an earlier line opened goes on first.
	switch st {
	case jsComment:
		end := indexFrom(line, 0, "*/")
		if end < 0 {
			add(0, n, tokComment)
			return out, jsComment
		}
		add(0, end+2, tokComment)
		i = end + 2
	case jsTemplate:
		end := stringEnd(line, 0, '`')
		if end < 0 {
			add(0, n, tokString)
			return out, jsTemplate
		}
		add(0, end, tokString)
		i = end
	}
	value := false // whether what came last is a value, after which a slash divides
	for i < n {
		c := line[i]
		switch {
		case c == ' ' || c == '\t':
			j := i + 1
			for j < n && (line[j] == ' ' || line[j] == '\t') {
				j++
			}
			add(i, j, tokPlain)
			i = j
		case c == '/' && i+1 < n && line[i+1] == '/':
			add(i, n, tokComment)
			return out, jsCode
		case c == '/' && i+1 < n && line[i+1] == '*':
			end := indexFrom(line, i+2, "*/")
			if end < 0 {
				add(i, n, tokComment)
				return out, jsComment
			}
			add(i, end+2, tokComment)
			i = end + 2
		case c == '/' && !value:
			if end := regexEnd(line, i); end > 0 {
				add(i, end, tokRegex)
				i, value = end, true
				break
			}
			add(i, i+1, tokPlain)
			i++
		case c == '\'' || c == '"':
			end := stringEnd(line, i+1, c)
			if end < 0 {
				end = n // a string doesn't go over the line's end
			}
			add(i, end, tokString)
			i, value = end, true
		case c == '`':
			end := stringEnd(line, i+1, '`')
			if end < 0 {
				add(i, n, tokString)
				return out, jsTemplate
			}
			add(i, end, tokString)
			i, value = end, true
		case digit(c) || c == '.' && i+1 < n && digit(line[i+1]):
			j := i + 1
			for j < n && (identPart(line[j]) || line[j] == '.' || (line[j] == '+' || line[j] == '-') && (line[j-1] == 'e' || line[j-1] == 'E') && !hexNumber(line[i:j])) {
				j++
			}
			add(i, j, tokNumber)
			i, value = j, true
		case identStart(c):
			j := i + 1
			for j < n && identPart(line[j]) {
				j++
			}
			word := line[i:j]
			if jsKeywords[word] {
				add(i, j, tokKeyword)
				value = valueKeywords[word]
			} else {
				add(i, j, tokPlain)
				value = true
			}
			i = j
		default:
			add(i, i+1, tokPlain)
			value = c == ')' || c == ']' || c == '}'
			i++
		}
	}
	return out, jsCode
}

// hexNumber is whether a number's start is that of one written in hexadecimal, whose "e" is a digit.
func hexNumber(s string) bool {
	return len(s) > 1 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X')
}

// indexFrom is where sub is in s from from on, or -1.
func indexFrom(s string, from int, sub string) int {
	for i := from; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// stringEnd is the place after the quote that closes a string whose content starts at from, or -1 when the
// line ends first. A backslash keeps the character after it.
func stringEnd(s string, from int, quote byte) int {
	for i := from; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case quote:
			return i + 1
		}
	}
	return -1
}

// regexEnd is the place after the regular expression that starts at the slash at from, with its flags, or
// -1 when the line has no slash that closes it. A slash in a class doesn't close it.
func regexEnd(s string, from int) int {
	class := false
	for i := from + 1; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\':
			i++
		case c == '[':
			class = true
		case c == ']':
			class = false
		case c == '/' && !class:
			i++
			for i < len(s) && identPart(s[i]) {
				i++
			}
			return i
		}
	}
	return -1
}
