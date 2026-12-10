package shell

import (
	"gioui.org/io/key"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// What the drawing column shows of a tool: its icon, its tooltip and the group whose button it is on
// (measurements 24.1 to 24.4; the drawing-tools spec, sections 1.1 to 1.12).

// toolIcons is each tool's icon, ours (Task D20).
var toolIcons = map[string]*icons.Icon{
	"trend": icons.ToolTrend, "ray": icons.ToolRay, "extended": icons.ToolExtended, "hline": icons.ToolHline,
	"hray": icons.ToolHray, "vline": icons.ToolVline, "crossline": icons.ToolCrossline, "channel": icons.ToolChannel,
	"fib": icons.ToolFib, "long": icons.ToolLong, "short": icons.ToolShort, "pricerange": icons.ToolPricerange,
	"daterange": icons.ToolDaterange, "measure": icons.ToolDatepricerange, "rect": icons.ToolRect,
	"text": icons.ToolText, "note": icons.ToolNote,
	"tool:measure": icons.Measure, "tool:zoomin": icons.ZoomIn, "tool:zoomout": icons.ZoomOut,
}

// toolIcon is a tool's icon, nil for one the app doesn't know.
func toolIcon(id string) *icons.Icon { return toolIcons[id] }

// trendHint is what Trendline's button says after ⇧, where tradingview.com's says that the key draws the
// line at angles of 45° (24.3, 1.1); the words are ours.
const trendHint = "— keeps the line at 45° steps"

// toolTip is a tool's tooltip: its name, its shortcut as the window's system prints it, and the plain-words
// description as a second line. Measure has ⇧ and the words after it ("⇧ + Click on the chart", 24.3), and
// Trendline ⇧ and trendHint, as TradingView's button has them; its ⌥T is in its flyout row.
func (s *Shell) toolTip(info *drawings.Info) kit.Tip {
	tip := kit.Tip{Name: info.Name, Hint: info.Hint, Desc: info.Desc}
	switch {
	case info.ID == "trend":
		tip.Keys, tip.Hint = kit.Shortcut{Key: shiftKey(s.cfg.GOOS)}, trendHint
	case info.Key != "":
		tip.Keys = toolShortcut(*info)
	case info.Shift:
		tip.Keys = kit.Shortcut{Key: shiftKey(s.cfg.GOOS)}
	}
	return tip
}

// shiftKey is how the window's system names Shift on its own.
func shiftKey(goos string) string {
	return kit.Shortcut{Mods: key.ModShift, Key: "x"}.Parts(goos)[0]
}

// groupTips are the names of the groups' strips, TradingView's (24.3).
var groupTips = map[drawings.Group]string{
	drawings.GroupTrend: "Trend tools", drawings.GroupFib: "Gann and Fibonacci tools",
	drawings.GroupForecast: "Forecasting and measurement tools", drawings.GroupShapes: "Geometric shapes",
	drawings.GroupAnnotation: "Annotation tools",
}

// groupFirst is the tool a group's button shows before one was picked from it: TradingView's, or the group's
// first built tool when that one isn't built. Geometric shapes starts on Brush, which the app doesn't have,
// so it is its first built tool.
var groupFirst = map[drawings.Group]string{
	drawings.GroupTrend: "trend", drawings.GroupFib: "fib", drawings.GroupForecast: "long",
	drawings.GroupAnnotation: "text",
}

// groupOf is a group's built tools in TradingView's order, and the one its button shows: the one last picked
// from it, or else the group's first. A group without a built tool has neither.
func (s *Shell) groupOf(g drawings.Group) (tools []*drawings.Info, shown *drawings.Info) {
	for _, info := range drawings.Catalogue() {
		if info.Group != g || !drawings.Built(info.ID) {
			continue
		}
		in, _ := drawings.InfoOf(info.ID)
		tools = append(tools, in)
	}
	if len(tools) == 0 {
		return nil, nil
	}
	var last string
	s.prefs.view(func(p *Prefs) { last = p.Draw.LastTool[groupNames[g]] })
	for _, id := range []string{last, groupFirst[g]} {
		for _, in := range tools {
			if id != "" && in.ID == id {
				return tools, in
			}
		}
	}
	return tools, tools[0]
}

// The Cursors group is the shell's: the pointer's modes aren't tools of the catalogue (Task D23).

// cursorInfo is a cursor mode as the column shows it.
type cursorInfo struct {
	id   string // how Prefs.Draw.Cursor names it
	name string // TradingView's
	icon *icons.Icon
	desc string // the drawing-tools spec's, section 1.2
}

// crossCursor is the cursor a window starts with.
var crossCursor = cursorInfo{"cross", "Cross", icons.CursorCross,
	"The normal pointer: two thin lines show the exact price and time under your mouse."}
