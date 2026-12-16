package sounds

// playWAV plays through PulseAudio or PipeWire's paplay, and through ALSA's aplay where that isn't there or
// has no server to play to.
func playWAV(wav []byte) (func(), error) {
	return playFile(wav, []string{"paplay"}, []string{"aplay", "-q"})
}
