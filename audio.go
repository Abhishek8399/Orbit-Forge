package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
)

const sampleRate = 48000

type soundSink interface {
	movieSink
	WritePCM([]byte, int) error
}

var openSoundMovie func(string, int, int, int) (soundSink, error)

// All edit points are on one integer sample clock, including fractional
// samples per frame. Never accumulate rounded per-frame durations.
func sampleAt(frame, fps int) int { return int(int64(frame) * sampleRate / int64(fps)) }
func pcm16(v float64) int16       { return int16(math.Round(clamp(v, -1, 1) * 32767)) }

func wavHeader(samples, channels int) []byte {
	size := samples * channels * 2
	b := make([]byte, 44)
	copy(b, "RIFF")
	copy(b[8:], "WAVEfmt ")
	copy(b[36:], "data")
	le := binary.LittleEndian
	for offset, value := range map[int]int{4: 36 + size, 16: 16, 24: sampleRate, 28: sampleRate * 2 * channels, 40: size} {
		le.PutUint32(b[offset:], uint32(value))
	}
	for offset, value := range map[int]int{20: 1, 22: channels, 32: 2 * channels, 34: 16} {
		le.PutUint16(b[offset:], uint16(value))
	}
	return b
}

func readTake(path string) ([]int16, error) {
	file, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer file.Close()
	b, e := io.ReadAll(io.LimitReader(file, 24<<20))
	if e != nil {
		return nil, e
	}
	if len(b) < 44 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" || int(binary.LittleEndian.Uint32(b[4:]))+8 != len(b) {
		return nil, fmt.Errorf("%s: incomplete or oversized WAV (limit 24 MiB)", path)
	}
	le := binary.LittleEndian
	channels := 0
	for i := 12; i+8 <= len(b); {
		n := int(le.Uint32(b[i+4:]))
		kind := string(b[i : i+4])
		i += 8
		if n < 0 || n > len(b)-i {
			break
		}
		data := b[i : i+n]
		switch kind {
		case "fmt ":
			if n < 16 || le.Uint16(data) != 1 || le.Uint32(data[4:]) != sampleRate || le.Uint16(data[14:]) != 16 {
				return nil, fmt.Errorf("%s: need PCM16, 48000 Hz", path)
			}
			channels = int(le.Uint16(data[2:]))
			if channels != 1 && channels != 2 {
				return nil, fmt.Errorf("%s: need mono or stereo", path)
			}
		case "data":
			if channels == 0 || n == 0 || n%(2*channels) != 0 {
				return nil, fmt.Errorf("%s: invalid samples", path)
			}
			out := make([]int16, n/(channels*2))
			for j := range out {
				k := j * channels * 2
				out[j] = int16(le.Uint16(data[k:]))
				if channels == 2 {
					out[j] = int16((int(out[j]) + int(int16(le.Uint16(data[k+2:])))) / 2)
				}
			}
			return out, nil
		}
		i += n + n%2
	}
	return nil, fmt.Errorf("%s: WAV missing data", path)
}

func saveTake(path string, pcm []int16) error {
	return publish(path, func(tmp string) error {
		return withFile(tmp, func(w io.Writer) error {
			if _, e := w.Write(wavHeader(len(pcm), 1)); e != nil {
				return e
			}
			return binary.Write(w, binary.LittleEndian, pcm)
		})
	})
}

type soundEvent struct {
	At       float64
	Kind     string
	Duration float64  `json:",omitempty"`
	Gain     *float64 `json:",omitempty"`
	Pan      float64
}

type take struct {
	start         int
	pcm           []int16
	gain, pan     float64
	speaker, text string
}

func (a take) mouth(t float64) float64 {
	i := int(t*sampleRate) - a.start
	if i < 0 || i >= len(a.pcm) {
		return 0
	}
	lo, hi := max(0, i-1200), min(len(a.pcm), i+1200)
	sum := 0.
	for j := lo; j < hi; j += 4 {
		v := float64(a.pcm[j]) / 32768
		sum += v * v
	}
	return smooth(math.Sqrt(sum*4/float64(hi-lo)) * 9)
}

