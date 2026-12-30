package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Film struct {
	Version, Width, Height, FPS, Detail int
	Title                               string
	Cast                                map[string]Actor
	Sets                                map[string]Location
	Dictionary                          map[string]string
	Materials                           map[string]Finish
	Shots                               []Shot
}
type Location struct {
	Sky     Env
	Objects []Object
}
type Shot struct {
	ID, Set, Beat   string
	Seconds         float64
	Camera          Camera
	People, Objects []Object
	Dialogue        []Line
	Effects         []soundEvent
}
type cut struct {
	id, key       string
	scene         Scene
	first, frames int
	tracks        []take
}
type editList struct {
	film          Film
	dir, revision string
	cuts          []cut
	frames        int
	warnings      []string
	imports       []skinReport
}

func loadFilm(path string) (Film, error) {
	var f Film
	if e := readSpec(path, &f); e != nil {
		return f, e
	}
	if f.Version != 2 {
		return f, fmt.Errorf("film version must be 2")
	}
	if f.FPS == 0 {
		f.FPS = 24
	}
	if f.Width == 0 {
		f.Width = 1280
	}
	if f.Height == 0 {
		f.Height = 720
	}
	if f.Detail == 0 {
		f.Detail = 24
	}
	if e := (Options{Width: f.Width, Height: f.Height, AA: 1}).validate(); e != nil {
		return f, e
	}
	if f.Width%2 != 0 || f.Height%2 != 0 || f.Width < 64 || f.Height < 64 || f.FPS < 1 || f.FPS > 120 || f.Detail < 12 || f.Detail > 256 || len(f.Shots) < 1 || len(f.Shots) > 4096 {
		return f, fmt.Errorf("need even dimensions >=64, fps 1..120, detail 12..256 and 1..4096 shots")
	}
	return f, nil
}

func validateFilm(f Film) ([]request, error) {
	names := map[string]bool{}
	var jobs []request
	for _, sh := range f.Shots {
		if sh.ID == "" || names[sh.ID] {
			return nil, fmt.Errorf("empty or duplicate shot %q", sh.ID)
		}
		names[sh.ID] = true
		if _, ok := f.Sets[sh.Set]; !ok && sh.Set != "" {
			return nil, fmt.Errorf("shot %s: unknown set %q", sh.ID, sh.Set)
		}
		if sh.Seconds < 0 || sh.Seconds > 3600 {
			return nil, fmt.Errorf("shot %s: use up to 3600 seconds per cut", sh.ID)
		}
		visible := map[string]bool{}
		for _, p := range sh.People {
			if _, ok := f.Cast[p.ID]; !ok || p.ID == "" || visible[p.ID] || p.Person != nil || p.Shape != "" && p.Shape != "person" {
				return nil, fmt.Errorf("shot %s: unknown, repeated or overridden cast member %q", sh.ID, p.ID)
			}
			visible[p.ID] = true
		}
		for _, l := range sh.Dialogue {
			a, ok := f.Cast[l.Speaker]
			if !ok || l.Speaker == "" || strings.TrimSpace(l.Text) == "" || l.At != nil && (*l.At < 0 || *l.At > 3600) || l.Pause < 0 || l.Pause > 60 || (l.Gain != nil && (*l.Gain < 0 || *l.Gain > 3)) || math.Abs(l.Pan) > 1 {
				return nil, fmt.Errorf("shot %s: invalid dialogue timing, speaker, text or gain for %q", sh.ID, l.Speaker)
			}
			if l.Wav != "" {
				if filepath.Base(l.Wav) != l.Wav || strings.ContainsAny(l.Wav, "/\\:") || !strings.EqualFold(filepath.Ext(l.Wav), ".wav") {
					return nil, fmt.Errorf("shot %s: use a sibling .wav recording", sh.ID)
				}
			} else {
				q, e := speechRequest(a, l, f.Dictionary)
				if e != nil {
					return nil, fmt.Errorf("shot %s / %s: %w", sh.ID, l.Speaker, e)
				}
				jobs = append(jobs, q)
			}
		}
	}
	return jobs, nil
}

