package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type cameraPass struct {
	g    *gpuSession
	opt  Options
	name string
}

func newPass(w, h int, backend string, aa int) (*cameraPass, error) {
	p := &cameraPass{opt: Options{Width: w, Height: h, AA: aa, AO: true, Bounces: 1}, name: "cpu"}
	if err := p.opt.validate(); err != nil {
		return nil, err
	}
	if backend == "cpu" {
		return p, nil
	}
	if backend != "auto" && backend != "gpu" {
		return nil, fmt.Errorf("use auto, gpu or cpu")
	}
	g, e := startGPU(w, h)
	if e != nil {
		if backend == "gpu" {
			return nil, e
		}
		fmt.Fprintln(os.Stderr, "GPU unavailable, using CPU:", e)
		return p, nil
	}
	p.g = g
	p.name = g.Renderer
	return p, nil
}
func (p *cameraPass) close() error {
	if p.g != nil {
		return p.g.close()
	}
	return nil
}
func (p *cameraPass) clear() error {
	if p.g != nil {
		return p.g.clear()
	}
	return nil
}
func (p *cameraPass) image(s *Studio, t float64) (*image.RGBA, error) {
	if p.g != nil {
		return p.g.render(s, t)
	}
	return s.render(t, p.opt)
}
func previewSize(f Film, edge int) (int, int) {
	k := min(1., float64(edge)/float64(max(f.Width, f.Height)))
	return max(2, int(float64(f.Width)*k/2+.5)*2), max(2, int(float64(f.Height)*k/2+.5)*2)
}
func (ed *editList) audioDir(dir string) error {
	if dir == "" {
		return fmt.Errorf("supply -o new-directory")
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0755); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0755); err != nil {
		return err
	}
	for _, stem := range []string{"voice", "effects", "mix"} {
		if e := publish(filepath.Join(dir, stem+".wav"), func(name string) error {
			return withFile(name, func(w io.Writer) error {
				if _, e := w.Write(wavHeader(sampleAt(ed.frames, ed.film.FPS), 2)); e != nil {
					return e
				}
				for _, c := range ed.cuts {
					for i := 0; i < c.frames; i++ {
						if _, err := w.Write(ed.mix(c, i, stem)); err != nil {
							return err
						}
					}
				}
				return nil
			})
		}); e != nil {
			return e
		}
	}
	if sub := ed.subtitles(); sub != "" {
		return marker(filepath.Join(dir, "dialogue.srt"), sub)
	}
	return nil
}
func (ed *editList) board(p *cameraPass, out string) error {
	if len(ed.cuts) > 48 {
		return fmt.Errorf("board limit is 48 shots, split into reels")
	}
	w, h := p.opt.Width, p.opt.Height
	canvas := image.NewRGBA(image.Rect(0, 0, 3*w, h*len(ed.cuts)))
	for j, c := range ed.cuts {
		s, e := compile(c.scene, ed.dir)
		if e != nil {
			return e
		}
		for k, f := range []int{0, c.frames / 2, c.frames - 1} {
			frame, e := p.image(s, float64(f)/float64(s.FPS))
			if e != nil {
				return e
			}
			draw.Draw(canvas, image.Rect(k*w, j*h, (k+1)*w, (j+1)*h), frame, image.Point{}, draw.Src)
		}
		if e := p.clear(); e != nil {
			return e
		}
	}
	return publish(out, func(tmp string) error { return savePNG(tmp, canvas) })
}

// Include both sides of each cut, even when it falls between whole seconds.
func sampleFrames(c cut, fps int) []int {
	result := []int{0}
	for f := fps - c.first%fps; f < c.frames-1; f += fps {
		result = append(result, f)
	}
	if c.frames > 1 {
		result = append(result, c.frames-1)
	}
	return result
}

