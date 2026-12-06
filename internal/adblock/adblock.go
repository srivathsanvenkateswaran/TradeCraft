// Package adblock parses and matches network filter rules in the Adblock Plus / uBlock Origin
// list syntax (EasyList, EasyPrivacy, uBlock's privacy list). It exists so a test can ask
// "would a content blocker block this UI file?" without a browser. It handles what matters for
// a same-origin request to localhost: URL patterns (* ^ | || anchors, /regex/), resource-type
// options, third-party options and match-case. Cosmetic rules, exception rules (@@) and rules
// with modifiers that don't block a request (redirect, csp, removeparam...) are not rules this
// package represents: Parse reports them as not ok.
package adblock

import (
	"regexp"
	"strings"
)

// Rule is one parsed blocking filter.
type Rule struct {
	Raw string
	re  *regexp.Regexp

	// DomainAnchored is true for "||host^..." rules, which match against the request's host
	// and so can't apply to localhost unless they name it.
	DomainAnchored bool
	// Types are the resource types the rule is limited to; NotTypes the ones it excludes.
	// Both empty means every type except document.
	Types, NotTypes map[string]bool
	// ThirdParty and FirstParty restrict the rule to third-party or first-party requests.
	ThirdParty, FirstParty bool
	// DomainRestricted is true when domain= names sites the rule is limited to.
	DomainRestricted bool
}

// Request is what a rule is matched against.
type Request struct {
	URL        string // full URL, e.g. http://localhost:3777/lib/quant.js
	Type       string // script, stylesheet, image, font, xmlhttprequest, document, other...
	ThirdParty bool
}

// typeAliases maps option spellings to one canonical resource type.
var typeAliases = map[string]string{
	"script": "script", "stylesheet": "stylesheet", "css": "stylesheet", "image": "image",
	"font": "font", "media": "media", "object": "object", "xmlhttprequest": "xmlhttprequest",
	"xhr": "xmlhttprequest", "subdocument": "subdocument", "frame": "subdocument",
	"document": "document", "doc": "document", "ping": "ping", "websocket": "websocket",
	"other": "other", "popup": "popup",
}

// Parse reads one line of a filter list. ok is false for comments, cosmetic rules, exception
// rules, rules whose options this package doesn't model (so they are never reported as a
// match), and patterns that don't compile.
func Parse(line string) (r *Rule, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" || line[0] == '!' || line[0] == '[' || strings.HasPrefix(line, "@@") {
		return nil, false
	}
	if strings.Contains(line, "##") || strings.Contains(line, "#@#") || strings.Contains(line, "#?#") ||
		strings.Contains(line, "#$#") || strings.Contains(line, "#%#") || strings.Contains(line, "#@$#") {
		return nil, false
	}
	pattern, opts := splitOptions(line)
	if pattern == "" {
		return nil, false
	}
	r = &Rule{Raw: line, Types: map[string]bool{}, NotTypes: map[string]bool{}}
	matchCase := false
	if opts != "" {
		for _, o := range strings.Split(opts, ",") {
			neg := strings.HasPrefix(o, "~")
			name := strings.TrimPrefix(o, "~")
			name, value, _ := strings.Cut(name, "=")
			switch name {
			case "third-party", "3p":
				if neg {
					r.FirstParty = true
				} else {
					r.ThirdParty = true
				}
			case "first-party", "1p":
				if neg {
					r.ThirdParty = true
				} else {
					r.FirstParty = true
				}
			case "match-case":
				matchCase = true
			case "important", "all":
			case "domain", "from":
				// Only negations ("~site.com|~other.org") leave the rule applying elsewhere.
				for _, d := range strings.Split(value, "|") {
					if d != "" && !strings.HasPrefix(d, "~") {
						r.DomainRestricted = true
					}
				}
			default:
				t, known := typeAliases[name]
				if !known {
					// redirect, csp, removeparam, replace, header, badfilter, to=, method=...:
					// not a plain request block, or not something we model.
					return nil, false
				}
				if neg {
					r.NotTypes[t] = true
				} else {
					r.Types[t] = true
				}
			}
		}
	}
	re, anchored := compilePattern(pattern, matchCase)
	if re == nil {
		return nil, false
	}
	r.re, r.DomainAnchored = re, anchored
	return r, true
}

// splitOptions splits "pattern$opt,opt" at the last "$". A regex rule can contain "$" itself
// (end anchor); there the options start only after a closing "/$".
func splitOptions(line string) (pattern, opts string) {
	if len(line) > 2 && line[0] == '/' {
		if i := strings.LastIndex(line, "/$"); i > 0 {
			return line[:i+1], line[i+2:]
		}
		if line[len(line)-1] == '/' {
			return line, ""
		}
	}
	if i := strings.LastIndex(line, "$"); i >= 0 {
		return line[:i], line[i+1:]
	}
	return line, ""
}

func compilePattern(p string, matchCase bool) (re *regexp.Regexp, anchored bool) {
	flags := "(?i)"
	if matchCase {
		flags = ""
	}
	if len(p) > 2 && p[0] == '/' && p[len(p)-1] == '/' {
		re, err := regexp.Compile(flags + p[1:len(p)-1])
		if err != nil {
			return nil, false
		}
		return re, false
	}
	var b strings.Builder
	b.WriteString(flags)
	switch {
	case strings.HasPrefix(p, "||"):
		anchored = true
		p = p[2:]
		b.WriteString(`^[a-z][a-z0-9+.-]*://(?:[^/?#]*\.)?`)
	case strings.HasPrefix(p, "|"):
		p = p[1:]
		b.WriteString(`^`)
	}
	tail := ""
	if strings.HasSuffix(p, "|") {
		p = p[:len(p)-1]
		tail = `$`
	}
	for _, c := range p {
		switch c {
		case '*':
			b.WriteString(`.*`)
		case '^':
			// A separator: anything that isn't a letter, digit, or one of _ - . %, or the end.
			b.WriteString(`(?:[^\w\-.%]|$)`)
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString(tail)
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, false
	}
	return re, anchored
}

// Match reports whether the rule blocks the request.
func (r *Rule) Match(req Request) bool {
	if r.ThirdParty && !req.ThirdParty || r.FirstParty && req.ThirdParty || r.DomainRestricted {
		return false
	}
	switch {
	case len(r.Types) > 0:
		if !r.Types[req.Type] {
			return false
		}
	case r.NotTypes[req.Type]:
		return false
	case req.Type == "document" && len(r.Types) == 0:
		// A rule with no type option never blocks the page itself.
		return false
	}
	return r.re.MatchString(req.URL)
}

// AppliesTo reports whether the rule could block a first-party request of one of the given types.
// The snapshot generator uses it to keep only rules that matter for localhost.
func (r *Rule) AppliesTo(types ...string) bool {
	if r.ThirdParty || r.DomainRestricted || r.DomainAnchored {
		return false
	}
	for _, t := range types {
		if len(r.Types) > 0 && r.Types[t] || len(r.Types) == 0 && !r.NotTypes[t] && t != "document" {
			return true
		}
	}
	return false
}
