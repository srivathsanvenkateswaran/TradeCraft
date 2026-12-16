package shell

import (
	"encoding/json"

	"gioui.org/layout"
)

type alertDialog struct{}
type alertsPage struct{}
type alertLineState struct{}
type alertToasts struct{}
type alertEntries struct{}
type alertSection struct{}

func (s *Shell) showAlertToast(ev json.RawMessage) {}
func (s *Shell) alertsFrame(gtx layout.Context)    { s.takeAlerts() }
func (s *Shell) alertLineEvents()                  {}
