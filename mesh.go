package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type vertex struct{ P, N V }
type Face [3]int
type Mesh struct {
	Vert   []vertex
	Faces  []Face
	Sphere bool
	Tree   tree
	Box    bounds
}

func (m *Mesh) add(a, b, c int) {
	v, w, u := m.Vert[a], m.Vert[b], m.Vert[c]
	n := w.P.sub(v.P).cross(u.P.sub(v.P))
	if n.dot(n) < 1e-24 {
		return
	}
	if n.dot(v.N.add(w.N).add(u.N)) < 0 {
		b, c = c, b
	}
	m.Faces = append(m.Faces, Face{a, b, c})
}
func (m *Mesh) grid(cols, rows int, point func(i, j int) vertex) {
	for j := 0; j <= rows; j++ {
		for i := 0; i <= cols; i++ {
			n := len(m.Vert)
			m.Vert = append(m.Vert, point(i, j))
			if j > 0 && i > 0 {
				m.add(n-cols-2, n-cols-1, n)
				m.add(n-cols-2, n, n-1)
			}
		}
	}
}
func (m *Mesh) finish() {
	m.Box = empty()
	for _, p := range m.Vert {
		m.Box.grow(p.P)
	}
	if m.Sphere {
		m.Box = bounds{scalar(-.5), scalar(.5)}
		return
	}
	boxes := make([]bounds, len(m.Faces))
	for i, face := range m.Faces {
		b := empty()
		for _, j := range face {
			b.grow(m.Vert[j].P)
		}
		boxes[i] = b
	}
	m.Tree = accelerate(boxes, 5)
}
func ball(n int) *Mesh {
	m := &Mesh{Sphere: true}
	m.grid(n, n/2, func(i, j int) vertex {
		s, c := math.Sincos(tau * float64(i) / float64(n))
		y, r := math.Sincos(math.Pi * (float64(j)/float64(n/2) - .5))
		a := V{c * r, y, s * r}
		return vertex{a.mul(.5), a}
	})
	return m
}

// A face grid is projected around an inner cube. Shared boundary normals
// keep the highlights continuous through each fillet.
func block(bevel float64) *Mesh {
	m := &Mesh{}
	h := .5 - bevel
	steps := []float64{-.5, .5}
	if bevel > 0 {
		steps = nil
		for i := 0; i <= 5; i++ {
			steps = append(steps, -.5+bevel*float64(i)/5)
		}
		for i := 0; i <= 5; i++ {
			steps = append(steps, h+bevel*float64(i)/5)
		}
	}
	for a := 0; a < 3; a++ {
		for _, sign := range []float64{-1, 1} {
			m.grid(len(steps)-1, len(steps)-1, func(i, j int) vertex {
				var t [3]float64
				t[a] = sign * .5
				t[(a+1)%3] = steps[i]
				t[(a+2)%3] = steps[j]
				p := V{t[0], t[1], t[2]}
				if bevel == 0 {
					var n [3]float64
					n[a] = sign
					return vertex{p, V{n[0], n[1], n[2]}}
				}
				q := V{clamp(p.X, -h, h), clamp(p.Y, -h, h), clamp(p.Z, -h, h)}
				n := p.sub(q).unit()
				return vertex{q.add(n.mul(bevel)), n}
			})
		}
	}
	return m
}

type profile [][2]float64

