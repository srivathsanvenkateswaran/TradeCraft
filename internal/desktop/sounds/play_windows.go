package sounds

import (
	"errors"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// PlaySoundW's flags.
const (
	sndAsync     = 0x0001
	sndNoDefault = 0x0002
	sndMemory    = 0x0004
)

var (
	playSound = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")
	// playingWAV keeps the WAV that PlaySoundW plays from memory alive until it is stopped or replaced.
	playingWAV []byte
	wavMu      sync.Mutex
)

// playWAV plays from memory, without waiting. Windows plays one such sound at a time, and a call with no
// sound stops it.
func playWAV(wav []byte) (func(), error) {
	if len(wav) == 0 {
		return nil, errors.New("sounds: no sound to play")
	}
	if err := playSound.Find(); err != nil {
		return nil, err
	}
	wavMu.Lock()
	defer wavMu.Unlock()
	playingWAV = wav
	if ok, _, err := playSound.Call(uintptr(unsafe.Pointer(&wav[0])), 0, sndMemory|sndAsync|sndNoDefault); ok == 0 {
		playingWAV = nil
		return nil, err
	}
	return func() {
		wavMu.Lock()
		defer wavMu.Unlock()
		playSound.Call(0, 0, 0)
		playingWAV = nil
	}, nil
}
