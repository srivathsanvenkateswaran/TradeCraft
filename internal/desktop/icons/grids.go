package icons

import "strings"

// Grid is the Layout setup menu's picture of a grid by its layouts.Grid Picture, "s" to "16c4": the drawing in
// src/grid-<picture>.svg, an outline cut into the grid's cells (measurements 31.2). nil for a picture there
// is no drawing of.
//
// Each is in a box of 21 drawn at 21 dp: the outline is 19 × 17 at 1, 1, or 17 × 15 for the eight grids
// whose button is smaller, and the box's last rows are empty.
func Grid(picture string) *Icon {
	var b strings.Builder
	b.WriteString("Grid")
	for _, part := range strings.Split(picture, "-") {
		if part == "" {
			return nil
		}
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	name := b.String()
	for _, named := range all {
		if named.name == name {
			return named.icon
		}
	}
	return nil
}
