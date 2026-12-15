package main

import "tradecraft/internal/market"

// market is every panel's data for the desktop's shells: the server's own marketinfo.Local, one a process, which
// its routes serve to the browsers too. Stage 4's PR 7 puts it in the shell.Config that newShell makes.
func (d *desktop) market() market.Source { return d.srv.Market() }
