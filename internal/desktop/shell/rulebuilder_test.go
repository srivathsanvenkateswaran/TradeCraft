package shell

import (
	"slices"
	"testing"

	"tradecraft/internal/backtest"
	"tradecraft/internal/ta"
)

func taDefs() map[string]ta.Def {
	defs, _ := byID(ta.All())
	return defs
}

// A strategy's rules become the form's rows as today's browser tester reads them, and the form compiles
// back to today's JSON: an indicator's key is its id and its params' values, and an operand names its output.
func TestRulesCompileAsTodaysTester(t *testing.T) {
	rows := rulesOf(backtest.Example("EMA cross (9/21)"), taDefs())
	if len(rows[0]) != 1 || len(rows[1]) != 1 || len(rows[2]) != 0 || len(rows[3]) != 0 {
		t.Fatalf("the groups have %d, %d, %d and %d rows", len(rows[0]), len(rows[1]), len(rows[2]), len(rows[3]))
	}
	r := rows[0][0]
	if r.Op != "crossesAbove" || r.Left.Kind != operandIndicator || r.Left.ID != "ema" || r.Left.Output != "value" ||
		backtest.Num(backtest.Prop(r.Left.Params, "length")) != 9 || backtest.Num(backtest.Prop(r.Right.Params, "length")) != 21 {
		t.Errorf("the first rule is %+v", r)
	}
	got, err := backtest.Marshal(compileRules(rows))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"indicators":{"ema_9":{"id":"ema","params":{"length":9}},"ema_21":{"id":"ema","params":{"length":21}}},` +
		`"entryLong":[{"left":"ema_9.value","op":"crossesAbove","right":"ema_21.value"}],` +
		`"exitLong":[{"left":"ema_9.value","op":"crossesBelow","right":"ema_21.value"}],"entryShort":[],"exitShort":[]}`
	if string(got) != want {
		t.Errorf("the form compiles to\n%s\nwant\n%s", got, want)
	}
	// Numbers, prices, an output by name, an indicator nobody has, and a drawn line.
	mixed := mustDecode(t, `{"indicators":{"macd":{"id":"macd","params":{}},"st":{"id":"supertrend","params":{"atrLength":10,"factor":3},"output":"direction"}},`+
		`"entryLong":[{"left":"macd.signal","op":">","right":0},{"left":"close","op":"<","right":"st"},{"left":"gone","op":">=","right":{"line":{"t1":1,"p1":2,"t2":3,"p2":4}}}]}`)
	rows = rulesOf(mixed, taDefs())
	g := rows[0]
	if len(g) != 3 || g[0].Left.Output != "signal" || g[0].Right.Kind != operandValue || g[0].Right.V != 0 || g[1].Left.Kind != operandPrice || g[1].Left.Field != "close" ||
		g[1].Right.Output != "direction" || g[2].Left.Kind != operandValue || g[2].Right.Kind != operandLine {
		t.Errorf("the mixed rules read as %+v", g)
	}
	out := compileRules(rows)
	if keys := backtest.Prop(out, "indicators").(*backtest.Object).Keys(); !slices.Equal(keys, []string{"macd_", "supertrend_10_3"}) {
		t.Errorf("the compiled indicators are %q", keys)
	}
	if b, _ := backtest.Marshal(backtest.Prop(out, "entryLong")); string(b) != `[{"left":"macd_.signal","op":">","right":0},{"left":"close","op":"<","right":"supertrend_10_3.direction"},{"left":0,"op":">=","right":{"line":{"t1":1,"p1":2,"t2":3,"p2":4}}}]` {
		t.Errorf("the mixed rules compile to %s", b)
	}
	// What the compiled rules trade is what the written ones trade.
	bars := wavyBars(400, testStart)
	a, err := backtest.Backtest(bars, backtest.Example("EMA cross (9/21)"), backtest.Options{Tf: "1h"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := backtest.Backtest(bars, compileRules(rulesOf(backtest.Example("EMA cross (9/21)"), taDefs())), backtest.Options{Tf: "1h"})
	if err != nil {
		t.Fatal(err)
	}
	if asJSON(t, a.Stats) != asJSON(t, b.Stats) || len(a.Trades) == 0 {
		t.Errorf("the compiled rules give %s, the written ones %s", asJSON(t, b.Stats), asJSON(t, a.Stats))
	}
}
