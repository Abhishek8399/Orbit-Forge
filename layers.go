package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
)

// An optional local editor can carry the underlying animated shots and PCM
// stems. They never travel through the model's context or its tool results.
func (ed *editList) productionLayers() (object, error) {
	const budget = 128 << 20
	stereoBytes := 44 + 4*sampleAt(ed.frames, ed.film.FPS)
	remaining := budget - stereoBytes*2
	if remaining < 0 {
		return nil, fmt.Errorf("voice and effects exceed the 128 MiB editor layer budget. Split this project into sequences or omit -layers")
	}
	shots := make([]object, 0, len(ed.cuts))
	for _, c := range ed.cuts {
		s, err := compile(c.scene, ed.dir)
		if err != nil {
			return nil, fmt.Errorf("3D layers for %q: %w", c.id, err)
		}
		var b bytes.Buffer
		if err = writeGLB(&b, s, false, 0, s.FPS); err != nil {
			return nil, fmt.Errorf("animated shot %q: %w", c.id, err)
		}
		remaining -= b.Len()
		if remaining < 0 {
			return nil, fmt.Errorf("layers exceed 128 MiB at shot %q. Split this project into sequences or omit -layers", c.id)
		}
		var lines []object
		for _, track := range c.tracks {
			if track.speaker != "" {
				lines = append(lines, object{"in": float64(track.start) / sampleRate, "out": float64(track.start+len(track.pcm)) / sampleRate, "text": track.text})
			}
		}
		shots = append(shots, object{"id": c.id, "first": c.first, "frames": c.frames, "lines": lines, "model": base64.StdEncoding.EncodeToString(b.Bytes())})
	}
	layers := object{"shots": shots, "frames": ed.frames}
	for _, stem := range []string{"voice", "effects"} {
		var b bytes.Buffer
		b.Grow(stereoBytes)
		b.Write(wavHeader(sampleAt(ed.frames, ed.film.FPS), 2))
		for _, c := range ed.cuts {
			for i := 0; i < c.frames; i++ {
				b.Write(ed.mix(c, i, stem))
			}
		}
		layers[stem] = base64.StdEncoding.EncodeToString(b.Bytes())
	}
	return layers, nil
}
