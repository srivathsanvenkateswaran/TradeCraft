//go:build !darwin && !linux && !windows

package sounds

import "errors"

// playWAV has no player here: in a browser the page plays PCM through Web Audio instead.
func playWAV([]byte) (func(), error) {
	return nil, errors.New("sounds: there is no player for this system")
}