func (ed *editList) sheet(p *cameraPass, out string) ([]int, error) {
	var times []int
	for _, c := range ed.cuts {
		for _, f := range sampleFrames(c, ed.film.FPS) {
			times = append(times, c.first+f)
		}
		if len(times) > 512 {
			return nil, fmt.Errorf("sheet exceeds 512 samples, split into reels")
		}
	}
	w, h := p.opt.Width, p.opt.Height
	cols := min(5, len(times))
	rows := (len(times) + cols - 1) / cols
	if w*h*cols*rows > 32000000 {
		return nil, fmt.Errorf("sheet exceeds 32 megapixels, split into reels")
	}
	canvas := image.NewRGBA(image.Rect(0, 0, cols*w, rows*h))
	index := 0
	for _, c := range ed.cuts {
		s, err := compile(c.scene, ed.dir)
		if err != nil {
			return nil, err
		}
		for _, f := range sampleFrames(c, ed.film.FPS) {
			frame, err := p.image(s, float64(f)/float64(s.FPS))
			if err != nil {
				return nil, fmt.Errorf("%s frame %d: %w", c.id, f, err)
			}
			x, y := index%cols*w, index/cols*h
			draw.Draw(canvas, image.Rect(x, y, x+w, y+h), frame, image.Point{}, draw.Src)
			index++
		}
		if err := p.clear(); err != nil {
			return nil, err
		}
	}
	return times, publish(out, func(tmp string) error { return savePNG(tmp, canvas) })
}

func (p *cameraPass) cached(s *Studio, dir string, i int) (*image.RGBA, bool, error) {
	t := float64(i) / float64(s.FPS)
	if dir == "" {
		img, e := p.image(s, t)
		return img, false, e
	}
	path := filepath.Join(dir, fmt.Sprintf("%06d.png", i))
	if _, e := os.Lstat(path); e == nil {
		img, e := verifiedPNG(path, p.opt.Width, p.opt.Height)
		return img, true, e
	} else if !os.IsNotExist(e) {
		return nil, false, e
	}
	img, e := p.image(s, t)
	if e != nil {
		return nil, false, e
	}
	e = publish(path, func(tmp string) error {
		return withFile(tmp, func(w io.Writer) error {
			enc := png.Encoder{CompressionLevel: png.BestSpeed}
			return enc.Encode(w, img)
		})
	})
	if e != nil {
		return nil, false, e
	}
	sum, e := checksum(path)
	if e != nil {
		return nil, false, e
	}
	if existing, err := os.ReadFile(path + ".sha256"); err == nil && strings.TrimSpace(string(existing)) == sum {
		return img, false, nil
	}
	return img, false, marker(path+".sha256", sum)
}

type review struct{ Revision, Movie, Checksum string }

