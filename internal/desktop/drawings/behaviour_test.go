package drawings

import "testing"

// override gives id the behaviour b for the rest of the test.
func override(t *testing.T, id string, b Behaviour) {
	t.Helper()
	t.Cleanup(Override(id, b))
}

// free takes id's behaviour away for the rest of the test, for tests of Register.
func free(t *testing.T, id string) {
	t.Helper()
	old, had := behaviours[id]
	delete(behaviours, id)
	t.Cleanup(func() {
		if had {
			behaviours[id] = old
		} else {
			delete(behaviours, id)
		}
	})
}

func panics(fn func()) (did bool) {
	defer func() { did = recover() != nil }()
	fn()
	return false
}

func TestRegisterTwicePanics(t *testing.T) {
	free(t, "trend")
	Register("trend", Behaviour{})
	if !panics(func() { Register("trend", Behaviour{}) }) {
		t.Error("a second Register(trend) didn't panic")
	}
}

func TestRegisterAnUnknownToolPanics(t *testing.T) {
	for _, id := range []string{"pitchfork", ""} {
		if !panics(func() { Register(id, Behaviour{}) }) {
			t.Errorf("Register(%q) didn't panic", id)
			delete(behaviours, id)
		}
	}
	if !panics(func() { Override("pitchfork", Behaviour{}) }) {
		t.Error("Override(pitchfork) didn't panic")
		delete(behaviours, "pitchfork")
	}
}

func TestBuiltFollowsRegister(t *testing.T) {
	free(t, "trend")
	if Built("trend") || behaviourOf("trend") != nil {
		t.Fatal("trend has a behaviour before it is registered")
	}
	Register("trend", Behaviour{Defaults: func() Style { return Style{Width: 3} }})
	if !Built("trend") {
		t.Error("Built(trend) is false after Register")
	}
	if b := behaviourOf("trend"); b == nil || b.Defaults().Width != 3 {
		t.Error("behaviourOf(trend) isn't what was registered")
	}
	if Built("pitchfork") {
		t.Error("Built(pitchfork)")
	}
}

func TestOverrideRestores(t *testing.T) {
	width := func() float64 { return behaviourOf("trend").Defaults().Width }
	free(t, "trend")
	restore := Override("trend", Behaviour{Defaults: func() Style { return Style{Width: 1} }})
	if !Built("trend") || width() != 1 {
		t.Fatal("Override of a tool without a behaviour")
	}
	// Over one that has a behaviour, and back.
	again := Override("trend", Behaviour{Defaults: func() Style { return Style{Width: 4} }})
	if width() != 4 {
		t.Error("Override of a built tool")
	}
	again()
	if width() != 1 {
		t.Error("restore didn't put back the behaviour it had")
	}
	restore()
	if Built("trend") {
		t.Error("restore didn't take away a behaviour it hadn't")
	}
}

// Unbuild takes a listed tool's behaviour away and puts it back.
func TestUnbuild(t *testing.T) {
	restore := Unbuild("note")
	if Built("note") {
		t.Error("Note is built after Unbuild")
	}
	restore()
	if !Built("note") {
		t.Error("Note isn't built after the restore")
	}
	if !panics(func() { Unbuild("pitchfork") }) {
		t.Error("Unbuild of a tool the catalogue hasn't didn't panic")
	}
}
