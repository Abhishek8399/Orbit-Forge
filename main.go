// Orbit Forge is a local scene compiler, CPU renderer and animated model exporter.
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
	"runtime"
	"strconv"
	"strings"
	"time"
)

const version = "2.0.0-preview.4"
const help = `Orbit Forge   |   Local 3D engine

  orbitforge check scene.json
  orbitforge init new-folder  (extract the four embedded examples)
  orbitforge render scene.json -o still.png [-at 1.5] [-sheet 4]
  orbitforge render scene.json -o clip.mp4 [-from 0 -to 4] [-fps 24]
  orbitforge render scene.json -o frames.frames  (resumable PNG directory)
  orbitforge encode frames.frames -o final.mp4
  orbitforge render scene.json -o layer.png -pass cutout|mask|normal|depth
  orbitforge model scene.json -o character.glb [-static -at 1.2]
  orbitforge catalog
  orbitforge voice list
  orbitforge voice finish input.wav -preset studio -o out/dialogue.wav
  orbitforge voice preview films/voice.json -o out/voice.wav
  orbitforge doctor
  orbitforge studio [-no-open]   (local editor with voice generation)
  orbitforge paper [-no-open]   (Paper Studio: drawn 3D films, checks, sound, video to 4K, timeline)
  orbitforge editor -o cut.html [-movie reel.mp4 -film film.json [-layers]] [-reel]
  orbitforge editor -o portrait.html -portrait actor.glb -voice line.wav -reel
  orbitforge mcp    (local desktop connector over stdio)
  orbitforge assemble FRAMES -audio voice.wav -fps 24 -o new.mp4
  orbitforge film check|benchmark project.json
  orbitforge film preview project.json -o out/preview.mp4
  orbitforge film render project.json -approve REVISION -o out/master.mp4
  orbitforge film board|audio|model project.json -o PATH
  orbitforge gpu scene.json -o new.png [-at 1.2]

Rendering: -size 1280x720 -aa 2 -bounces 1 -workers 0 -ao=true
Use -aa 1 for previews, 2 for four samples per pixel, 3 for nine.
Output files are never replaced. Frame times are in seconds.
`

type movieSink interface {
	Write(*image.RGBA) error
	Close() error
}

var openMovie func(string, int, int, int) (movieSink, error)