func (p *profile) UnmarshalJSON(data []byte) error {
	var pairs [][]*float64
	if e := json.Unmarshal(data, &pairs); e != nil {
		return e
	}
	for i, v := range pairs {
		if len(v) != 2 || v[0] == nil || v[1] == nil {
			return fmt.Errorf("profile point %d requires [radius,y]", i)
		}
		*p = append(*p, [2]float64{*v[0], *v[1]})
	}
	return nil
}
func lathe(points profile, n int) *Mesh {
	m := &Mesh{}
	tangentNormal := func(i int) V {
		a, b := points[i], points[i+1]
		return V{b[1] - a[1], a[0] - b[0], 0}.unit()
	}
	for k := 1; k < len(points); k++ {
		dir := tangentNormal(k - 1)
		m.grid(n, 1, func(i, j int) vertex {
			s, c := math.Sincos(tau * float64(i) / float64(n))
			p := points[k-1+j]
			// Blend adjacent slopes on turned surfaces. Preserve creases sharper than 32 degrees.
			normal := dir
			other := k - 2 + 2*j
			if other >= 0 && other < len(points)-1 {
				near := tangentNormal(other)
				if dir.dot(near) > math.Cos(32*rad) {
					normal = dir.add(near).unit()
				}
			}
			return vertex{V{p[0] * c, p[1], p[0] * s}, V{normal.X * c, normal.Y, normal.X * s}}
		})
	}
	return m
}
func ring(radius float64, n int) *Mesh {
	m := &Mesh{}
	steps := max(12, n/3)
	m.grid(n, steps, func(i, j int) vertex {
		s, c := math.Sincos(tau * float64(i) / float64(n))
		y, r := math.Sincos(tau * float64(j) / float64(steps))
		normal := V{c * r, y, s * r}
		return vertex{V{c * .5, 0, s * .5}.add(normal.mul(radius)), normal}
	})
	return m
}
func tube(path []V, radius float64, n int) *Mesh {
	m := &Mesh{}
	var side V
	m.grid(n, len(path)-1, func(i, j int) vertex {
		axis := path[min(len(path)-1, j+1)].sub(path[max(0, j-1)]).unit()
		if i == 0 {
			side = side.sub(axis.mul(side.dot(axis))).unit()
			if side == (V{}) {
				side = axis.cross(up).unit()
				if side == (V{}) {
					side = V{1, 0, 0}
				}
			}
		}
		s, c := math.Sincos(tau * float64(i) / float64(n))
		normal := side.mul(c).add(axis.cross(side).mul(s))
		return vertex{path[j].add(normal.mul(radius)), normal}
	})
	return m
}

// OBJ files are geometry only. Never follow external material or texture paths.
func loadOBJ(dir, name string) (*Mesh, error) {
	if filepath.Base(name) != name || strings.ContainsAny(name, "/\\:") || !strings.EqualFold(filepath.Ext(name), ".obj") {
		return nil, fmt.Errorf("use a sibling .obj filename")
	}
	path := filepath.Join(dir, name)
	info, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !info.Mode().IsRegular() || info.Size() > 64<<20 {
		return nil, fmt.Errorf("expected a regular OBJ file of at most 64 MiB")
	}
	file, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer file.Close()
	var points, normals []V
	m := &Mesh{}
	s := bufio.NewScanner(file)
	s.Buffer(make([]byte, 4096), 1<<20)
	index := func(t string, size int) (int, error) {
		i, err := strconv.Atoi(t)
		if i < 0 {
			i += size + 1
		}
		if err != nil || i < 1 || i > size {
			return 0, fmt.Errorf("OBJ index out of range")
		}
		return i - 1, nil
	}
	for line := 1; s.Scan(); line++ {
		fields := strings.Fields(strings.SplitN(s.Text(), "#", 2)[0])
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "v", "vn":
			if len(fields) < 4 {
				return nil, fmt.Errorf("OBJ line %d needs XYZ", line)
			}
			v := [3]float64{}
			for i, t := range fields[1:4] {
				x, err := strconv.ParseFloat(t, 64)
				if err != nil || math.IsNaN(x) || math.Abs(x) > 1e6 {
					return nil, fmt.Errorf("bad OBJ coordinate at line %d", line)
				}
				v[i] = x
			}
			if fields[0] == "v" {
				points = append(points, V{v[0], v[1], v[2]})
			} else {
				normals = append(normals, V{v[0], v[1], v[2]}.unit())
			}
		case "f":
			if len(fields) < 4 {
				return nil, fmt.Errorf("OBJ face at line %d needs three vertices", line)
			}
			var fan []vertex
			for _, token := range fields[1:] {
				f := strings.Split(token, "/")
				k, err := index(f[0], len(points))
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", line, err)
				}
				v := vertex{P: points[k]}
				if len(f) == 3 && f[2] != "" {
					j, err := index(f[2], len(normals))
					if err != nil {
						return nil, fmt.Errorf("line %d: %w", line, err)
					}
					v.N = normals[j]
				}
				fan = append(fan, v)
			}
			for i := 2; i < len(fan); i++ {
				a, b, c := fan[0], fan[i-1], fan[i]
				normal := b.P.sub(a.P).cross(c.P.sub(a.P)).unit()
				k := len(m.Vert)
				for _, v := range []vertex{a, b, c} {
					if v.N == (V{}) {
						v.N = normal
					}
					m.Vert = append(m.Vert, v)
				}
				m.add(k, k+1, k+2)
				if len(m.Vert) > 3000000 {
					return nil, fmt.Errorf("split meshes larger than 1M triangles")
				}
			}
		}
	}
	if e := s.Err(); e != nil {
		return nil, e
	}
	if len(m.Faces) == 0 {
		return nil, fmt.Errorf("OBJ contains no non-degenerate faces")
	}
	return m, nil
}
