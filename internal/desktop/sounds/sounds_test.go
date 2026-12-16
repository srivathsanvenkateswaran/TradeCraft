package sounds

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// peakOf is the largest magnitude of a WAV's samples.
func peakOf(t *testing.T, wav []byte) int {
	t.Helper()
	if len(wav) < 44 {
		t.Fatalf("%d bytes", len(wav))
	}
	peak := 0
	for i := 44; i+1 < len(wav); i += 2 {
		v := int(int16(binary.LittleEndian.Uint16(wav[i:])))
		peak = max(peak, v, -v)
	}
	return peak
}

func TestEverySoundRenders(t *testing.T) {
	if len(Names) != 12 {
		t.Errorf("%d sounds: %q", len(Names), Names)
	}
	seen := map[string]bool{}
	for _, name := range Names {
		if seen[name] {
			t.Errorf("%q twice", name)
		}
		seen[name] = true
		for _, volume := range []float64{1, 0.8, 0.25} {
			wav := WAV(name, volume, 2)
			n := 2 * Rate // samples in 2 s
			if len(wav) != 44+2*n {
				t.Fatalf("%s: %d bytes; want %d", name, len(wav), 44+2*n)
			}
			le := binary.LittleEndian
			if !bytes.Equal(wav[0:4], []byte("RIFF")) || le.Uint32(wav[4:]) != uint32(len(wav)-8) ||
				!bytes.Equal(wav[8:16], []byte("WAVEfmt ")) || le.Uint32(wav[16:]) != 16 || le.Uint16(wav[20:]) != 1 ||
				le.Uint16(wav[22:]) != 1 || le.Uint32(wav[24:]) != Rate || le.Uint32(wav[28:]) != 2*Rate ||
				le.Uint16(wav[32:]) != 2 || le.Uint16(wav[34:]) != 16 || !bytes.Equal(wav[36:40], []byte("data")) ||
				le.Uint32(wav[40:]) != uint32(2*n) {
				t.Fatalf("%s: the header is % x", name, wav[:44])
			}
			limit := int(math.Round(volume * Peak * math.MaxInt16))
			if p := peakOf(t, wav); p > limit || p < limit-limit/50 {
				t.Errorf("%s at %v: the peak is %d; want up to %d and near it", name, volume, p, limit)
			}
			if pcm := PCM(name, volume, 2); len(pcm) != n {
				t.Errorf("%s: %d samples of PCM", name, len(pcm))
			}
		}
		// Repeated to the time asked for: heard again in the second second, and faded out at the end
		// rather than cut.
		pcm := PCM(name, 1, 2)
		second := 0
		for _, v := range pcm[Rate:] {
			second = max(second, int(v), -int(v))
		}
		if second < math.MaxInt16/4 {
			t.Errorf("%s isn't heard again: %d", name, second)
		}
		if last := int(pcm[len(pcm)-1]); last > math.MaxInt16/200 || last < -math.MaxInt16/200 {
			t.Errorf("%s ends on %d", name, last)
		}
	}
	if WAV("Nope", 1, 2) != nil || PCM("Nope", 1, 2) != nil {
		t.Error("an unknown sound renders")
	}
}

func TestVolumeScales(t *testing.T) {
	for _, name := range Names {
		full, half := peakOf(t, WAV(name, 1, 1)), peakOf(t, WAV(name, 0.5, 1))
		if d := full - 2*half; d < -2 || d > 2 {
			t.Errorf("%s: the peak is %d at full volume and %d at half", name, full, half)
		}
		if p := peakOf(t, WAV(name, 0, 1)); p != 0 {
			t.Errorf("%s: %d at no volume", name, p)
		}
		if a, b := peakOf(t, WAV(name, 7, 1)), full; a != b {
			t.Errorf("%s: a volume over 1 is %d, not %d", name, a, b)
		}
	}
}

func TestANewSoundReplacesTheOld(t *testing.T) {
	var started [][]byte
	stopped := map[int]int{}
	old := player
	player = func(wav []byte) (func(), error) {
		i := len(started)
		started = append(started, wav)
		return func() { stopped[i]++ }, nil
	}
	t.Cleanup(func() { player = old })

	first, err := Play([]byte("one"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := Play([]byte("two"))
	if err != nil {
		t.Fatal(err)
	}
	if len(started) != 2 || stopped[0] != 1 || stopped[1] != 0 {
		t.Fatalf("started %q, stopped %v", started, stopped)
	}
	first() // late: the second plays on
	if stopped[0] != 1 || stopped[1] != 0 {
		t.Errorf("the first's stop, called again: %v", stopped)
	}
	second()
	second()
	if stopped[1] != 1 {
		t.Errorf("the second's stop: %v", stopped)
	}
	if _, err := Play([]byte("three")); err != nil || stopped[1] != 1 {
		t.Errorf("a stopped sound is stopped again: %v, %v", stopped, err)
	}
	Stop()
	if stopped[2] != 1 {
		t.Errorf("Stop: %v", stopped)
	}
}

// A sound is never rendered longer than MaxSecs, whatever is asked for: a duration that is huge or no
// number would be a slice no machine has.
func TestTheLengthIsCapped(t *testing.T) {
	for _, secs := range []float64{MaxSecs, MaxSecs + 1, 1e12, math.Inf(1)} {
		if got := len(PCM(Names[0], 1, secs)); got != MaxSecs*Rate {
			t.Errorf("%v seconds render %d samples, want %d", secs, got, MaxSecs*Rate)
		}
	}
	if got := len(PCM(Names[0], 1, math.NaN())); got == 0 || got > MaxSecs*Rate {
		t.Errorf("a duration that is no number renders %d samples", got)
	}
}
