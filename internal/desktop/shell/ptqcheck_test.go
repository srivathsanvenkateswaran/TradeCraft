package shell

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakePTQ is a shell.PTQData that answers with what it was given and keeps what it was sent.
type fakePTQ struct {
	mu        sync.Mutex
	connected bool
	reply     string
	err       error
	sent      []string
}

func (f *fakePTQ) Status(context.Context) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.connected {
		return json.RawMessage(`{"connected":true,"version":"1.2"}`), nil
	}
	return json.RawMessage(`{"connected":false,"reason":"no PTQ"}`), nil
}
func (f *fakePTQ) Overview(context.Context) (json.RawMessage, error) {
	return nil, errors.New("unused")
}
func (f *fakePTQ) Check(_ context.Context, strategy json.RawMessage) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, string(strategy))
	return json.RawMessage(f.reply), f.err
}
func (f *fakePTQ) KillSwitch(context.Context) error     { return errors.New("unused") }
func (f *fakePTQ) Disarm(context.Context, string) error { return errors.New("unused") }

// ptqLinesWhenDone waits for the check under way and returns the dialog's lines.
func ptqLinesWhenDone(t *testing.T, ts *testShell) (string, string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		lines, link, running := ts.ptqCheck.state()
		if !running {
			ts.w.Frame()
			var b strings.Builder
			for _, l := range lines {
				b.WriteString(l.text + "|" + l.value + "|" + l.mark + "\n")
			}
			return b.String(), link
		}
		if time.Now().After(deadline) {
			t.Fatal("the check didn't end")
		}
		time.Sleep(time.Millisecond)
	}
}