func report(data any) error { return json.NewEncoder(os.Stdout).Encode(data) }
func main() {
	if e := run(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, "orbitforge:", e)
		os.Exit(1)
	}
}
func run(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(help)
		return nil
	}
	if args[0] == "paper" {
		return paperCLI(args[1:])
	}
	if args[0] == "studio" {
		return studioCLI(args[1:])
	}
	if args[0] == "assemble" {
		return assembleCLI(args[1:])
	}
	if args[0] == "mcp" && len(args) == 1 {
		return mcpCLI()
	}
	if args[0] == "editor" {
		return editorCLI(args[1:])
	}
	if args[0] == "film" {
		return filmCLI(args[1:])
	}
	if args[0] == "doctor" || args[0] == "gpu" {
		return gpuCLI(args)
	}
	if args[0] == "voice" {
		return voiceCLI(args[1:])
	}
	if args[0] == "encode" {
		return encodeSequence(args[1:])
	}
	if args[0] == "init" {
		if len(args) != 2 {
			return fmt.Errorf("usage: orbitforge init NEW-FOLDER")
		}
		return extractExamples(args[1])
	}
	if args[0] == "catalog" {
		return report(map[string]any{"version": version, "native_mp4": openMovie != nil, "cpu_threads": runtime.GOMAXPROCS(0),
			"shapes":         "group sphere box cone cylinder torus lathe tube obj robot stage planet person house sofa chair road car tree cup table lamp",
			"person_actions": "idle walk run wave point nod jump sit stand",
			"person_faces":   "neutral happy warm excited sad afraid angry focused surprised curious",
			"actions":        "idle wave point nod jump dance walk", "faces": "happy focused sleepy surprised sad talk",
			"example": map[string]any{"objects": []any{map[string]string{"shape": "robot", "action": "wave"}}}})
	}
	if len(args) < 2 {
		return fmt.Errorf("specify a scene.json, see orbitforge help")
	}
	command, path := args[0], args[1]
	if command != "check" && command != "render" && command != "model" {
		return fmt.Errorf("unknown command %q", command)
	}
	start := time.Now()
	s, err := readScene(path)
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	out := fs.String("o", "", "new output path")
	size := fs.String("size", "", "WIDTHxHEIGHT")
	opts := Options{Width: s.Width, Height: s.Height}
	fs.IntVar(&opts.AA, "aa", 1, "samples along each pixel axis")
	fs.IntVar(&opts.Bounces, "bounces", 1, "number of reflection bounces")
	fs.IntVar(&opts.Workers, "workers", 0, "parallel rows, 0 uses available logical CPUs")
	fs.BoolVar(&opts.AO, "ao", true, "contact shading")
	fs.StringVar(&opts.Pass, "pass", "beauty", "beauty, cutout, mask, depth or normal")
	sec := fs.Float64("at", 0, "still time")
	from := fs.Float64("from", 0, "video start")
	to := fs.Float64("to", s.Seconds, "exclusive video end")
	fps := fs.Int("fps", s.FPS, "frames per second")
	sheet := fs.Int("sheet", 1, "number of storyboard panels")
	static := fs.Bool("static", false, "export a posed model without animation")
	if err := fs.Parse(args[2:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %q", fs.Args())
	}
	if *size != "" {
		a, b, ok := strings.Cut(*size, "x")
		var e1, e2 error
		opts.Width, e1 = strconv.Atoi(a)
		opts.Height, e2 = strconv.Atoi(b)
		if !ok || e1 != nil || e2 != nil {
			return fmt.Errorf("expected -size WIDTHxHEIGHT")
		}
	}
	if err := opts.validate(); err != nil {
		return err
	}
	if *fps < 1 || *fps > 240 || !(*sec >= 0 && *sec <= s.Seconds) || !(*from >= 0 && *to <= s.Seconds && *from < *to) || *sheet < 1 || *sheet > 64 {
		return fmt.Errorf("invalid fps, time span, still time or sheet count")
	}
	if _, err := s.lens(*sec, opts); err != nil {
		return err
	}
	if command == "check" {
		instances := s.world(*sec).items
		tri := 0
		meshes := map[*Mesh]bool{}
		for _, i := range instances {
			tri += len(i.mesh.Faces)
			meshes[i.mesh] = true
		}
		return report(map[string]any{"ok": true, "objects": len(instances), "unique_meshes": len(meshes), "triangles": tri, "seconds": s.Seconds, "fps": *fps, "size": []int{opts.Width, opts.Height}})
	}
	ext := strings.ToLower(filepath.Ext(*out))
	frames := max(1, int(math.Ceil((*to-*from)*float64(*fps)-1e-8)))
	if *out == "" {
		return fmt.Errorf("specify a new path with -o")
	}
	if command == "model" && ext != ".glb" || command == "render" && ext != ".png" && ext != ".mp4" && ext != ".frames" {
		return fmt.Errorf("use render for .png, .mp4 or .frames, and model for .glb")
	}
	allowed := map[string]string{".png": "o size aa bounces workers ao at sheet from to pass", ".mp4": "o size aa bounces workers ao from to fps", ".frames": "o size aa bounces workers ao from to fps pass", ".glb": "o static at fps"}
	fs.Visit(func(f *flag.Flag) {
		if !strings.Contains(" "+allowed[ext]+" ", " "+f.Name+" ") {
			err = fmt.Errorf("-%s is not used for %s", f.Name, ext)
		}
	})
	if err != nil {
		return err
	}
	if ext == ".glb" && *sec != 0 && !*static {
		return fmt.Errorf("use -static with -at for a single pose")
	}
	if ext == ".png" && *sheet == 1 && (*from != 0 || *to != s.Seconds) {
		return fmt.Errorf("use -at for one still, or -sheet with -from and -to")
	}
	if ext == ".png" && *sheet > 1 && *sec != 0 {
		return fmt.Errorf("use -from and -to for a sheet")
	}
	if ext == ".frames" {
		if err := sequence(path, s, opts, *out, *from, *fps, frames); err != nil {
			return err
		}
	} else {
		err = publish(*out, func(tmp string) error {
			switch ext {
			case ".png":
				frames = *sheet
				if *sheet == 1 {
					img, e := s.render(*sec, opts)
					if e != nil {
						return e
					}
					return savePNG(tmp, img)
				}
				cols := int(math.Ceil(math.Sqrt(float64(*sheet))))
				rows := (*sheet + cols - 1) / cols
				if int64(cols*opts.Width)*int64(rows*opts.Height) > 135000000 {
					return fmt.Errorf("choose a smaller storyboard panel size")
				}
				all := image.NewRGBA(image.Rect(0, 0, cols*opts.Width, rows*opts.Height))
				for i := 0; i < *sheet; i++ {
					at := mix(*from, *to, (float64(i)+.5)/float64(*sheet))
					img, e := s.render(at, opts)
					if e != nil {
						return e
					}
					pt := image.Pt((i%cols)*opts.Width, (i/cols)*opts.Height)
					draw.Draw(all, img.Bounds().Add(pt), img, image.Point{}, draw.Src)
				}
				return savePNG(tmp, all)
			case ".glb":
				frames = 1
				if !*static {
					frames = int(math.Ceil(s.Seconds*float64(*fps))) + 1
				}
				return withFile(tmp, func(w io.Writer) error { return writeGLB(w, s, *static, *sec, *fps) })
			case ".mp4":
				return movie(tmp, opts.Width, opts.Height, *fps, frames, func(i int) (*image.RGBA, error) {
					return s.render(*from+float64(i)/float64(*fps), opts)
				})
			}
			return fmt.Errorf("invalid format")
		})
		if err != nil {
			return err
		}
	}
	return report(map[string]any{"ok": true, "output": *out, "frames": frames, "elapsed_ms": time.Since(start).Milliseconds()})
}
func savePNG(path string, img image.Image) error {
	return withFile(path, func(w io.Writer) error { return png.Encode(w, img) })
}
func withFile(path string, body func(io.Writer) error) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if e != nil {
		return e
	}
	return errors.Join(body(f), f.Close())
}

// Publish a finished file exclusively. The staging directory is private and
// inside the destination filesystem, so the final hard link cannot replace a file.
func publish(out string, write func(string) error) error {
	if _, e := os.Lstat(out); e == nil {
		return fmt.Errorf("%s exists, choose a new filename", out)
	} else if !os.IsNotExist(e) {
		return e
	}
	parent := filepath.Dir(out)
	if e := os.MkdirAll(parent, 0755); e != nil {
		return e
	}
	temp, e := os.MkdirTemp(parent, ".orbit-")
	if e != nil {
		return e
	}
	path := filepath.Join(temp, "render"+filepath.Ext(out))
	defer os.Remove(temp)
	defer os.Remove(path)
	if e := write(path); e != nil {
		return e
	}
	info, e := os.Stat(path)
	if e != nil {
		return e
	}
	if info.Size() == 0 {
		return fmt.Errorf("empty render")
	}
	if err := os.Link(path, out); err == nil {
		return nil
	} else if os.IsExist(err) {
		return err
	}
	// Some removable volumes do not support hard links.
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	dst, e := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return e
	}
	_, copyErr := io.Copy(dst, f)
	e = errors.Join(copyErr, dst.Close())
	if e != nil {
		_ = os.Remove(out)
	}
	return e
}
