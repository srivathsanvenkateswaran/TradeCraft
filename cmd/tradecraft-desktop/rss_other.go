//go:build !unix

package main

import "time"

// peakRSSMB is not measured on this platform.
func peakRSSMB() float64 { return 0 }

// cpuTime isn't measured either.
func cpuTime() (time.Duration, bool) { return 0, false }
