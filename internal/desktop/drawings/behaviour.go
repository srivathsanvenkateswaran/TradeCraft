package drawings

import "fmt"

// Behaviour is what a tool's file registers: its defaults, how it is drawn and how it is edited. The
// catalogue says what the toolbar shows; a tool without a Behaviour is listed there but can't be armed, and
// its saved drawings aren't drawn.
type Behaviour struct {
	Defaults func() Style                                                  // TradingView's defaults for the tool
	Build    func(d *Drawing, sp Space, st Look, out *Scene)               // appends the drawing's scene; Build keeps it in the pane
	Handles  func(d *Drawing, sp Space, dst []Handle) []Handle             // nil: a round handle on each point
	Drag     func(d *Drawing, sp Space, h int, to Point, at Pt, mods Mods) // nil: Points[h] = to
	Move     func(d *Drawing, sp Space, bars, dy float64)                  // nil: every point (Task D7)
	Finish   func(d *Drawing, sp Space, dark bool)                         // nil; called once after the last click, with the theme it is made in
	Toolbar  []Control                                                     // the selected drawing's toolbar, left of Settings (PR 5 renders them)
	Settings []Tab                                                         // the settings dialog's tabs (PR 5 renders them)
	// Text is a tool whose last click opens the text box on the chart (Task D54): Text and Note. Its new
	// drawing is written when the box closes, with its text, and not at all when the box is left empty; and
	// a click on the selected drawing's text opens the box again.
	Text bool
}

// AsksForText is whether tool id's last click opens the text box (Behaviour.Text).
func AsksForText(id string) bool {
	b := behaviourOf(id)
	return b != nil && b.Text
}

// Mods is the keys held during a click or a drag that change where a point goes.
type Mods struct {
	Shift bool // the constraint to 0°, 45° and 90°
	Flip  bool // ⌘ on a Mac, Ctrl elsewhere (P): the magnet the other way for this point
}

// behaviours is the registry, filled by the tool files' init functions.
var behaviours = map[string]*Behaviour{}

// Register gives a tool of the catalogue its Behaviour. It panics on an id the catalogue doesn't have and
// on one registered twice: both are a mistake in a tool's file.
func Register(id string, b Behaviour) {
	if _, ok := InfoOf(id); !ok {
		panic(fmt.Sprintf("drawings: Register of %q, which the catalogue doesn't have", id))
	}
	if _, ok := behaviours[id]; ok {
		panic(fmt.Sprintf("drawings: %q registered twice", id))
	}
	behaviours[id] = &b
}

// Override gives the tool id the Behaviour b, whether or not it has one, until restore is called, which puts
// back what it had. It is for tests, here and in the packages that draw, that need a tool to behave in a
// known way: `t.Cleanup(drawings.Override("trend", b))`. It panics on an id the catalogue doesn't have. Like
// Register, it isn't safe while other goroutines read the registry.
func Override(id string, b Behaviour) (restore func()) {
	if _, ok := InfoOf(id); !ok {
		panic(fmt.Sprintf("drawings: Override of %q, which the catalogue doesn't have", id))
	}
	old, had := behaviours[id]
	behaviours[id] = &b
	return func() {
		if had {
			behaviours[id] = old
		} else {
			delete(behaviours, id)
		}
	}
}

// Unbuild takes tool id's Behaviour away until restore is called, which puts it back: a tool of the catalogue
// that isn't built, for tests now that every tool is (`t.Cleanup(drawings.Unbuild("note"))`). It panics on an id
// the catalogue doesn't have, and isn't safe while other goroutines read the registry.
func Unbuild(id string) (restore func()) {
	if _, ok := InfoOf(id); !ok {
		panic(fmt.Sprintf("drawings: Unbuild of %q, which the catalogue doesn't have", id))
	}
	old, had := behaviours[id]
	delete(behaviours, id)
	return func() {
		if had {
			behaviours[id] = old
		}
	}
}

// Built is whether a tool has its Behaviour: whether it can be armed and its drawings drawn.
func Built(id string) bool { return behaviourOf(id) != nil }

func behaviourOf(id string) *Behaviour { return behaviours[id] }

// BehaviourOf is the tool's Behaviour, for what the selected drawing's toolbar and dialog show: its
// controls and its tabs. It is false for a tool that isn't built.
func BehaviourOf(id string) (*Behaviour, bool) {
	b := behaviourOf(id)
	return b, b != nil
}

// ControlKind is what a button of the selected drawing's toolbar does.
type ControlKind uint8

// The toolbar's buttons (measurements 25.2). Task D35 gives them their meaning.
const (
	LineColor ControlKind = iota
	FillColor
	TextColor
	StopColor
	TargetColor
	WidthMenu
	StyleMenu
	FontSizeMenu
	WidthMenuNarrow // the width's menu on a button 38 dp wide without the number: Parallel channel's (25.2)
)

// Control is a button of the selected drawing's toolbar.
type Control struct {
	Kind ControlKind
	Name string // TradingView's tooltip: "Line tool colors"
	Key  string // what it writes: "color", "style.width", "style.fill"
}

// Tab is a tab of a drawing's settings dialog.
type Tab struct {
	Name string // "Style", "Text", "Coordinates", "Inputs"
	Rows []Row
}

// RowKind is what a row of the settings dialog holds.
type RowKind uint8

// The dialog's rows (measurements 25.5). Task D37 gives them their meaning.
const (
	RowLine       RowKind = iota // a colour and a width: Key is the colour's, and the width is "style.width"
	RowColor                     // a colour
	RowCheckColor                // a check box and a colour
	RowNumber                    // a number field
	RowSelect                    // a select of Options
	RowText                      // the text field
	RowPoint                     // a point's price and bar, or one of them (Row.Part)
	RowHeader                    // a section's header
	RowLevels                    // a Fib retracement's levels
	RowWidth                     // a width alone: Key is "style.width"
	// RowTextStyle is the text's colour and size on one row without a name, as TradingView's Text tab has
	// them: Key is the colour's, the size is "style.fontSize" with Options as its choices.
	RowTextStyle
	// RowAlign is Text alignment: a select of Top, Middle and Bottom and one of Left, Center and Right. Key is
	// "style.textAlign", saved as "top center"; Options are the tool's defaults, the vertical one first, and
	// after them the vertical choices' names when the tool has its own (a Rectangle's Top, Inside, Bottom).
	RowAlign
	// RowTextColor is RowTextStyle with a name before it: a Note's and a position's Text.
	RowTextColor
)

// Row is a row of a settings tab.
type Row struct {
	Kind  RowKind
	Label string
	Key   string // what it writes: "color", "inputs.risk"
	// Options is a RowSelect's choices, the font sizes of a RowTextStyle or a RowTextColor, a RowAlign's two
	// defaults, and the units of a RowNumber that has a select after its field (UnitValues).
	Options []string
	Part    PointPart // a RowPoint's fields
	// NoOpacity is a colour row whose popup has no opacity (30.4).
	NoOpacity bool
}

// PointPart is which of a point's two coordinates a RowPoint shows: a Horizontal line's dialog has the
// price alone and a Vertical line's the bar alone (25.4).
type PointPart uint8

const (
	PointBoth  PointPart = iota // a price field and a bar-number field
	PointPrice                  // the price field alone
	PointBar                    // the bar-number field alone
)
