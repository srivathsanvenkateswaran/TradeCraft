package drawings

import "testing"

// unbuilt is a tool of the catalogue that no file has registered, for tests that register one. The tool
// files of later pull requests register theirs, so it picks whichever is still free.
func unbuilt(t *testing.T) string {
	t.Helper()
	for _, info := range Catalogue {
		if !Built(info.ID) {
			return info.ID
		}
	}
	t.Skip("every tool is built")
	return ""
}

// register registers b for id for the rest of the test.
func register(t *testing.T, id string, b Behaviour) {
	t.Helper()
	Register(id, b)
	t.Cleanup(func() { delete(behaviours, id) })
}

func panics(fn func()) (did bool) {
	defer func() { did = recover() != nil }()
	fn()
	return false
}

func TestRegisterTwicePanics(t *testing.T) {
	id := unbuilt(t)
	register(t, id, Behaviour{})
	if !panics(func() { Register(id, Behaviour{}) }) {
		t.Errorf("a second Register(%q) didn't panic", id)
	}
}

func TestRegisterAnUnknownToolPanics(t *testing.T) {
	for _, id := range []string{"pitchfork", ""} {
		if !panics(func() { Register(id, Behaviour{}) }) {
			t.Errorf("Register(%q) didn't panic", id)
			delete(behaviours, id)
		}
	}
}

func TestBuiltFollowsRegister(t *testing.T) {
	id := unbuilt(t)
	if behaviourOf(id) != nil {
		t.Fatalf("%s has a behaviour before it is registered", id)
	}
	register(t, id, Behaviour{Defaults: func() Style { return Style{Width: 3} }})
	if !Built(id) {
		t.Errorf("Built(%q) is false after Register", id)
	}
	if b := behaviourOf(id); b == nil || b.Defaults().Width != 3 {
		t.Errorf("behaviourOf(%q) isn't what was registered", id)
	}
	if Built("pitchfork") {
		t.Error("Built(pitchfork)")
	}
}
