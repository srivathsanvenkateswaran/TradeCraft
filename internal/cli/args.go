package cli

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// flagSpec names a command's flags: true when the flag takes a value, false for a switch.
type flagSpec map[string]bool

// args is a parsed command line: positional arguments and flag values in the order given.
type args struct {
	pos   []string
	flags map[string][]string
}

// parseArgs reads flags anywhere on the line, so `candles BTCUSDT --tf 1h` and
// `candles --tf 1h BTCUSDT` mean the same. Flags take one or two dashes, and a value either as
// --tf=1h or as the next argument. "--" ends the flags; a lone "-" is positional (stdin).
func parseArgs(argv []string, spec flagSpec) (args, error) {
	a := args{flags: map[string][]string{}}
	for i := 0; i < len(argv); i++ {
		s := argv[i]
		if s == "--" {
			a.pos = append(a.pos, argv[i+1:]...)
			break
		}
		if len(s) < 2 || s[0] != '-' || isNumber(s) {
			a.pos = append(a.pos, s)
			continue
		}
		name := strings.TrimLeft(s, "-")
		val, hasVal := "", false
		if k, v, ok := strings.Cut(name, "="); ok {
			name, val, hasVal = k, v, true
		}
		takes, known := spec[name]
		if !known {
			return a, fmt.Errorf("unknown flag --%s", name)
		}
		switch {
		case takes && !hasVal:
			if i+1 >= len(argv) {
				return a, fmt.Errorf("--%s needs a value", name)
			}
			i++
			val = argv[i]
		case !takes && hasVal:
			if _, err := strconv.ParseBool(val); err != nil {
				return a, fmt.Errorf("--%s is a switch and takes no value", name)
			}
		case !takes:
			val = "true"
		}
		a.flags[name] = append(a.flags[name], val)
	}
	return a, nil
}

func isNumber(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

// str is the last value of a flag, or def.
func (a args) str(name, def string) string {
	if v := a.flags[name]; len(v) > 0 {
		return v[len(v)-1]
	}
	return def
}

// all is every value given for a repeatable flag.
func (a args) all(name string) []string { return a.flags[name] }

// on is a switch's value.
func (a args) on(name string) bool {
	v, err := strconv.ParseBool(a.str(name, "false"))
	return err == nil && v
}

// num is a whole-number flag, or def when absent.
func (a args) num(name string, def int) (int, error) {
	s := a.str(name, "")
	if s == "" {
		return def, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, usageError{fmt.Sprintf("--%s must be a whole number, not %q", name, s)}
	}
	return n, nil
}

// parseValue reads a k=v value: a number, true or false, null, otherwise text.
func parseValue(s string) any {
	switch s {
	case "true":
		return true
	case "false":
		return false
	case "null":
		return nil
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f
	}
	return s
}

// parseParams reads repeated k=v pairs (commas also separate pairs: length=14,source=close).
func parseParams(list []string) (map[string]any, error) {
	out := map[string]any{}
	for _, item := range list {
		for _, kv := range strings.Split(item, ",") {
			kv = strings.TrimSpace(kv)
			if kv == "" {
				continue
			}
			k, v, ok := strings.Cut(kv, "=")
			if !ok || strings.TrimSpace(k) == "" {
				return nil, usageError{fmt.Sprintf("parameter %q should be key=value", kv)}
			}
			out[strings.TrimSpace(k)] = parseValue(strings.TrimSpace(v))
		}
	}
	return out, nil
}

// splitSymbols takes symbols given as separate arguments, comma-separated, or both.
func splitSymbols(list []string) []string {
	var out []string
	for _, s := range list {
		for _, p := range strings.Split(s, ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

// ruleOps are the strategy format's operators.
var ruleOps = []string{">", "<", ">=", "<=", "crossesAbove", "crossesBelow", "crosses"}

// parseRule reads "left op right" (`rsi < 30`, `fast crossesAbove slow`, `close>100`) into a
// condition. Numbers become numbers; anything else stays an operand name.
func parseRule(s string) (map[string]any, error) {
	s = strings.TrimSpace(s)
	rule := func(l, op, r string) map[string]any {
		return map[string]any{"left": operand(l), "op": op, "right": operand(r)}
	}
	if f := strings.Fields(s); len(f) == 3 && slices.Contains(ruleOps, f[1]) {
		return rule(f[0], f[1], f[2]), nil
	}
	for _, op := range []string{">=", "<=", ">", "<"} { // two-character operators first
		if i := strings.Index(s, op); i > 0 {
			l, r := strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+len(op):])
			if l != "" && r != "" && !strings.ContainsAny(l+r, " \t<>=") {
				return rule(l, op, r), nil
			}
			break
		}
	}
	return nil, usageError{fmt.Sprintf("rule %q should be `left op right`, op one of > < >= <= crossesAbove crossesBelow crosses", s)}
}

func operand(s string) any {
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f
	}
	return s
}

// parseIndicator reads `key=id` with optional params, `fast=ema,length=9` or `fast=ema:length=9`,
// into the strategy format's { id, params }. Ids may hold a colon themselves (custom:my-file), so
// a colon starts the params only when the text after it is a key=value: `x=custom:trend:len=9`.
func parseIndicator(s string) (string, map[string]any, error) {
	usage := usageError{fmt.Sprintf("indicator %q should be key=id[,param=value...], e.g. fast=ema,length=9", s)}
	key, rest, ok := strings.Cut(s, "=")
	key = strings.TrimSpace(key)
	if !ok || key == "" {
		return "", nil, usage
	}
	head, params, _ := strings.Cut(rest, ",")
	parts := strings.Split(head, ":")
	id := head
	for i := 1; i < len(parts); i++ {
		if strings.Contains(parts[i], "=") {
			id = strings.Join(parts[:i], ":")
			params = strings.Join(parts[i:], ":") + "," + params
			break
		}
	}
	if id = strings.TrimSpace(id); id == "" {
		return "", nil, usage
	}
	p, err := parseParams([]string{params})
	if err != nil {
		return "", nil, err
	}
	return key, map[string]any{"id": id, "params": p}, nil
}
