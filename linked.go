package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// The small portable page keeps its existing cap. Long films stream a
// companion reel directly to disk, keeping just one shot's geometry in memory.
var errLayerBudget = errors.New("layer data exceeds the standalone page budget")

func (ed *editList) linkedReel(movie, out string, data object) error {
	return publish(out, func(tmp string) error {
		return withFile(tmp, func(w io.Writer) error {
			if _, e := io.WriteString(w, "OFL1"); e != nil {
				return e
			}
			f, e := os.Open(movie)
			if e != nil {
				return e
			}
			n, e := io.Copy(w, f)
			f.Close()
			if e != nil {
				return e
			}
			manifest := object{"movieBytes": n, "name": filepath.Base(movie), "program": data}
			samples := sampleAt(ed.frames, ed.film.FPS)
			manifest["stemBytes"] = 44 + 4*samples
			for _, stem := range []string{"voice", "effects"} {
				if _, e := w.Write(wavHeader(samples, 2)); e != nil {
					return e
				}
				for _, c := range ed.cuts {
					for i := 0; i < c.frames; i++ {
						if _, e := w.Write(ed.mix(c, i, stem)); e != nil {
							return e
						}
					}
				}
			}
			var entries []object
			for _, c := range ed.cuts {
				s, e := compile(c.scene, ed.dir)
				if e != nil {
					return e
				}
				counter := &reelWriter{w, 0}
				if e := writeGLB(counter, s, false, 0, s.FPS); e != nil {
					return fmt.Errorf("shot %s: %w", c.id, e)
				}
				if counter.n > 128<<20 {
					return fmt.Errorf("shot %s exceeds 128 MiB, split this individual shot", c.id)
				}
				entries = append(entries, object{"id": c.id, "first": c.first, "frames": c.frames, "size": counter.n})
			}
			manifest["shots"] = entries
			b, e := json.Marshal(manifest)
			if e != nil {
				return e
			}
			if len(b) > 32<<20 {
				return fmt.Errorf("reel manifest exceeds 32 MiB")
			}
			if _, e = w.Write(b); e != nil {
				return e
			}
			return binary.Write(w, binary.LittleEndian, uint32(len(b)))
		})
	})
}

type reelWriter struct {
	w io.Writer
	n int
}

func (r *reelWriter) Write(p []byte) (int, error) { n, e := r.w.Write(p); r.n += n; return n, e }
