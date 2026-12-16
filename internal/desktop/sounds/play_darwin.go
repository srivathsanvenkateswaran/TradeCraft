package sounds

func playWAV(wav []byte) (func(), error) { return playFile(wav, []string{"afplay"}) }
