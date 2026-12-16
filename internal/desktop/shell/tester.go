package shell

import "gioui.org/layout"

// testerTabID is the Strategy Tester's tab of the bottom panel.
const testerTabID = "tester"

func init() {
	addBottomTab(bottomTab{ID: testerTabID, Name: "Strategy Tester", Order: 30,
		Shown: func(s *Shell) bool {
			_, has := s.strategyStudy()
			return has
		},
		Layout: func(s *Shell, gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}})
}
