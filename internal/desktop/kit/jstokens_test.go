package kit

import (
	"testing"
)

// kindsOf is each token's text with its kind, for a line that starts in state st.
func kindsOf(line string, st jsState) (out []string, end jsState) {
	toks, end := tokens(line, st)
	names := map[tokenKind]string{tokPlain: "plain", tokKeyword: "keyword", tokString: "string", tokNumber: "number", tokComment: "comment", tokRegex: "regex"}
	for _, tk := range toks {
		out = append(out, names[tk.kind]+":"+line[tk.start:tk.end])
	}
	return out, end
}

func hasToken(got []string, want string) bool {
	for _, g := range got {
		if g == want {
			return true
		}
	}
	return false
}

// A line of JavaScript is coloured as its grammar has it: keywords, strings, numbers, comments, a regular
// expression where a value may start and a division where one has ended, a template string, and a block
// comment that goes on over the line's end.
func TestTokensColourJavaScript(t *testing.T) {
	got, end := kindsOf("const period = 14.5; // the length", jsCode)
	for _, want := range []string{"keyword:const", "number:14.5", "comment:// the length"} {
		if !hasToken(got, want) {
			t.Errorf("tokens %q have no %q", got, want)
		}
	}
	if hasToken(got, "keyword:period") || end != jsCode {
		t.Errorf("a name is a keyword in %q, or the line ends in state %d", got, end)
	}

	got, _ = kindsOf("return `sma ${n} of ${src}` + 'x' + \"y\\\"z\"", jsCode)
	for _, want := range []string{"keyword:return", "string:`sma ${n} of ${src}`", "string:'x'", "string:\"y\\\"z\""} {
		if !hasToken(got, want) {
			t.Errorf("tokens %q have no %q", got, want)
		}
	}

	// A slash after "=" or "(" starts a regular expression; after a name or a number it divides.
	got, _ = kindsOf("const re = /a\\/b[/]c/gi, half = total / 2 / n", jsCode)
	if !hasToken(got, "regex:/a\\/b[/]c/gi") {
		t.Errorf("tokens %q have no regular expression", got)
	}
	for _, g := range got {
		if g == "regex:/ 2 /" {
			t.Errorf("a division is a regular expression in %q", got)
		}
	}
	if !hasToken(got, "number:2") {
		t.Errorf("tokens %q have no number 2", got)
	}

	// A block comment over two lines: the first line ends in it, and the second begins in it.
	got, end = kindsOf("let a = 1 /* starts here", jsCode)
	if !hasToken(got, "comment:/* starts here") || end != jsComment {
		t.Fatalf("tokens %q, state %d: want a comment to the line's end, and the comment's state", got, end)
	}
	got, end = kindsOf("ends here */ let b = 0x1F", end)
	for _, want := range []string{"comment:ends here */", "keyword:let", "number:0x1F"} {
		if !hasToken(got, want) {
			t.Errorf("tokens %q have no %q", got, want)
		}
	}
	if end != jsCode {
		t.Errorf("after the comment's end the line ends in state %d", end)
	}

	// A template string goes over lines too.
	_, end = kindsOf("const s = `first", jsCode)
	if end != jsTemplate {
		t.Fatalf("an open template string ends its line in state %d", end)
	}
	got, end = kindsOf("second` + 1", end)
	if !hasToken(got, "string:second`") || !hasToken(got, "number:1") || end != jsCode {
		t.Errorf("tokens %q, state %d", got, end)
	}
}

// The tokens cover the line in order and without gaps, whatever it holds.
func TestTokensCoverTheLine(t *testing.T) {
	for _, line := range []string{"", "   ", "a/", "'open", "/[", "x = y / /re/.test(z) ? 1 : .5e3", "ünï = 'ç' // é", "\tif (a) { b() }"} {
		toks, _ := tokens(line, jsCode)
		at := 0
		for _, tk := range toks {
			if tk.start != at || tk.end <= tk.start {
				t.Fatalf("%q: token %v after %d", line, tk, at)
			}
			at = tk.end
		}
		if at != len(line) {
			t.Errorf("%q: the tokens end at %d", line, at)
		}
	}
}
