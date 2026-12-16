package shell

import (
	"context"
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// Chart snapshots: the header's "Take a snapshot", right of Settings (measurements 2), opens TradingView's
// menu "Chart snapshot" (32.14) with the two rows a local program can do: Download image (⌥⌘S) saves a PNG of
// the chart area through Config.Files, which a toast names, and Copy image (⇧⌘S) puts it on the clipboard.
// TradingView's other rows (Copy link, Open in new tab, Post image) are its services and aren't shown.
//
// The picture is the chart area: every chart of the grid in one image, or the maximized one (P), at the
// window's scale, with nothing of the window around it and no key, path or account name. In the frame a
// picture is asked in, the shell records what each chart draws (layoutRegions) and puts those drawings, and
// nothing that is over the charts, in ops of their own, which the binary draws off screen (Images.Render):
// the shell itself links no renderer. The charts are as the frame has them, the crosshair included when the
// pointer is on one. A page has no renderer to draw them with and reads the same rectangle of its canvas
// instead, so its picture also has what is over the charts at that moment.

// The button's name, TradingView's, and the menu's width (32.14: 224.2).
const (
	snapshotName  = "Take a snapshot"
	snapshotMenuW = 224
)

// The snapshot's keys (12, 32.15).
var (
	snapshotKeys  = kit.Shortcut{Mods: key.ModShortcut | key.ModAlt, Key: "S"}
	copyImageKeys = kit.Shortcut{Mods: key.ModShortcut | key.ModShift, Key: "S"}
)

// Images is the binary's part of a snapshot.
type Images interface {
	// Render gives done the PNG of the chart area: ops draw it, size px large, with its top left at the
	// origin; rect is where the area is in the window, in px, for a page, which reads its canvas there once
	// the frame being laid out is drawn. ops refer to the frame that is being laid out: they are drawn before
	// Render returns, or not at all. done may be called on any goroutine, also before Render returns.
	Render(ops *op.Ops, size image.Point, rect image.Rectangle, done func(png []byte, err error))
	// Copy puts a PNG on the system's clipboard.
	Copy(png []byte) error
	// CanCopy is whether Copy has a way to, and when it hasn't, a sentence that says what is missing: on a
	// Linux without wl-copy and xclip.
	CanCopy() (ok bool, hint string)
}

// snapshotState is what a shell keeps of its snapshots.
type snapshotState struct {
	button  kit.Area
	menu    kit.Menu
	pending bool // a picture is asked for, and taken at the end of the frame
	copy    bool // for the clipboard, not for a file
	// drawn is what each chart drew in this frame, by the slot's id, while a picture is asked for.
	drawn map[uint64]op.CallOp
}

// snapshotRecording is a chart's drawing being recorded for a picture.
type snapshotRecording struct {
	on    bool
	macro op.MacroOp
}

// snapshotRecord starts recording what the chart the shell works on draws, when a picture is asked for.
func (s *Shell) snapshotRecord(gtx layout.Context) snapshotRecording {
	if !s.toolsOf().snap.pending {
		return snapshotRecording{}
	}
	return snapshotRecording{on: true, macro: op.Record(gtx.Ops)}
}

// snapshotRecorded ends the recording, draws it in the frame, and keeps it for the picture.
func (s *Shell) snapshotRecorded(gtx layout.Context, rec snapshotRecording) {
	if !rec.on {
		return
	}
	call := rec.macro.Stop()
	call.Add(gtx.Ops)
	p := &s.toolsOf().snap
	if p.drawn == nil {
		p.drawn = map[uint64]op.CallOp{}
	}
	p.drawn[s.slot.id] = call
}

func (s *Shell) hasImages() bool { return s.cfg.Images != nil && s.cfg.Files != nil }

func init() {
	addShellInit("snapshot", func(s *Shell) {
		if !s.hasImages() {
			return
		}
		s.addHeaderItem(headerItem{
			ID: "snapshot", Group: afterSettings, Order: 10,
			Width:  func(gtx layout.Context, _ bool) int { return gtx.Dp(settingsButtonWidth) },
			Layout: s.layoutSnapshotButton,
		})
		s.addBinding(binding{Name: "S", Mods: snapshotKeys.Mods, Web: true, Do: func() { s.takeSnapshot(false) }})
		s.addBinding(binding{Name: "S", Mods: copyImageKeys.Mods, Web: true, Do: func() { s.takeSnapshot(true) }})
	})
	// The picture is taken after the frame's charts are laid out, as they are then.
	onSlotFrame(func(s *Shell, sl *slot, gtx layout.Context, late bool) {
		if late && sl == s.cur() && s.toolsOf().snap.pending {
			s.renderSnapshot(gtx)
		}
	})
}

// layoutSnapshotButton draws the header's button and reads its click and its menu's pick.
func (s *Shell) layoutSnapshotButton(gtx layout.Context, r image.Rectangle, _ bool) {
	p, th, dp := &s.toolsOf().snap, s.th, gtx.Dp
	a := &p.button
	for a.Clicked(gtx) {
		if p.menu.IsOpen(&s.host) {
			p.menu.Close(&s.host)
			continue
		}
		can, hint := s.cfg.Images.CanCopy()
		p.menu.MinWidth = snapshotMenuW
		p.menu.Items = []kit.MenuItem{
			{Header: "Chart snapshot"},
			{Label: "Download image", Keys: s.keysOf(snapshotKeys)},
			{Label: "Copy image", Keys: s.keysOf(copyImageKeys), Disabled: !can, Tip: kit.Tip{Name: hint}},
		}
		p.menu.Open(&s.host, &a.Button)
	}
	if i, ok := p.menu.Picked(gtx); ok {
		s.takeSnapshot(i == 2)
	}
	a.Label, a.Tip, a.Open = snapshotName, kit.Tip{Name: snapshotName, Keys: s.keysOf(snapshotKeys)}, p.menu.IsOpen(&s.host)
	box := image.Rectangle{Max: r.Size()}
	barFill(gtx, th, box, a, false, headerColoursOf(th.Name))
	t := op.Offset(image.Pt((box.Dx()-dp(indsIcon))/2, (box.Dy()-dp(indsIcon))/2)).Push(gtx.Ops)
	icons.Camera.Draw(gtx, indsIcon, th.Text)
	t.Pop()
	a.Layout(gtx, th, box.Size(), barRadius)
}

// takeSnapshot asks for a picture of the chart area at the end of the next frame: for the clipboard with
// copy, else for a file.
func (s *Shell) takeSnapshot(copy bool) {
	if !s.hasImages() {
		return
	}
	if copy {
		if ok, hint := s.cfg.Images.CanCopy(); !ok {
			s.host.Toast(hint, kit.Failure)
			return
		}
	}
	p := &s.toolsOf().snap
	p.pending, p.copy = true, copy
	s.cfg.Wake()
}

// snapshotArea is the part of the window the picture is of: the chart area, or the maximized chart.
func (s *Shell) snapshotArea() image.Rectangle {
	if s.maximized != nil {
		return s.maximized.rect
	}
	return s.regions.chart
}

// renderSnapshot puts what the charts drew in this frame into ops of their own and hands them to the binary. A
// picture asked for after the frame's charts were laid out waits for the next frame.
func (s *Shell) renderSnapshot(gtx layout.Context) {
	p := &s.toolsOf().snap
	if len(p.drawn) == 0 {
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	drawn := p.drawn
	p.pending, p.drawn = false, nil
	area := s.snapshotArea()
	if area.Empty() {
		return
	}
	ops := new(op.Ops)
	paint.FillShape(ops, s.th.Page, clip.Rect{Max: area.Size()}.Op())
	for _, sl := range s.slots {
		call, ok := drawn[sl.id]
		if !ok || s.hidden(sl) || sl.rect.Empty() {
			continue
		}
		t := op.Offset(sl.rect.Min.Sub(area.Min)).Push(ops)
		c := clip.Rect{Max: sl.rect.Size()}.Push(ops)
		call.Add(ops)
		c.Pop()
		t.Pop()
	}
	copy, name := p.copy, snapshotFile(s.cur().shown.Symbol, s.cfg.Now().UTC().Format("2006-01-02_15-04-05"))
	q := &s.toolsOf().queue
	s.cfg.Images.Render(ops, area.Size(), area, func(png []byte, err error) {
		q.later(s, func(s *Shell) {
			if err != nil {
				s.host.Toast("Couldn't draw the chart's image: "+err.Error(), kit.Failure)
				return
			}
			s.toolsGo(func(ctx context.Context) func(*Shell) {
				if copy {
					err := s.cfg.Images.Copy(png)
					return func(s *Shell) {
						if err != nil {
							s.host.Toast("Couldn't copy the chart's image: "+err.Error(), kit.Failure)
							return
						}
						s.host.Toast("Chart image copied to the clipboard", kit.Info)
					}
				}
				where, err := s.cfg.Files.Save(ctx, name, png)
				return func(s *Shell) {
					if err != nil {
						s.host.Toast("Couldn't save the chart's image: "+err.Error(), kit.Failure)
						return
					}
					s.host.Toast("Chart image saved: "+where, kit.Info)
				}
			})
		})
	})
}

// snapshotFile is the picture's file name: the symbol without its exchange and the moment, as TradingView
// names its downloads ("AAPL_2026-12-16_10-30-00.png").
func snapshotFile(sym, at string) string {
	name := strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || r == ' ' {
			return '-'
		}
		return r
	}, ticker(sym))
	if name == "" {
		name = "chart"
	}
	return name + "_" + at + ".png"
}