// Short procedural impacts and movement noise. The seed is fixed so that
// resuming a render cannot change the mix.
func foley(ev soundEvent) (take, error) {
	var freq, decay, noise, seconds float64
	bed := ev.Kind == "engine" || ev.Kind == "village" || ev.Kind == "room"
	if (bed && !(ev.Duration >= .1 && ev.Duration <= 60)) || (!bed && ev.Duration != 0) {
		return take{}, fmt.Errorf("duration must be .1..60 seconds for ambience and zero for other effects")
	}
	switch ev.Kind {
	case "engine", "village", "room":
		seconds = ev.Duration
	case "step":
		freq, decay, noise, seconds = 102, 23, .4, .28
	case "knock":
		freq, decay, noise, seconds = 265, 28, .13, .22
	case "door":
		freq, decay, noise, seconds = 72, 13, .35, .6
	case "swoosh":
		freq, decay, noise, seconds = 0, 5, .9, .8
	case "seat":
		freq, decay, noise, seconds = 84, 12, .6, .5
	default:
		return take{}, fmt.Errorf("unknown effect %q", ev.Kind)
	}
	if ev.At < 0 || math.Abs(ev.Pan) > 1 || (ev.Gain != nil && (*ev.Gain < 0 || *ev.Gain > 2)) {
		return take{}, fmt.Errorf("invalid effect at %g", ev.At)
	}
	g := .32
	if ev.Gain != nil {
		g = *ev.Gain
	}
	a := take{start: int(math.Round(ev.At * sampleRate)), pcm: make([]int16, int(seconds*sampleRate)), gain: g, pan: ev.Pan}
	if bed {
		ambience(a.pcm, ev.Kind)
		return a, nil
	}
	prev := 0.
	for i := range a.pcm {
		t := float64(i) / sampleRate
		prev = mix(prev, unitHash(uint32(i+13))*2-1, .21)
		env := math.Exp(-decay*t) * sat(t*300)
		if ev.Kind == "swoosh" {
			env = math.Pow(math.Sin(math.Pi*t/seconds), 2)
		}
		a.pcm[i] = pcm16(env * ((1-noise)*math.Sin(tau*freq*t*(1-.23*t)) + noise*prev))
	}
	return a, nil
}

// Original procedural room tone, wind with occasional bird calls and a
// low engine hum. Smooth both edges so adjacent cuts do not click.
func ambience(pcm []int16, kind string) {
	low, air, phase := 0., 0., 0.
	for i := range pcm {
		t := float64(i) / sampleRate
		x := 2*unitHash(uint32(i+957)) - 1
		low, air = mix(low, x, .028), mix(air, x, .16)
		v := .62*low + .07*air
		switch kind {
		case "engine":
			phase += tau * (64 + 6*math.Sin(1.3*t) + 1.8*math.Sin(4.2*t)) / sampleRate
			v += .22*math.Sin(phase) + .095*math.Sin(phase*2) + .043*math.Sin(phase*3) + .2*air
		case "village":
			v *= 1.3 + .39*math.Sin(2.4*t)
			d := math.Mod(t+2.37, 3.17)
			if d < .45 {
				s := math.Mod(d, .225)
				v += .071 * math.Sin(tau*s*(1820+1250*s)) * math.Pow(math.Sin(math.Pi*s/.225), 4)
			}
		}
		fade := float64(min(i, len(pcm)-1-i)) / (sampleRate * .055)
		pcm[i] = pcm16(smooth(fade) * v)
	}
}

// Mix in frame-sized blocks. This avoids a whole-film float buffer.
func mixAudio(tracks []take, first, last int, stem string) []byte {
	b := make([]byte, (last-first)*4)
	active := make([]take, 0, len(tracks))
	for _, a := range tracks {
		if (stem == "voice" && a.speaker == "") || (stem == "effects" && a.speaker != "") || a.start >= last || a.start+len(a.pcm) <= first {
			continue
		}
		active = append(active, a)
	}
	if len(active) == 0 {
		return b
	}
	values := make([]float64, (last-first)*2)
	for _, a := range active {
		l, r := a.gain*math.Sqrt(1-a.pan), a.gain*math.Sqrt(1+a.pan)
		for i := max(first, a.start); i < min(last, a.start+len(a.pcm)); i++ {
			v := float64(a.pcm[i-a.start]) / 32768
			j := (i - first) * 2
			values[j] += v * l
			values[j+1] += v * r
		}
	}
	for j, v := range values {
		if math.Abs(v) > .88 {
			v = math.Copysign(.88+.115*math.Tanh((math.Abs(v)-.88)/.115), v)
		}
		binary.LittleEndian.PutUint16(b[j*2:], uint16(pcm16(v)))
	}
	return b
}
