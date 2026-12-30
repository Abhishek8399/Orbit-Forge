package main

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
)

//go:embed studio/raster.py
var rasterWorker string

func gpuCLI(args []string) error {
	if args[0] == "doctor" {
		status := object{"version": version, "os": runtime.GOOS, "architecture": runtime.GOARCH, "threads": runtime.GOMAXPROCS(0), "mp4_support": openSoundMovie != nil, "pack": packDir()}
		g, e := startGPU(128, 128)
		if e != nil {
			status["gpu_error"] = e.Error()
		} else {
			status["gpu"] = g.Renderer
			status["opengl"] = g.Version
			if e = g.close(); e != nil {
				status["gpu_error"] = e.Error()
			}
		}
		return report(status)
	}
	if len(args) < 2 {
		return fmt.Errorf("use gpu scene.json -o new.png")
	}
	fs := flag.NewFlagSet("gpu", flag.ContinueOnError)
	out := fs.String("o", "", "PNG")
	t := fs.Float64("at", 0, "seconds")
	if err := fs.Parse(args[2:]); err != nil {
		return err
	}
	s, e := readScene(args[1])
	if e != nil {
		return e
	}
	if err := (Options{Width: s.Width, Height: s.Height, AA: 1}).validate(); err != nil {
		return err
	}
	if filepath.Ext(*out) != ".png" || *t < 0 || *t > s.Seconds || fs.NArg() != 0 {
		return fmt.Errorf("use -o new.png and a time within the scene")
	}
	g, e := startGPU(s.Width, s.Height)
	if e != nil {
		return e
	}
	img, e := g.render(s, *t)
	end := g.close()
	if e != nil {
		return e
	}
	if end != nil {
		return end
	}
	if e = publish(*out, func(f string) error { return savePNG(f, img) }); e != nil {
		return e
	}
	return report(object{"renderer": g.Renderer, "image": *out})
}

type gpuSession struct {
	cmd           *exec.Cmd
	input         io.WriteCloser
	output        *bufio.Reader
	log           bytes.Buffer
	meshes        map[*Mesh]int
	width, height int
	Renderer      string
	Version       int
}

func startGPU(w, h int) (*gpuSession, error) {
	cmd, e := worker(rasterWorker)
	if e != nil {
		return nil, e
	}
	g := &gpuSession{cmd: cmd, width: w, height: h, meshes: make(map[*Mesh]int)}
	cmd.Stderr = &g.log
	if g.input, e = cmd.StdinPipe(); e != nil {
		return nil, e
	}
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		return nil, e
	}
	g.output = bufio.NewReader(pipe)
	if e = cmd.Start(); e != nil {
		return nil, e
	}
	line, e := g.output.ReadBytes('\n')
	if e == nil {
		e = json.Unmarshal(line, g)
	}
	if e == nil {
		_, e = fmt.Fprintln(g.input, w, h)
	}
	if e != nil {
		g.close()
		return nil, fmt.Errorf("OpenGL startup: %w %s", e, g.log.String())
	}
	return g, nil
}
func (g *gpuSession) close() error {
	if g.cmd == nil {
		return nil
	}
	_ = g.input.Close()
	_, _ = io.Copy(io.Discard, g.output)
	err := g.cmd.Wait()
	g.cmd = nil
	if err != nil {
		return fmt.Errorf("OpenGL worker: %w %s", err, g.log.String())
	}
	return nil
}
func (g *gpuSession) clear() error {
	clear(g.meshes)
	_, e := io.WriteString(g.input, "clear\n")
	return e
}
func (g *gpuSession) render(s *Studio, t float64) (*image.RGBA, error) {
	c, e := s.lens(t, Options{Width: g.width, Height: g.height})
	if e != nil {
		return nil, e
	}
	batches := map[int][]float32{}
	posed := s.deformed(t, false)
	var updates []int
	var vertices []float32
	var assets []any
	var visit func(*node, Transform)
	visit = func(n *node, parent Transform) {
		x := parent.compose(n.sample(t).matrix())
		if m := n.mesh; m != nil {
			id, ok := g.meshes[m]
			if !ok {
				id = len(g.meshes)
				g.meshes[m] = id
				data := make([]float32, 0, 6*len(m.Vert))
				for _, v := range m.Vert {
					data = v32(v32(data, v.P), v.N)
				}
				assets = append(assets, []any{id, data, m.Faces})
			}
			if current := posed[m]; current != nil && len(batches[id]) == 0 {
				updates = append(updates, id)
				for _, v := range current.Vert {
					vertices = v32(v32(vertices, v.P), v.N)
				}
			}
			b := batches[id]
			for _, v := range []V{x.X, x.Y, x.Z} {
				b = append(v32(b, v), 0)
			}
			b = append(v32(b, x.P), 1)
			var actor float32
			if posed[m] != nil {
				actor = 1
				if n.softToon {
					actor = 2
				}
			}
			b = append(v32(b, n.mat.Base), 1, float32(n.mat.Rough), float32(n.mat.Metal), float32(n.mat.Glow), actor)
			batches[id] = b
		}
		for _, k := range n.kids {
			visit(k, x)
		}
	}
	visit(s.root, identity)
	vectors := [][3]float64{c.pos.arr(), c.forward.arr(), c.right.arr(), c.up.arr(), s.sun.arr(), s.sunColor.arr(), s.top.arr(), s.bottom.arr()}
	packet := object{"practicals": s.practicals, "updates": updates, "new": assets, "batches": batches, "vectors": vectors, "settings": []float64{c.spread, c.focus, s.Sky.Haze, c.aperture}}
	img := image.NewRGBA(image.Rect(0, 0, g.width, g.height))
	e = json.NewEncoder(g.input).Encode(packet)
	if e == nil && len(vertices) > 0 {
		e = binary.Write(g.input, binary.LittleEndian, vertices)
	}
	if e == nil {
		_, e = io.ReadFull(g.output, img.Pix)
	}
	if e != nil {
		if end := g.close(); end != nil {
			return nil, end
		}
		return nil, e
	}
	return img, nil
}
