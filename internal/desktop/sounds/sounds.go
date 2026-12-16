// Package sounds is TradeCraft's own sounds, for alerts and executions: a dozen short sounds synthesized from
// the tone and envelope tables in sounds_gen.go (go generate writes them, from gen/main.go's recipes), and
// Play, which plays one through the system's player. WAV and PCM render a sound; they are used in the
// browser too, where the page plays the samples through Web Audio, so this file and the tables import
// nothing that a browser lacks. The players are in the play_*.go files.
package sounds

//go:generate go run ./gen

import (
	"encoding/binary"
	"math"
)

// Rate is the sample rate of WAV and PCM, in samples a second. The samples are 16-bit and mono.
const Rate = 22050

// Peak is the largest sample at full volume, as a fraction of full scale.
const Peak = 0.89

// fade is how many samples at the end of a rendering fade to silence, 5 ms, so that a sound cut where secs
// ends doesn't click.
const fade = Rate / 200

// MaxSecs is the longest a sound is rendered, in seconds: an alert's soundSecs is anyone's to set, a
// paired browser's too, and a length without a bound would be a slice no machine has (alerts.MaxSoundSecs
// refuses more when the alert is made). TradingView's longest choice wasn't measured (P).
const MaxSecs = 60

// Names is the sounds, in the order a list of them shows.
var Names = func() []string {
	out := make([]string, len(table))
	for i, s := range table {
		out[i] = s.name
	}
	return out
}()

// A sound is notes that start within a period of samples, after which it repeats.
type sound struct {
	name   string
	period int32
	notes  []note
}

// A note is a frequency in Hz with its partials, from start (in samples) for as long as its envelope.
type note struct {
	start    int32
	freq     float32
	partials []partial
	env      []point
}

// A partial is a multiple of the note's frequency and its amplitude.
type partial struct{ ratio, amp float32 }

// A point of an envelope: a level at a sample from the note's start. The level is a straight line between
// two points, and 0 after the last.
type point struct {
	at    int32
	level float32
}

// level is the envelope at sample i.
func (n note) level(i int) float64 {
	env := n.env
	for k := 1; k < len(env); k++ {
		if i < int(env[k].at) {
			a, b := env[k-1], env[k]
			f := float64(i-int(a.at)) / float64(b.at-a.at)
			return float64(a.level) + f*float64(b.level-a.level)
		}
	}
	return 0
}

// render is one period of s, with its largest magnitude Peak.
func (s sound) render() []float64 {
	out := make([]float64, s.period)
	for _, n := range s.notes {
		for i := 0; i < len(out)-int(n.start); i++ {
			e := n.level(i)
			if e == 0 && i > 0 {
				continue
			}
			t := float64(i) / Rate
			v := 0.0
			for _, p := range n.partials {
				v += float64(p.amp) * math.Sin(2*math.Pi*float64(n.freq)*float64(p.ratio)*t)
			}
			out[int(n.start)+i] += e * v
		}
	}
	peak := 0.0
	for _, v := range out {
		peak = max(peak, math.Abs(v))
	}
	if peak > 0 {
		for i := range out {
			out[i] *= Peak / peak
		}
	}
	return out
}

func find(name string) (sound, bool) {
	for _, s := range table {
		if s.name == name {
			return s, true
		}
	}
	return sound{}, false
}

// PCM is the sound called name as 16-bit samples at Rate, repeated for secs seconds (once, for secs of 0
// or less or no number, and MaxSecs at most) and faded out at the end, with volume from 0 to 1 scaling it. An unknown name is nil.
func PCM(name string, volume, secs float64) []int16 {
	s, ok := find(name)
	if !ok {
		return nil
	}
	if !(volume > 0) {
		volume = 0
	}
	volume = min(volume, 1)
	one := s.render()
	n := len(one)
	if secs > 0 {
		n = int(math.Round(min(secs, MaxSecs) * Rate))
	}
	out := make([]int16, n)
	for i := range out {
		v := one[i%len(one)] * volume
		if left := n - 1 - i; left < fade {
			v *= float64(left) / fade
		}
		out[i] = int16(math.Round(v * math.MaxInt16))
	}
	return out
}

// WAV is PCM as a WAV file: a RIFF header and the samples, little-endian.
func WAV(name string, volume, secs float64) []byte {
	pcm := PCM(name, volume, secs)
	if pcm == nil {
		return nil
	}
	data := 2 * len(pcm)
	b := make([]byte, 44, 44+data)
	le := binary.LittleEndian
	copy(b[0:], "RIFF")
	le.PutUint32(b[4:], uint32(36+data))
	copy(b[8:], "WAVEfmt ")
	le.PutUint32(b[16:], 16)     // the format chunk's size
	le.PutUint16(b[20:], 1)      // PCM
	le.PutUint16(b[22:], 1)      // mono
	le.PutUint32(b[24:], Rate)   // samples a second
	le.PutUint32(b[28:], 2*Rate) // bytes a second
	le.PutUint16(b[32:], 2)      // bytes a sample
	le.PutUint16(b[34:], 16)     // bits a sample
	copy(b[36:], "data")
	le.PutUint32(b[40:], uint32(data))
	for _, v := range pcm {
		b = le.AppendUint16(b, uint16(v))
	}
	return b
}
