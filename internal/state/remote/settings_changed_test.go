package remote

import (
	"errors"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

// settle answers every PATCH that waits and lets the retries run, until the page has nothing left to send.
func settle(srv *fakeServer, c *clock) {
	for range 6 {
		for srv.Waiting() {
			srv.Let(1)
		}
		c.Advance(60 * sec)
	}
}

const desktopSettings = `{"settings":{"theme":"dark","syncCrosshair":true,"syncSymbol":false,"autosave":false,"drawingsSync":"layout"}}`

// Finding 1 of the state audit, by the page at /app. Its user picks the light theme. Before that is sent
// the desktop app turns autosave off and has new drawings synced in the layout. The page's settings, sent
// whole, turned autosave on again, and the desktop's next edit then wrote its draft over the saved copy.
func TestThePageSendsTheSettingsItChanged(t *testing.T) {
	for _, heard := range []bool{false, true} {
		s, srv, c, _ := page(t, withLayouts)
		s.Update("page", func(st *state.State) { st.Settings.Theme = ptr("light") })
		srv.Set(desktopSettings)
		if heard {
			s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"settings"}})
		}
		c.Advance(400 * ms)
		sent(t, srv, `{"settingsChanged":{"theme":"light"}}`)
		settle(srv, c)
		const want = `{"theme":"light","syncCrosshair":true,"syncSymbol":false,"autosave":false,"drawingsSync":"layout"}`
		same(t, "the server", srv.Stored(), strings.Replace(withLayouts, `{"theme":"dark","syncCrosshair":true,"syncSymbol":false}`, want, 1))
		if heard {
			same(t, "the page", view(s), srv.Stored())
		}
		if !s.Leave() {
			t.Errorf("heard %v: the page isn't at rest", heard)
		}
	}
}

// A member that the page removed goes as null, and a member that another writer set meanwhile stays.
func TestTheSettingsAPageRemovedAndAdded(t *testing.T) {
	s, srv, c, _ := page(t, `{"settings":{"theme":"dark","bars":500,"utc":true}}`)
	s.Update("page", func(st *state.State) {
		st.Settings.Bars = nil
		st.Settings.Autosave = ptr(false)
	})
	srv.Set(`{"settings":{"theme":"light","bars":500,"utc":true}}`)
	c.Advance(400 * ms)
	sent(t, srv, `{"settingsChanged":{"autosave":false,"bars":null}}`)
	srv.Let(1)
	same(t, "the server's settings", srv.Stored(), `{"settings":{"theme":"light","utc":true,"autosave":false}}`)
}

