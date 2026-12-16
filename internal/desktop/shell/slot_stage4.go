package shell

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