func compileFilm(path, cache string) (*editList, error) {
	f, e := loadFilm(path)
	if e != nil {
		return nil, e
	}
	jobs, e := validateFilm(f)
	if e != nil {
		return nil, e
	}
	files, e := batchVoice(jobs, filepath.Join(cache, "voice"))
	if e != nil {
		return nil, e
	}
	ed := &editList{film: f, dir: filepath.Dir(path)}
	exe, e := os.Executable()
	if e != nil {
		return nil, e
	}
	binaryKey, e := checksum(exe)
	if e != nil {
		return nil, e
	}
	keys := []string{binaryKey}
	pcm := map[string][]int16{}
	fileHashes := map[string]string{}
	for _, sh := range f.Shots {
		c := cut{id: sh.ID, first: ed.frames}
		set := f.Sets[sh.Set]
		objects := append([]Object(nil), set.Objects...)
		objects = append(objects, sh.Objects...)
		var sources []string
		cursor := 0
		for _, l := range sh.Dialogue {
			name := filepath.Join(ed.dir, l.Wav)
			if l.Wav == "" {
				q, _ := speechRequest(f.Cast[l.Speaker], l, f.Dictionary)
				name = files[digest(q)]
			}
			if _, ok := pcm[name]; !ok {
				key, e := checksum(name)
				if e != nil {
					return nil, e
				}
				fileHashes[name] = key
				samples, e := readTake(name)
				if e != nil {
					return nil, e
				}
				pcm[name] = samples
			}
			sources = append(sources, fileHashes[name])
			start := cursor
			if l.At != nil {
				start = int(math.Round(*l.At * sampleRate))
			}
			g := 1.
			if l.Gain != nil {
				g = *l.Gain
			}
			a := take{start, pcm[name], g, l.Pan, l.Speaker, l.Text}
			for _, prior := range c.tracks {
				if a.speaker == prior.speaker && a.start < prior.start+len(prior.pcm) && prior.start < a.start+len(a.pcm) {
					return nil, fmt.Errorf("shot %s: overlapping lines for %s", sh.ID, l.Speaker)
				}
			}
			c.tracks = append(c.tracks, a)
			cursor = max(cursor, start+len(a.pcm)+int(math.Round(l.Pause*sampleRate)))
		}
		for _, event := range sh.Effects {
			if event.At > 3600 {
				return nil, fmt.Errorf("shot %s: effect beyond one hour", sh.ID)
			}
			a, e := foley(event)
			if e != nil {
				return nil, fmt.Errorf("shot %s: %w", sh.ID, e)
			}
			c.tracks = append(c.tracks, a)
			cursor = max(cursor, a.start+len(a.pcm))
		}
		for _, person := range sh.People {
			actor := f.Cast[person.ID]
			person.Person = &actor
			person.Shape = "person"
			for _, a := range c.tracks {
				if a.speaker == person.ID {
					person.speech = append(person.speech, a)
				}
			}
			objects = append(objects, person)
		}
		seconds := sh.Seconds
		if seconds == 0 {
			seconds = max(1, float64(cursor)/sampleRate+.25)
		}
		c.frames = int(math.Ceil(seconds*float64(f.FPS) - 1e-9))
		if c.frames < 1 || c.frames > 3600*f.FPS {
			return nil, fmt.Errorf("shot %s: invalid duration", sh.ID)
		}
		limit := sampleAt(c.first+c.frames, f.FPS) - sampleAt(c.first, f.FPS)
		if cursor > limit {
			return nil, fmt.Errorf("shot %s: audio requires %.3fs but shot has %.3fs, omit seconds for auto-fit", sh.ID, float64(cursor)/sampleRate, float64(limit)/sampleRate)
		}
		c.scene = Scene{Width: f.Width, Height: f.Height, FPS: f.FPS, Seconds: float64(c.frames) / float64(f.FPS), Detail: f.Detail, Camera: sh.Camera, Sky: set.Sky, Materials: f.Materials, Objects: objects}
		s, err := compile(c.scene, ed.dir)
		if err != nil {
			return nil, fmt.Errorf("shot %s: %w", sh.ID, err)
		}
		ed.imports = append(ed.imports, s.imports...)
		if err := ed.inspect(s, sh.ID); err != nil {
			return nil, err
		}
		var refs func([]Object) error
		refs = func(objects []Object) error {
			for _, obj := range objects {
				if obj.Shape == "obj" || obj.Shape == "glb" || obj.Shape == "person" && obj.File != "" {
					h, e := checksum(filepath.Join(ed.dir, obj.File))
					if e != nil {
						return e
					}
					sources = append(sources, h)
				}
				if e := refs(obj.Children); e != nil {
					return e
				}
			}
			return nil
		}
		if e := refs(objects); e != nil {
			return nil, e
		}
		c.key = digest([]any{binaryKey, c.scene, sh.Dialogue, sh.Effects, sources})
		keys = append(keys, digest([]string{c.id, c.key}))
		ed.frames += c.frames
		if ed.frames > f.FPS*3600*4 {
			return nil, fmt.Errorf("split films longer than four hours into reels")
		}
		ed.cuts = append(ed.cuts, c)
	}
	ed.revision = digest(keys)
	return ed, nil
}

