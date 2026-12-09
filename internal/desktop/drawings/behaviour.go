package drawings

import "fmt"

// Behaviour is what a tool's file registers: its defaults and, from Task D6 on, how it is drawn and
// edited. The catalogue says what the toolbar shows; a tool without a Behaviour is listed there but can't
// be armed, and its saved drawings aren't drawn.
type Behaviour struct {
	Defaults func() Style // TradingView's defaults for the tool
	Toolbar  []Control    // the selected drawing's toolbar, left of Settings (PR 5 renders them)
	Settings []Tab        // the settings dialog's tabs (PR 5 renders them)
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

// Built is whether a tool has its Behaviour: whether it can be armed and its drawings drawn.
func Built(id string) bool { return behaviourOf(id) != nil }

func behaviourOf(id string) *Behaviour { return behaviours[id] }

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
	RowLine       RowKind = iota // a colour and a width
	RowColor                     // a colour
	RowCheckColor                // a check box and a colour
	RowNumber                    // a number field
	RowSelect                    // a select of Options
	RowText                      // the text field
	RowPoint                     // a point's price and bar
	RowHeader                    // a section's header
	RowLevels                    // a Fib retracement's levels
)

// Row is a row of a settings tab.
type Row struct {
	Kind    RowKind
	Label   string
	Key     string // what it writes: "color", "inputs.risk"
	Options []string
}
