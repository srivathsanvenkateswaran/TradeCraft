package shell

// Notification is a sound and a system notification as a dialog previews them.
type Notification struct {
	Title, Body string
	Sound       string  // one of Notifier.Sounds, "" for none
	SoundSecs   float64 // how long the sound plays, repeated; 0 is once
	Volume      float64 // 0 to 1: the alert volume of Settings › Alerts
	OS          bool    // also as a notification of the system
}

// Notifier is what the shell asks of its surface: the sounds' names and a preview in the dialogs.
// Notifying about an event isn't the shell's: the desktop process does it once for every alert fire and
// paper execution, whatever windows are open (overview, decision 9), and the page does it only when its
// host doesn't. A shell shows toasts, and with Config.Notifier nil it shows those and nothing else.
type Notifier interface {
	Preview(n Notification)
	StopSound()
	Sounds() []string // the names, in order
}

// soundNames is the sounds a dialog offers: none without a notifier.
func (s *Shell) soundNames() []string {
	if s.cfg.Notifier == nil {
		return nil
	}
	return s.cfg.Notifier.Sounds()
}

// previewSound plays what a dialog's row would: nothing without a notifier.
func (s *Shell) previewSound(n Notification) {
	if s.cfg.Notifier != nil {
		s.cfg.Notifier.Preview(n)
	}
}

// stopSound ends a preview.
func (s *Shell) stopSound() {
	if s.cfg.Notifier != nil {
		s.cfg.Notifier.StopSound()
	}
}