func (ed *editList) approve(cache, token string) error {
	if token == "" || token != ed.revision {
		return fmt.Errorf("render requires -approve with the current full revision from a completed preview")
	}
	var r review
	path := filepath.Join(cache, "review", token+".json")
	if e := readSpec(path, &r); e != nil {
		return fmt.Errorf("preview this revision first: %w", e)
	}
	if r.Revision != token || !strings.EqualFold(filepath.Ext(r.Movie), ".mp4") {
		return fmt.Errorf("invalid preview receipt")
	}
	h, e := checksum(r.Movie)
	if e != nil {
		return e
	}
	if h != r.Checksum {
		return fmt.Errorf("reviewed preview changed, create a fresh preview")
	}
	return nil
}
func (ed *editList) record(cache, out string) error {
	file, e := filepath.Abs(out)
	if e != nil {
		return e
	}
	hash, e := checksum(file)
	if e != nil {
		return e
	}
	path := filepath.Join(cache, "review", ed.revision+".json")
	data, e := json.Marshal(review{ed.revision, file, hash})
	if e != nil {
		return e
	}
	// Keep the previous receipt for diagnosis while allowing a new,
	// successfully encoded preview to supersede a moved or stale take.
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	if old, e := os.ReadFile(path); e == nil {
		if string(old) == string(data) {
			return nil
		}
		backup := path + "." + digest(old) + ".previous"
		if e := marker(backup, string(old)); e != nil && !os.IsExist(e) {
			return e
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	tmp, e := os.CreateTemp(filepath.Dir(path), ".preview-*")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(data)
	if closeErr := tmp.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	return os.Rename(tmp.Name(), path)
}
func (ed *editList) bindProfile(p *cameraPass) {
	aa := p.opt.AA
	if p.g != nil {
		aa = 1
	}
	ed.revision = digest([]any{ed.revision, p.name, aa})
}
func (ed *editList) movie(p *cameraPass, dest, cache string, keep bool, status object) error {
	if openSoundMovie == nil {
		return fmt.Errorf("MP4 with sound needs Windows x64 Media Foundation")
	}
	sub := ed.subtitles()
	srt := strings.TrimSuffix(dest, filepath.Ext(dest)) + ".srt"
	if sub != "" {
		if _, err := os.Lstat(srt); err == nil {
			return fmt.Errorf("subtitle %s exists, choose a new output name", srt)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	peak := 0.
	reused := 0
	err := publish(dest, func(tmp string) (err error) {
		writer, e := openSoundMovie(tmp, p.opt.Width, p.opt.Height, ed.film.FPS)
		if e != nil {
			return e
		}
		defer func() {
			err = errors.Join(err, writer.Close())
			if err == nil && len(ed.imports) > 0 {
				err = alignFilmClock(tmp, ed.frames, ed.film.FPS)
			}
		}()
		for _, c := range ed.cuts {
			s, e := compile(c.scene, ed.dir)
			if e != nil {
				return e
			}
			dir := ""
			if keep {
				dir = filepath.Join(cache, "frames", digest([]any{c.key, p.opt, p.name}))
			}
			for i := 0; i < c.frames; i++ {
				img, hit, e := p.cached(s, dir, i)
				if e != nil {
					return fmt.Errorf("%s frame %d: %w", c.id, i, e)
				}
				if hit {
					reused++
				}
				if e = writer.Write(img); e != nil {
					return fmt.Errorf("%s frame %d: %w", c.id, i, e)
				}
				pcm := ed.mix(c, i, "mix")
				peak = max(peak, peakPCM(pcm))
				if e = writer.WritePCM(pcm, sampleAt(c.first+i, s.FPS)); e != nil {
					return fmt.Errorf("%s audio at frame %d: %w", c.id, i, e)
				}
			}
			if e := p.clear(); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	status["peak"] = peak
	status["reused_frames"] = reused
	if sub != "" {
		if err := marker(srt, sub); err != nil {
			return err
		}
		status["subtitles"] = srt
	}
	return nil
}
func (ed *editList) benchmark(p *cameraPass, status object) error {
	var total time.Duration
	count := 0
	var size int64
	for k := 0; k < min(4, len(ed.cuts)); k++ {
		c := ed.cuts[k*len(ed.cuts)/min(4, len(ed.cuts))]
		s, e := compile(c.scene, ed.dir)
		if e != nil {
			return e
		}
		for _, u := range []float64{0, .25, .5, .75, .95} {
			start := time.Now()
			img, e := p.image(s, u*s.Seconds)
			if e != nil {
				return e
			}
			total += time.Since(start)
			count++
			counter := &byteCounter{}
			enc := png.Encoder{CompressionLevel: png.BestSpeed}
			if e := enc.Encode(counter, img); e != nil {
				return e
			}
			size += counter.n
		}
		if e := p.clear(); e != nil {
			return e
		}
	}
	status["sampled_frames"] = count
	status["render_ms_per_frame"] = float64(total.Microseconds()) / float64(count) / 1e3
	status["estimated_render_seconds_excluding_io_and_encode"] = math.Round(total.Seconds()*float64(ed.frames)/float64(count)*100) / 100
	status["estimated_png_cache_bytes"] = size * int64(ed.frames) / int64(count)
	return nil
}

type byteCounter struct{ n int64 }

func (c *byteCounter) Write(b []byte) (int, error) { c.n += int64(len(b)); return len(b), nil }

func filmCLI(args []string) (err error) {
	if len(args) < 2 {
		return fmt.Errorf("use film check|benchmark|board|sheet|audio|model|preview|render|resume FILM.json")
	}
	mode, path := args[0], args[1]
	fs := flag.NewFlagSet("film", flag.ContinueOnError)
	out := fs.String("o", "", "new output")
	cache := fs.String("cache", filepath.Join(filepath.Dir(path), ".orbit-cache"), "local voice, preview receipts and frame cache")
	backend := fs.String("backend", "auto", "auto, gpu or cpu")
	aa := fs.Int("aa", 1, "CPU samples along each axis")
	approval := fs.String("approve", "", "reviewed preview revision")
	shot := fs.String("shot", "", "shot id for animated GLB")
	stream := fs.Bool("stream", false, "skip frame cache for a one-pass movie")
	if e := fs.Parse(args[2:]); e != nil {
		return e
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments %v", fs.Args())
	}
	ext := strings.ToLower(filepath.Ext(*out))
	switch mode {
	case "preview", "render", "resume":
		if ext != ".mp4" {
			return fmt.Errorf("supply -o new.mp4")
		}
	case "board", "sheet":
		if ext != ".png" {
			return fmt.Errorf("supply -o new.png")
		}
	case "model":
		if ext != ".glb" || *shot == "" {
			return fmt.Errorf("supply -shot ID -o new.glb")
		}
	case "audio", "check", "benchmark":
	default:
		return fmt.Errorf("unknown film command %q", mode)
	}
	if mode == "resume" && *stream {
		return fmt.Errorf("resume requires cached frames")
	}
	start := time.Now()
	ed, e := compileFilm(path, *cache)
	if e != nil {
		return e
	}
	status := ed.summary()
	if mode == "check" {
		// Provide measured spans so the story compiler can fit articulation
		// to a recording or a cached voice without estimating speech length.
		var spans []object
		for _, c := range ed.cuts {
			for _, a := range c.tracks {
				if a.speaker != "" {
					spans = append(spans, object{"shot": c.id, "speaker": a.speaker,
						"start": float64(a.start) / sampleRate, "duration": float64(len(a.pcm)) / sampleRate})
				}
			}
		}
		if len(spans) > 0 {
			status["speech"] = spans
		}
		return report(status)
	}
	if mode == "audio" {
		if err = ed.audioDir(*out); err != nil {
			return err
		}
		status["stems"] = *out
		return report(status)
	}
	if mode == "model" {
		for _, c := range ed.cuts {
			if c.id == *shot {
				s, e := compile(c.scene, ed.dir)
				if e != nil {
					return e
				}
				if e = publish(*out, func(tmp string) error {
					return withFile(tmp, func(w io.Writer) error { return writeGLB(w, s, false, 0, s.FPS) })
				}); e != nil {
					return e
				}
				return report(object{"model": *out, "shot": c.id, "frames": c.frames})
			}
		}
		return fmt.Errorf("unknown shot %q", *shot)
	}
	w, h := ed.film.Width, ed.film.Height
	if mode == "preview" {
		w, h = previewSize(ed.film, 640)
	} else if mode == "sheet" {
		w, h = previewSize(ed.film, 320)
	} else if mode == "board" {
		w, h = previewSize(ed.film, 384)
	}
	p, e := newPass(w, h, *backend, *aa)
	if e != nil {
		return e
	}
	defer func() { err = errors.Join(err, p.close()) }()
	if mode == "render" || mode == "resume" || mode == "preview" {
		ed.bindProfile(p)
		status["revision"] = ed.revision
		if mode != "preview" {
			if err = ed.approve(*cache, *approval); err != nil {
				return fmt.Errorf("preview with the same renderer and sampling settings: %w", err)
			}
		}
	}
	status["renderer"] = p.name
	status["width"] = w
	status["height"] = h
	switch mode {
	case "sheet":
		status["sample_frames"], err = ed.sheet(p, *out)
	case "board":
		err = ed.board(p, *out)
	case "benchmark":
		err = ed.benchmark(p, status)
	default:
		err = ed.movie(p, *out, *cache, !*stream, status)
		if err == nil && mode == "preview" {
			err = ed.record(*cache, *out)
		}
	}
	if err != nil {
		return err
	}
	if err = p.close(); err != nil {
		return err
	}
	status["elapsed_seconds"] = time.Since(start).Seconds()
	if *out != "" {
		status["output"] = *out
	}
	return report(status)
}
