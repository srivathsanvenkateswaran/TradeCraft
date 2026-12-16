package kit

import (
	"image"
	"strconv"
	"testing"

	"gioui.org/layout"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// With headings taller and shorter than the rows, and as high, at 1× and 2× and at every 7th dp of scroll,
// against a model of where each row is: every visible row is in InView and drawn once, RowTop and RowAt
// agree with the model, and a click every 5 dp goes to the row under it, or to nothing on the heading stuck
// at the top. A section has no heading and one is empty.
func TestSectionsEveryOffsetAndClick(t *testing.T) {
	for _, c := range []struct{ row, head int }{{30, 36}, {62, 40}, {30, 30}} {
		for _, scale := range []int{1, 2} {
			th := NewTheme(theme.Dark, shaper)
			s := float32(scale)
			l := &List{RowHeight: unit.Dp(c.row), HeadHeight: unit.Dp(c.head), Selected: -1}
			rows := []int{3, 0, 5, 2, 7}
			secs := sectionsOf(th, rows...)
			secs[3].Head = nil // a section without a heading
			var clicked []int
			const H = 200
			w := kittest.New(t, image.Pt(300, H).Mul(scale), s, func(gtx layout.Context) {
				for {
					f, ok := l.Clicked(gtx)
					if !ok {
						break
					}
					clicked = append(clicked, f)
				}
				l.LayoutSections(gtx, th, secs, func(gtx layout.Context, sec, i int, _ RowState) layout.Dimensions {
					return th.Label(gtx, "r"+strconv.Itoa(sec)+"."+strconv.Itoa(i), Small, th.Text)
				})
			})
			// The model: the top of every flat row, heading or row, in dp.
			type item struct{ top, h, sec, i int }
			var items []item
			y := 0
			for k, n := range rows {
				if secs[k].Head != nil {
					items = append(items, item{y, c.head, k, -1})
					y += c.head
				}
				for i := 0; i < n; i++ {
					items = append(items, item{y, c.row, k, i})
					y += c.row
				}
			}
			total := y
			for off := 0; off <= total-H; off += 7 {
				l.ScrollBy(float32((off * scale) - l.Offset()))
				w.Frame()
				w.Frame()
				if l.Offset() != off*scale {
					t.Fatalf("%v %dx: offset %d want %d", c, scale, l.Offset(), off*scale)
				}
				_, stuck := l.Stuck()
				seen := map[string]int{}
				for _, tx := range w.Texts() {
					seen[tx.Text]++
				}
				first, end := l.InView()
				for f, it := range items {
					vis := it.top+it.h > off && it.top < off+H
					if vis && (f < first || f >= end) {
						t.Errorf("%v %dx off %d: flat %d visible but InView %d-%d", c, scale, off, f, first, end)
					}
					if it.i >= 0 {
						name := "r" + strconv.Itoa(it.sec) + "." + strconv.Itoa(it.i)
						if seen[name] > 1 {
							t.Errorf("%v %dx off %d: %s drawn %d times", c, scale, off, name, seen[name])
						}
						if fl, into := l.RowAt((it.top + 1) * scale); fl != f || into != scale {
							t.Errorf("%v %dx: RowAt(top+1 of %d) = %d,%d", c, scale, f, fl, into)
						}
						if l.RowTop(f) != it.top*scale {
							t.Errorf("%v %dx: RowTop(%d)=%d want %d", c, scale, f, l.RowTop(f), it.top*scale)
						}
					}
				}
				// Click every 5 dp.
				for py := 1; py < H; py += 5 {
					clicked = clicked[:0]
					w.Click(150*s, float32(py)*s+0.5)
					w.Frame()
					want := -1
					if !image.Pt(150*scale, py*scale).In(stuck) {
						for f, it := range items {
							if py+off >= it.top && py+off < it.top+it.h && it.i >= 0 {
								want = f
							}
						}
					}
					got := -1
					if len(clicked) > 0 {
						got = clicked[0]
					}
					if got != want || len(clicked) > 1 {
						t.Errorf("%v %dx off %d: click at %d -> %v want %d", c, scale, off, py, clicked, want)
					}
				}
			}
		}
	}
}
