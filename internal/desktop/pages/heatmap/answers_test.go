package heatmap

import (
	"context"
	"errors"
	"image"
	"slices"
	"testing"

	"gioui.org/io/pointer"

	"tradecraft/internal/market"
)

// What the page does when an answer comes while the person points, clicks or waits for another market or
// size (the review of stage 4's PR 14).

// heldSpawn keeps the page's requests until release runs them: an answer that is on its way.
type heldSpawn struct{ fns []func() }

func (s *heldSpawn) spawn(fn func()) { s.fns = append(s.fns, fn) }

func (s *heldSpawn) release() {
	fns := s.fns
	s.fns = nil
	for _, fn := range fns {
		fn()
	}
}

// A click made in the frame in which a new answer comes is read against the tiles that were under the
// pointer, and the card is of the tile under the pointer.
func TestAClickInTheFrameOfAnAnswerOpensTheTileClicked(t *testing.T) {
	heatForget()
	h := heatOpen(t, "/heatmap/stock/", heatUSFake(60), image.Pt(1280, 800))
	h.frames(3)
	r := h.boxOf("US:TAA")
	x, y := float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2
	h.w.Move(x, y)
	h.frames(1)
	// The next answer has the same tiles the other way round, as a refresh can when the sizes moved.
	tiles := heatTiles(60)
	rev := slices.Clone(tiles)
	slices.Reverse(rev)
	h.p.post(func() { h.p.show(heatAnswer{market.HeatmapPage{Tiles: rev}, h.now}) })
	h.w.Send(h.w.PointerEvent(pointer.Press, x, y, pointer.ButtonPrimary), h.w.PointerEvent(pointer.Release, x, y, 0))
	h.frames(2)
	if !slices.Equal(h.opened, []string{"US:TAA"}) {
		t.Errorf("a click on TAA opened %v", h.opened)
	}
	h.p.post(func() { h.p.show(heatAnswer{market.HeatmapPage{Tiles: tiles}, h.now}) })
	h.w.Move(x+1, y)
	under := h.p.tileAt(image.Pt(int(x+1), int(y)).Sub(h.p.mapRect.Min))
	if h.p.hover >= 0 && h.p.hover != under {
		t.Errorf("the card is of %s, the pointer is over %s", h.p.tiles[h.p.hover].Symbol, h.p.tiles[under].Symbol)
	}
}

// heatFailVolume is heatFake whose maps by volume don't come.
type heatFailVolume struct{ *heatFake }

func (f heatFailVolume) Heatmap(ctx context.Context, q market.HeatmapQuery) (market.HeatmapPage, error) {
	if q.SizeBy == "volume" {
		return market.HeatmapPage{}, errors.New("Nasdaq is resting")
	}
	return f.heatFake.Heatmap(ctx, q)
}

// The card names what the tiles that are shown are sized by, also while the map by another size is on its
// way; a size whose map doesn't come says why and offers Try again.
func TestTheCardNamesTheSizeShown(t *testing.T) {
	heatForget()
	fake := heatUSFake(60)
	h := heatOpen(t, "/heatmap/stock/", fake, image.Pt(1280, 800))
	h.p.env.Market = heatFailVolume{fake}
	h.frames(3)
	held := &heldSpawn{}
	h.p.spawn = held.spawn
	h.press("Market cap")
	h.pressText("Volume")
	r := h.boxOf("US:TAA")
	h.w.Move(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	h.frames(2)
	if h.p.cardRect.Empty() {
		t.Fatal("no card on TAA")
	}
	label := map[string]bool{}
	for _, tx := range h.w.Texts() {
		if tx.Bounds.In(h.p.cardRect) {
			label[tx.Text] = true
		}
	}
	if !label["Market cap"] || label["Volume"] {
		t.Errorf("while the map by volume is on its way, the card of a map by market cap has %v", label)
	}
	held.release()
	h.frames(2)
	if h.p.err == "" || !h.hasPart("Nasdaq is resting") {
		t.Errorf("a map by volume that didn't come says %q", h.p.err)
	}
	if _, ok := h.w.FindButton("Try again"); !ok {
		t.Error("no Try again")
	}
}

// While the map of another market is on its way, the old market's tiles aren't shown under its name.
func TestASwitchOfMarketDoesntShowTheOldTiles(t *testing.T) {
	heatForget()
	h := heatOpen(t, "/heatmap/stock/", heatUSFake(60), image.Pt(1280, 800))
	h.frames(3)
	held := &heldSpawn{}
	h.p.spawn = held.spawn
	h.press("US largest 500")
	h.pressText("India")
	if len(h.p.tiles) != 0 || len(h.p.laid.Boxes) != 0 || !h.has("Loading…") {
		t.Errorf("while India's map is on its way the page shows %d tiles", len(h.p.laid.Boxes))
	}
	held.release()
	h.frames(2)
	if len(h.p.tiles) != 20 || h.p.mapShown != "india" {
		t.Errorf("India's answer shows %d tiles of %q", len(h.p.tiles), h.p.mapShown)
	}
}
