//go:build race && !js

package shell

// A seed takes about ten times as long under the race detector.
func init() { simSeeds = 8 }
