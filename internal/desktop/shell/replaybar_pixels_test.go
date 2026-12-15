//go:build golden

package shell

import (
	"image"
	"image/color"
	"testing"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
)

// While the charts pick, Select bar is filled #303030 in the dark theme and keeps its normal text colour (35.4).
const barInsetPx = 3 // above the icon, inside the fill

func TestSelectBarWhilePickingIsPressed(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	press(t, ts.w, replayLabel)
	ts.w.Frame()
	ts.w.Move(ts.inSlot(0, 0.5, 0.5))
	ts.w.Frame()
	if !ts.rp.picking {
		t.Fatal("the replay isn't picking")
	}
	img := goldentest.Render(t, ts.w.Ops(), image.Pt(1280, 800))
	pick := button(t, ts.w, selectBarLabel)
	want := theme.Hex("#303030")
	got := img.At(pick.Min.X+pick.Dx()/2, pick.Min.Y+barInsetPx)
	if c := color.NRGBAModel.Convert(got).(color.NRGBA); c != want {
		t.Errorf("Select bar's fill is %v, want %v", c, want)
	}
}
