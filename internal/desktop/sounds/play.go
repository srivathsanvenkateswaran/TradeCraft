package sounds

import "sync"

// player starts playing a WAV and returns at once, with a function that stops it. It is the system's
// (play_*.go), and a test's fake.
var player = playWAV

var (
	playing sync.Mutex
	current *playback // the sound playing, or nil
)

type playback struct{ stop func() }

// Play plays a WAV, such as WAV's, through the system's player: afplay on macOS, paplay or else aplay on
// Linux, PlaySoundW on Windows. It returns once the sound has started. A newer sound replaces the one
// playing, which is stopped first. stop stops this sound; once it has ended or another has replaced it,
// stop does nothing. In a browser, and on other systems, Play is an error.
func Play(wav []byte) (stop func(), err error) {
	playing.Lock()
	defer playing.Unlock()
	if current != nil {
		current.stop()
		current = nil
	}
	end, err := player(wav)
	if err != nil {
		return func() {}, err
	}
	p := &playback{stop: end}
	current = p
	return func() {
		playing.Lock()
		defer playing.Unlock()
		if current == p {
			p.stop()
			current = nil
		}
	}, nil
}

// Stop stops the sound playing, if there is one.
func Stop() {
	playing.Lock()
	defer playing.Unlock()
	if current != nil {
		current.stop()
		current = nil
	}
}