// Check with PTQ sends the chart's strategy with its symbol, interval and name, as today's request has
// them, and shows PTQ's verdict, gates and numbers. A PTQ that isn't running, and one that refuses, say so.
func TestCheckWithPTQ(t *testing.T) {
	ptq := &fakePTQ{connected: true, reply: `{"strategyId":"st_1","strategyName":"EMA cross (9/21) BTCUSDT 1h","instrument":"BTC-USDT","timeframe":"1h","provenance":"real-engine",` +
		`"metrics":{"netReturnPct":12.5,"sharpe":1.1,"maxDrawdownPct":8.2,"trades":41},` +
		`"validation":{"verdict":"approve","gates":[{"label":"Deflated Sharpe","value":"0.97","pass":true},{"label":"PBO","value":"61%","pass":false}]},` +
		`"validationError":null,"notes":["Costs: 5 bps"],"links":{"strategy":"http://127.0.0.1:8750/s/st_1"}}`}
	var opened []string
	ts := testerShell(t, func(_ *fakeData, c *Config) {
		c.PTQ = ptq
		c.OpenURL = func(u string) { opened = append(opened, u) }
	})
	press(t, ts.w, "Check with PTQ")
	got, link := ptqLinesWhenDone(t, ts)
	if len(ptq.sent) != 1 {
		t.Fatalf("PTQ was sent %d checks", len(ptq.sent))
	}
	if want := `{"strategy":` + exampleJSON(t, "EMA cross (9/21)") + `,"symbol":"BINANCE:BTCUSDT","tf":"1h","name":"EMA cross (9/21)"}`; ptq.sent[0] != want {
		t.Errorf("PTQ was sent\n%s\nwant\n%s", ptq.sent[0], want)
	}
	for _, want := range []string{"Passed PTQ's checks||", "Deflated Sharpe|0.97|Pass", "PBO|61%|Fail", "PTQ net return|+12.5%|", "PTQ max drawdown|-8.2%|", "PTQ trades|41|",
		"PTQ tested BTC-USDT on 1h", "Costs: 5 bps", "Saved in your PTQ as EMA cross (9/21) BTCUSDT 1h.", "ptq arm-strategy st_1"} {
		if !strings.Contains(got, want) {
			t.Errorf("the dialog has no %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "simulated") || link != "http://127.0.0.1:8750/s/st_1" {
		t.Errorf("the dialog says simulated, or links to %q", link)
	}
	ts.w.Frame()
	press(t, ts.w, "Open it in PTQ")
	if len(opened) != 1 || opened[0] != link {
		t.Errorf("the link opened %q", opened)
	}
	// PTQ refuses the strategy: its sentence.
	ptq.mu.Lock()
	ptq.reply, ptq.err = "", errors.New("PTQ can't test this strategy as written.")
	ptq.mu.Unlock()
	press(t, ts.w, "Check again")
	if got, _ := ptqLinesWhenDone(t, ts); !strings.Contains(got, "PTQ can't test this strategy as written.") {
		t.Errorf("a refused check shows\n%s", got)
	}
	// PTQ isn't running: today's sentence, and nothing is sent.
	ptq.mu.Lock()
	ptq.connected = false
	ptq.mu.Unlock()
	press(t, ts.w, "Check again")
	if got, _ := ptqLinesWhenDone(t, ts); !strings.Contains(got, ptqNotFound) || len(ptq.sent) != 2 {
		t.Errorf("without PTQ the dialog shows\n%s\nafter %d checks sent", got, len(ptq.sent))
	}
	// A shell without PTQ has no button.
	plain := testerShell(t, nil)
	if _, ok := plain.w.FindButton("Check with PTQ"); ok {
		t.Error("a shell without PTQ has the button")
	}
}

// heldPTQ is fakePTQ whose Check waits for the test to let each answer go.
type heldPTQ struct {
	*fakePTQ
	answer chan struct{}
}

func (h heldPTQ) Check(ctx context.Context, strategy json.RawMessage) (json.RawMessage, error) {
	<-h.answer
	return h.fakePTQ.Check(ctx, strategy)
}

// "Check again" is greyed out while a check is under way, and can be pressed again in the frame PTQ's answer
// wakes: the dialog's foot is laid out before its body, so the body asks for the frame that shows it.
func TestCheckAgainOnceTheAnswerIsIn(t *testing.T) {
	ptq := heldPTQ{&fakePTQ{connected: true, reply: `{"metrics":{"trades":3},"validation":{"verdict":"approve","gates":[]}}`}, make(chan struct{})}
	ts := testerShell(t, func(_ *fakeData, c *Config) { c.PTQ = ptq })
	press(t, ts.w, "Check with PTQ")
	ts.w.Frame()
	if !ts.ptqCheck.again.Disabled {
		t.Fatal("Check again can be pressed while the check is under way")
	}
	ptq.answer <- struct{}{}
	for _, _, running := ts.ptqCheck.state(); running; _, _, running = ts.ptqCheck.state() {
		time.Sleep(time.Millisecond)
	}
	ts.w.Frame() // the one the answer's Wake asks for
	press(t, ts.w, "Check again")
	if _, _, running := ts.ptqCheck.state(); !running {
		t.Fatal("Check again, pressed after the answer's frame, started no check")
	}
	ptq.answer <- struct{}{}
	ptqLinesWhenDone(t, ts)
	if ptq.mu.Lock(); len(ptq.sent) != 2 {
		t.Errorf("PTQ was sent %d checks", len(ptq.sent))
	}
	ptq.mu.Unlock()
}

// downPTQ is fakePTQ whose status can't be had, as when PTQ isn't listening.
type downPTQ struct{ *fakePTQ }

func (downPTQ) Status(context.Context) (json.RawMessage, error) {
	return nil, errors.New("dial tcp 127.0.0.1:8750: connection refused")
}

// A PTQ whose status can't be had wasn't found, as today's page reads it (web/js/ptq.js ptqStatus), and
// isn't sent the check.
func TestCheckWithPTQWhenItsStatusFails(t *testing.T) {
	ptq := downPTQ{&fakePTQ{connected: true, reply: `{}`}}
	ts := testerShell(t, func(_ *fakeData, c *Config) { c.PTQ = ptq })
	press(t, ts.w, "Check with PTQ")
	got, _ := ptqLinesWhenDone(t, ts)
	if !strings.Contains(got, ptqNotFound) || len(ptq.sent) != 0 {
		t.Errorf("with PTQ's status failing the dialog shows\n%s\nafter %d checks sent", got, len(ptq.sent))
	}
}

// waitingPTQ is fakePTQ whose Check waits until its request is cancelled, and says when it was.
type waitingPTQ struct {
	*fakePTQ
	started, cancelled chan struct{}
}

func (w waitingPTQ) Check(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
	w.started <- struct{}{}
	<-ctx.Done()
	close(w.cancelled)
	return nil, ctx.Err()
}

// waitCancelled waits for the check's request to be cancelled.
func waitCancelled(t *testing.T, ptq waitingPTQ, by string) {
	t.Helper()
	select {
	case <-ptq.cancelled:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s didn't cancel the check in flight", by)
	}
}

// Closing the dialog, or the shell, cancels the check in flight.
func TestClosingCancelsTheCheckWithPTQ(t *testing.T) {
	newPTQ := func() waitingPTQ {
		return waitingPTQ{&fakePTQ{connected: true}, make(chan struct{}, 1), make(chan struct{})}
	}
	ptq := newPTQ()
	ts := testerShell(t, func(_ *fakeData, c *Config) { c.PTQ = ptq })
	press(t, ts.w, "Check with PTQ")
	<-ptq.started
	ts.w.Frame()
	press(t, ts.w, "Close")
	waitCancelled(t, ptq, "the dialog's Close")

	ptq = newPTQ()
	ts = testerShell(t, func(_ *fakeData, c *Config) { c.PTQ = ptq })
	press(t, ts.w, "Check with PTQ")
	<-ptq.started
	ts.Close()
	waitCancelled(t, ptq, "the shell's Close")
}
