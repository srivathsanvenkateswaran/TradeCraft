package shell

import "gioui.org/layout"

// What stage 4 keeps for one chart. Each part is filled by the pull request that owns it, in its own
// files; the frame gives it a place in the slot and ends it when the chart goes.

// slotPart is one of them. stop ends what it has running (a subscription, a goroutine); closeSlot calls it
// once, when the chart goes with a smaller grid or the shell closes.
type slotPart struct {
	stop func()
}

// halt runs the part's stop, once.
func (p *slotPart) halt() {
	if p.stop != nil {
		p.stop()
		p.stop = nil
	}
}

// slotClosers and slotDialogClosers are what files have asked to be told of a chart that goes.
var (
	slotClosers       []func(s *Shell, sl *slot)
	slotDialogClosers []func(s *Shell, sl *slot)
)

// onSlotClose has fn called when a chart goes, within it, before its parts are stopped: from an init function.
func onSlotClose(fn func(s *Shell, sl *slot)) { slotClosers = append(slotClosers, fn) }

// onSlotDialogsClose has fn called when the dialogs that were opened for a chart must close, because the
// chart goes or the shell does (closeDialogsOf): from an init function. fn closes its own.
func onSlotDialogsClose(fn func(s *Shell, sl *slot)) {
	slotDialogClosers = append(slotDialogClosers, fn)
}

// slotFrames is what files have asked to be called for every chart in every frame.
var slotFrames []func(s *Shell, sl *slot, gtx layout.Context, late bool)

// onSlotFrame has fn called twice in every frame for every chart that isn't behind a maximized one, within
// it: early, once the chart has the frame's bars, studies and replay cut and before it is laid out, and
// late, after the frame's clicks and edits, where a run that they made due starts. It is called from an
// init function.
func onSlotFrame(fn func(s *Shell, sl *slot, gtx layout.Context, late bool)) {
	slotFrames = append(slotFrames, fn)
}

// slotFrame calls them for the slot the shell works on.
func (s *Shell) slotFrame(gtx layout.Context, late bool) {
	for _, fn := range slotFrames {
		fn(s, s.slot, gtx, late)
	}
}

// stopParts ends what stage 4 keeps for sl.
func (s *Shell) stopParts(sl *slot) {
	for _, fn := range slotClosers {
		fn(s, sl)
	}
	sl.alertLines.halt()
	sl.orders.halt()
	sl.strategies.halt()
	sl.events.halt()
}
