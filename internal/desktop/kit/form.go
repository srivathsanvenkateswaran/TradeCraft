package kit

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
)

// Lengths of a form, in dp: app.css's .field and .form-grid.
const (
	fieldGap = 3  // between a field's label and its control
	gridGap  = 10 // between the columns and between the rows
)

// Field is a form row: a Tiny Muted label over a control. The control gets the field's width, so a text
// field or a select without a width of its own fills a column of Grid.
func Field(gtx layout.Context, th *Theme, label string, control layout.Widget) layout.Dimensions {
	lgtx := gtx
	lgtx.Constraints.Min = image.Point{}
	name := th.Label(lgtx, label, Tiny, th.Muted).Size
	y := name.Y + gtx.Dp(fieldGap)
	gtx.Constraints.Min.Y = 0
	gtx.Constraints.Max.Y = max(0, gtx.Constraints.Max.Y-y)
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	size := control(gtx).Size
	return layout.Dimensions{Size: image.Pt(max(name.X, size.X, gtx.Constraints.Min.X), y+size.Y)}
}

// Grid lays fields out in two columns with a 10 dp gap, row by row. It is as wide as
// gtx.Constraints.Max.X, and a row is as high as the higher of its two fields.
func Grid(gtx layout.Context, fields ...layout.Widget) layout.Dimensions {
	if len(fields) == 0 {
		return layout.Dimensions{}
	}
	gap := gtx.Dp(gridGap)
	width := gtx.Constraints.Max.X
	column := max(0, (width-gap)/2)
	cgtx := gtx
	cgtx.Constraints.Min, cgtx.Constraints.Max.X = image.Pt(column, 0), column
	y, row := 0, 0
	for i, field := range fields {
		x := 0
		switch {
		case i%2 == 1:
			x = width - column
		case i > 0:
			y += row + gap
			row = 0
		}
		at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		row = max(row, field(cgtx).Size.Y)
		at.Pop()
	}
	return layout.Dimensions{Size: image.Pt(width, y+row)}
}
