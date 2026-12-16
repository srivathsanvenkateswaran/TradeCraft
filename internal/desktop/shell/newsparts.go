package shell

import "sync"

// newsParts is what a shell keeps of stage 4's news, calendars, events and financials (PR 15): the
// Calendars panel, the charts' events, and the Fundamentals source of the Indicators dialog.
type newsParts struct {
	cal calendarsPage
	ev  chartEvents
	fin finParts
}

var newsStates sync.Map // *Shell to *newsParts

// newsOf is s's.
func (s *Shell) newsOf() *newsParts {
	if v, ok := newsStates.Load(s); ok {
		return v.(*newsParts)
	}
	v, _ := newsStates.LoadOrStore(s, &newsParts{})
	return v.(*newsParts)
}

func init() {
	// A closed shell's questions end with it.
	addShellInit("news-calendars-financials", func(s *Shell) {
		s.onClose(func() {
			if v, ok := newsStates.LoadAndDelete(s); ok {
				v.(*newsParts).close()
			}
		})
	})
}

// close stops what the parts have under way.
func (p *newsParts) close() {
	p.cal.loads.Stop()
	p.ev.close()
	p.fin.loads.Stop()
}
