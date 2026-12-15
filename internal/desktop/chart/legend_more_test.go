package chart

import (
	"image"
	"testing"
)

// buttonsOf is the buttons drawn on the legend row of study id.
func buttonsOf(c *Chart, id string) []legendHit {
	var out []legendHit
	for _, h := range c.leg.hits {
		if h.study == id && h.act != actRow {
			out = append(out, h)
		}
	}
	return out
}

func hoverStudyRow(m *mouse, id string) image.Rectangle {
	for _, h := range m.c.leg.hits {
		if h.study == id && h.act == actRow {
			m.hover(float32(h.r.Min.X+5), float32(h.r.Min.Y+h.r.Dy()/2))
			return h.r
		}
	}
	return image.Rectangle{}
}

func TestAnIndicatorRowHasMoreWhenTheAppAsksForIt(t *testing.T) {
	for _, more := range []bool{false, true} {
		c := testChart()
		c.StudyMore = more
		e := emaStudy(2000)
		c.SetStudies([]Study{e})
		m := newMouse(c)
		if hoverStudyRow(m, e.ID).Empty() {
			t.Fatal("no row")
		}
		var acts []LegendAct
		for _, h := range buttonsOf(c, e.ID) {
			acts = append(acts, h.act)
		}
		want := []LegendAct{ActHide, ActSettings, ActRemove}
		if more {
			want = append(want, ActMore)
		}
		if len(acts) != len(want) {
			t.Fatalf("StudyMore %v: buttons %v, want %v", more, acts, want)
		}
		for i := range want {
			if acts[i] != want[i] {
				t.Errorf("StudyMore %v: buttons %v, want %v", more, acts, want)
			}
		}
	}
}

func TestMoreOnAnIndicatorReportsItsStudy(t *testing.T) {
	c := testChart()
	c.StudyMore = true
	e := emaStudy(2000)
	c.SetStudies([]Study{e})
	m := newMouse(c)
	hoverStudyRow(m, e.ID)
	for _, h := range buttonsOf(c, e.ID) {
		if h.act == ActMore {
			m.click(float32(h.r.Min.X+5), float32(h.r.Min.Y+5))
		}
	}
	m.frame()
	ev := c.LegendEvents()
	if len(ev) != 1 || ev[0].Act != ActMore || ev[0].Study != e.ID || ev[0].Compare != "" {
		t.Errorf("events %+v", ev)
	}
}
