package shell

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"tradecraft/internal/desktop/kit"
)

// A fired alert's toast. Each shell shows one for every fire while its tab is shown; a tab that was
// hidden at the fire shows none when it comes back, as the log has it. The sound and the system's
// notification aren't the shell's: the desktop process plays and sends them once for a fire, whatever
// windows are open, and a page does only when its host doesn't (overview, decision 9).
//
// TradingView's toast wasn't seen (measurements 1.4, "Toast: not seen"), so this one is a proposal (P,
// measurements 38): the alert's name over what fired, the time under it in the chart's zone, and a button
// that closes it. A press on it shows the Alerts page's log. At most alertToastsMost show at once; when
// more fire, the older ones go and a line counts them.

const (
	// alertToastTime is how long a toast shows with "Automatically hide toasts" on (P).
	alertToastTime = 10 * time.Second
	// alertToastsMost is how many alert toasts show at once (P).
	alertToastsMost = 5
	alertToastGroup = "alerts"
	alertToastID    = "alert:"
)

// alertToasts is what the shell keeps of its alert toasts: nothing yet beyond what the host has.
type alertToasts struct{}

// moreAlerts is the line that counts the toasts that went (our words).
func moreAlerts(n int) string { return fmt.Sprintf("+%d more", n) }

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
	title := e.Symbol
	if strings.Contains(title, ":") {
		title = ticker(title)
	}
	if a, ok := s.alertsOf().alertByID(e.AlertID); ok {
		if n := parseObj(a.Notify); n.has("toast") && string(compactJSON(n.vals["toast"])) == "false" {
			return
		}
		if a.Name != "" {
			title = a.Name
		}
	}
	note := ""
	if !e.At.IsZero() {
		note = e.At.In(s.alertZone()).Format("15:04:05")
	}
	set := s.alertSettings()
	s.host.ToastWith(kit.ToastOptions{
		ID: alertToastID + e.ID, Title: title, Text: strings.TrimPrefix(e.Text, "Alert: "), Note: note,
		Kind: kit.Alert, For: alertToastTime, Stay: !set.hideToasts, Close: true,
		Group: alertToastGroup, Most: alertToastsMost, More: moreAlerts,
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
