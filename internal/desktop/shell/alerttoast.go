package shell

import (
	"encoding/json"
	"fmt"
	"image/color"
	"strings"
	"time"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// A fired alert's toast. Each shell shows one for every fire while its tab is shown; a tab that was
// hidden at the fire shows none when it comes back, as the log has it. The sound and the system's
// notification aren't the shell's: the desktop process plays and sends them once for a fire, whatever
// windows are open, and a page does only when its host doesn't (overview, decision 9).
//
// The toast is tradingview.com's (measurements 50.2 and 50.8): a card at the chart's bottom left that says
// "Alert on" with the symbol as a chip, the alert's message, an "Edit alert" link and the time of the fire in
// the chart's zone. It stays until it is closed, unless Settings › Alerts hides toasts by themselves. Several
// lie on each other under a button that counts them (the kit's toastcard.go). A press on the card shows the
// Alerts page's log.

const (
	// alertToastTime is how long a toast shows with "Automatically hide toasts" on (P).
	alertToastTime = 10 * time.Second
	// alertToastsMost is how many alert toasts are kept at once (P): the pile counts them.
	alertToastsMost = 50
	alertToastGroup = "alerts"
	alertToastID    = "alert:"
	alToastEdit     = "Edit alert"
)

// alToastTint is the alarm's colour on the toast's strip (50.2).
var alToastTint = color.NRGBA{R: 0x4d, G: 0xd0, B: 0xe1, A: 0xff}

// alertToasts is what the shell keeps of its alert toasts: nothing yet beyond what the host has.
type alertToasts struct{}

// BurstText is what one notification says of alerts that fired together: the one's own text, or how many
// they are with the first's text (our words). The desktop process and a page that notifies itself say it.
func BurstText(texts []string) string {
	switch len(texts) {
	case 0:
		return ""
	case 1:
		return texts[0]
	}
	return fmt.Sprintf("%d alerts fired: %s, and %d more", len(texts), texts[0], len(texts)-1)
}

// showAlertToast shows the toast of a fired alert's event, unless its alert asks for none. It is called
// in a frame.
func (s *Shell) showAlertToast(ev json.RawMessage) {
	e := readEvent(ev)
	chip := e.Symbol
	if strings.Contains(chip, ":") {
		chip = ticker(chip)
	}
	if a, ok := s.alertsOf().alertByID(e.AlertID); ok {
		if n := parseObj(a.Notify); n.has("toast") && string(compactJSON(n.vals["toast"])) == "false" {
			return
		}
	}
	note := ""
	if !e.At.IsZero() {
		note = e.At.In(s.alertZone()).Format("15:04:05")
	}
	set := s.alertSettings()
	s.host.ToastWith(kit.ToastOptions{
		ID: alertToastID + e.ID + "\x00" + e.AlertID, Title: "Alert on", Text: s.alEventText(&e), Note: note,
		Kind: kit.Alert, For: alertToastTime, Stay: !set.hideToasts, Close: true,
		Group: alertToastGroup, Most: alertToastsMost,
		Card: &kit.ToastCard{Icon: icons.Alert, Tint: alToastTint, Chip: chip, Link: alToastEdit},
	})
}

// alertToastEvents shows the Alerts page's log for a press on an alert's toast.
func (s *Shell) alertToastEvents() {
	for {
		id, ok := s.host.ToastClicked()
		if !ok {
			return
		}
		if strings.HasPrefix(id, alertToastID) {
			s.initAlertsPage().tab = 1
			s.openRailPage("alerts")
		}
	}
}

// alToastAction opens the alert of a toast whose "Edit alert" was pressed, and says whether id was such a
// toast's.
func (s *Shell) alToastAction(id string) bool {
	rest, ok := strings.CutPrefix(id, alertToastID)
	if !ok {
		return false
	}
	if _, alert, ok := strings.Cut(rest, "\x00"); ok {
		s.editAlert(alert)
	}
	return true
}