func actorPosition(o Object, t float64) V {
	p, _, _ := track(o.Keys, t, Pose{P: o.Pos, R: o.Rot, S: scalar(1)}, V{}, 0)
	return p.P.add(euler(p.R.add(o.Spin.mul(t))).rotate(bodyAt(o, t).pelvis))
}

func (ed *editList) inspect(s *Studio, id string) error {
	// Follow moving roots, including seat binding. These are actionable
	// blocking warnings, not a physical solver. Keep large crowds bounded.
	type cell struct{ x, y, z int }
	flagged := map[string]bool{}
	for i := 0; i <= min(240, int(math.Ceil(s.Seconds*12))); i++ {
		t := s.Seconds * float64(i) / float64(max(1, min(240, int(math.Ceil(s.Seconds*12)))))
		cells := map[cell]struct {
			id    string
			point V
		}{}
		for _, o := range s.Objects {
			if o.Shape != "person" {
				continue
			}
			p := actorPosition(o, t)
			x, y, z := int(math.Floor(p.X/.36)), int(math.Floor(p.Y/.36)), int(math.Floor(p.Z/.36))
			for u := x - 1; u <= x+1; u++ {
				for v := y - 1; v <= y+1; v++ {
					for w := z - 1; w <= z+1; w++ {
						prev, ok := cells[cell{u, v, w}]
						if !ok || prev.point.sub(p).length() >= .36 {
							continue
						}
						pair := prev.id + " / " + o.ID
						if !flagged[pair] && len(flagged) < 64 {
							ed.warnings = append(ed.warnings, fmt.Sprintf("%s: %s overlap near %.3fs", id, pair, t))
							flagged[pair] = true
						}
					}
				}
			}
			cells[cell{x, y, z}] = struct {
				id    string
				point V
			}{o.ID, p}
		}
	}
	// Sample framing, not just the first key. Close-ups may intentionally crop.
	for _, o := range s.Objects {
		if o.Shape != "person" {
			continue
		}
		outside := 0
		for i := 0; i <= 12; i++ {
			t := s.Seconds * float64(i) / 12
			c, e := s.lens(t, Options{Width: s.Width, Height: s.Height})
			if e != nil {
				return fmt.Errorf("shot %s: %w", id, e)
			}
			focus := actorPosition(o, t).add(V{0, .7, 0})
			if o.File != "" {
				focus = s.characterFocus(o, t)
			}
			d := focus.sub(c.pos)
			z := d.dot(c.forward)
			if z <= .02 || math.Abs(d.dot(c.right)) > z*c.spread*float64(s.Width)/2 || math.Abs(d.dot(c.up)) > z*c.spread*float64(s.Height)/2 {
				outside++
			}
		}
		if outside > 0 {
			ed.warnings = append(ed.warnings, fmt.Sprintf("%s / %s: head outside camera in %d of 13 samples", id, o.ID, outside))
		}
	}
	return nil
}
func (ed *editList) summary() object {
	fps := ed.film.FPS
	report := object{"revision": ed.revision, "title": ed.film.Title, "shots": len(ed.cuts), "frames": ed.frames, "fps": fps, "seconds": float64(ed.frames) / float64(fps), "audio_samples_per_channel": sampleAt(ed.frames, fps), "warnings": ed.warnings}
	if len(ed.imports) > 0 {
		report["skinned_characters"] = ed.imports
	}
	return report
}
func stamp(sample int) string {
	ms := (sample*1000 + sampleRate/2) / sampleRate
	return fmt.Sprintf("%02d:%02d:%02d,%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}
func (ed *editList) subtitles() string {
	var out strings.Builder
	i := 0
	for _, c := range ed.cuts {
		start := sampleAt(c.first, ed.film.FPS)
		sorted := append([]take(nil), c.tracks...)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].start < sorted[j].start })
		for _, a := range sorted {
			if a.speaker != "" {
				i++
				t := start + a.start
				fmt.Fprintf(&out, "%d\n%s --> %s\n%s\n\n", i, stamp(t), stamp(t+len(a.pcm)), strings.Join(strings.Fields(a.text), " "))
			}
		}
	}
	return out.String()
}
func (ed *editList) mix(c cut, i int, stem string) []byte {
	fps := ed.film.FPS
	origin := sampleAt(c.first, fps)
	return mixAudio(c.tracks, sampleAt(c.first+i, fps)-origin, sampleAt(c.first+i+1, fps)-origin, stem)
}
func peakPCM(b []byte) float64 {
	peak := 0.
	for i := 0; i+1 < len(b); i += 2 {
		peak = max(peak, math.Abs(float64(int16(binary.LittleEndian.Uint16(b[i:]))))/32768)
	}
	return peak
}