// While saves fail the page's settings are as old as its last answer. When the server is back, the members
// that the failed PATCH had go again, whatever they are by then, and no others.
func TestAFailedSettingsPatchSendsItsMembersAgain(t *testing.T) {
	s, srv, c, _ := page(t, withLayouts)
	s.Update("page", func(st *state.State) { st.Settings.Theme = ptr("light") })
	c.Advance(400 * ms)
	srv.Lose(1, errors.New("no answer")) // it arrived
	srv.Set(desktopSettings[:len(desktopSettings)-2] + `,"theme":"light"}}`)
	s.Update("page", func(st *state.State) { st.Settings.Theme = ptr("dark") }) // and the page's user takes it back
	c.Advance(5 * sec)
	sent(t, srv, `{"settingsChanged":{"theme":"light"}}`, `{"settingsChanged":{"theme":"dark"}}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), strings.Replace(withLayouts, `{"theme":"dark","syncCrosshair":true,"syncSymbol":false}`, desktopSettings[len(`{"settings":`):len(desktopSettings)-1], 1))

	// A PATCH that the server refused hasn't arrived: its members go again only while they still differ.
	s, srv, c, _ = page(t, withLayouts)
	s.Update("page", func(st *state.State) { st.Settings.Theme = ptr("light") })
	c.Advance(400 * ms)
	srv.Fail(1, refusal(400))
	s.Update("page", func(st *state.State) { st.Settings.Theme, st.Settings.Bars = ptr("dark"), ptr(300) })
	c.Advance(5 * sec)
	sent(t, srv, `{"settingsChanged":{"theme":"light"}}`, `{"settingsChanged":{"bars":300}}`)
	srv.Let(1)
	same(t, "the server", srv.Stored(), view(s))

	// The server's settings come while the page's are still unsent after a failure: the other members are
	// taken in, and the page's member is sent.
	s, srv, c, _ = page(t, withLayouts)
	s.Update("page", func(st *state.State) { st.Settings.Theme = ptr("light") })
	c.Advance(400 * ms)
	srv.Fail(1, errors.New("no server"))
	srv.Set(desktopSettings)
	s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"settings"}})
	settle(srv, c)
	if got := srv.Stored(); !strings.Contains(got, `"autosave":false`) || !strings.Contains(got, `"drawingsSync":"layout"`) || !strings.Contains(got, `"theme":"light"`) {
		t.Errorf("the server has %s", got)
	}
	same(t, "the server", srv.Stored(), view(s))
}

// The page sets a member of the settings, and while that PATCH is under way sets it again and leaves, which
// sends a second. The server takes the second first, so the older value stays there. Both were answered with
// The server takes the second first and refuses the first, so the newer value stays, with what someone else
// did to the other members.
func TestTwoSettingsPatchesInTheOtherOrder(t *testing.T) {
	s, srv, c, said := page(t, withLayouts)
	s.Update("page", func(st *state.State) { st.Settings.Bars = ptr(100) })
	c.Advance(400 * ms)
	s.Update("page", func(st *state.State) { st.Settings.Bars = ptr(200) })
	if !s.Leave() {
		t.Fatal("both are small")
	}
	srv.Set(`{"settings":{"theme":"dark","syncCrosshair":true,"syncSymbol":false,"autosave":false}}`)
	s.Remote("desktop", []string{"settings"})
	srv.LetNewest()
	srv.Let(1) // refused: the later one came first, and had the member too
	settle(srv, c)
	if got := srv.Stored(); !strings.Contains(got, `"bars":200`) || !strings.Contains(got, `"autosave":false`) {
		t.Errorf("the server is %s\nthe PATCHes: %q", got, srv.Patches())
	}
	same(t, "the page", view(s), srv.Stored())
	if len(*said) != 0 || !s.Leave() {
		t.Errorf("said %q, or the page isn't at rest", *said)
	}
}

// A PATCH with the theme hangs, the page is hidden and a second PATCH takes 300 bars to the server, which
// had 500. The user goes back to 500, and then the first PATCH times out: the page's settings are an edit
// of what the second PATCH left there, not of what the first was made from, so 500 is sent.
func TestASettingChangedAfterALaterPatchWasTaken(t *testing.T) {
	s, srv, c, _ := page(t, withLayouts)
	srv.Set(`{"settings":{"theme":"dark","syncCrosshair":true,"syncSymbol":false,"bars":500}}`)
	s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"settings"}})
	c.Advance(sec)
	s.Update("page", func(st *state.State) { st.Settings.Theme = ptr("light") })
	c.Advance(400 * ms)
	s.Update("page", func(st *state.State) { st.Settings.Bars = ptr(300) })
	if !s.Leave() {
		t.Fatal("both are small")
	}
	srv.LetNewest()
	s.Update("page", func(st *state.State) { st.Settings.Bars = ptr(500) })
	srv.Fail(1, errors.New("timeout"))
	settle(srv, c)
	s.Resync()
	settle(srv, c)
	if got := srv.Stored(); !strings.Contains(got, `"bars":500`) || !strings.Contains(got, `"theme":"light"`) {
		t.Errorf("the server is %s\nthe PATCHes: %q", got, srv.Patches())
	}
	same(t, "the page", view(s), srv.Stored())
}

// Three PATCHes at a time: the first sets a member, the second removes it, the third has another member.
// The second comes first, the first is refused for that, and the third never arrives. The member stays
// removed, and the third's member is sent again.
func TestThreeSettingsPatchesAtATime(t *testing.T) {
	s, srv, c, _ := page(t, withLayouts)
	s.Update("page", func(st *state.State) { st.Settings.Bars = ptr(100) })
	c.Advance(400 * ms)
	s.Update("page", func(st *state.State) { st.Settings.Bars = nil })
	s.Leave()
	s.Update("page", func(st *state.State) { st.Settings.Theme = ptr("light") })
	s.Leave()
	if got := srv.Patches(); len(got) != 3 {
		t.Fatalf("the PATCHes are %q", got)
	}
	srv.LetAt(1)
	srv.Let(1)
	srv.Fail(1, errors.New("no answer"))
	settle(srv, c)
	if got := srv.Stored(); strings.Contains(got, `"bars"`) || !strings.Contains(got, `"theme":"light"`) {
		t.Errorf("the server is %s\nthe PATCHes: %q", got, srv.Patches())
	}
	same(t, "the page", view(s), srv.Stored())
	if !s.Leave() {
		t.Error("the page isn't at rest")
	}
}
