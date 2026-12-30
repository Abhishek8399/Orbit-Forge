package main

import (
	"math"
	"sort"
)

// Per-mesh trees are built once. A much smaller tree over the world-space
// instances is rebuilt at each sample time, even for articulated assemblies.
type branch struct {
	box                           bounds
	left, right, start, end, axis int
}
type tree struct {
	nodes []branch
	ids   []int
}

func accelerate(boxes []bounds, leaf int) tree {
	var t tree
	for i := range boxes {
		t.ids = append(t.ids, i)
	}
	var build func(int, int) int
	build = func(lo, hi int) int {
		b, centers := empty(), empty()
		for _, i := range t.ids[lo:hi] {
			a := boxes[i]
			b.grow(a.lo)
			b.grow(a.hi)
			centers.grow(a.lo.add(a.hi))
		}
		n := len(t.nodes)
		node := branch{box: b, start: lo, end: hi}
		t.nodes = append(t.nodes, node)
		if hi-lo > leaf {
			d := centers.hi.sub(centers.lo)
			a := 0
			if d.Y > d.X {
				a = 1
			}
			if d.Z > d.at(a) {
				a = 2
			}
			ids := t.ids[lo:hi]
			sort.Slice(ids, func(i, j int) bool {
				x, y := boxes[ids[i]], boxes[ids[j]]
				return x.lo.at(a)+x.hi.at(a) < y.lo.at(a)+y.hi.at(a)
			})
			mid := (lo + hi) / 2
			node.axis = a
			node.left = build(lo, mid)
			node.right = build(mid, hi)
			t.nodes[n] = node
		}
		return n
	}
	if len(boxes) > 0 {
		build(0, len(boxes))
	}
	return t
}

type contact struct {
	distance float64
	index    int
	normal   V
}
type Instance struct {
	mesh *Mesh
	inv  Transform
	mat  Material
	box  bounds
}
type World struct {
	items []Instance
	tree  tree
}

func (m *Mesh) intersect(r ray, limit float64, shadow bool) (float64, V, bool) {
	const eps = 1e-5
	if m.Sphere {
		a, b, c := r.d.dot(r.d), r.p.dot(r.d), r.p.dot(r.p)-.25
		disc := b*b - a*c
		if disc < 0 {
			return limit, V{}, false
		}
		v := math.Sqrt(disc)
		t := (-b - v) / a
		if t < eps {
			t = (-b + v) / a
		}
		if t < eps || t >= limit {
			return limit, V{}, false
		}
		return t, r.p.add(r.d.mul(t)), true
	}
	var stack [64]int
	count := 1
	hit := false
	var normal V
	for count > 0 {
		count--
		b := &m.Tree.nodes[stack[count]]
		if !r.hits(b.box, limit) {
			continue
		}
		if b.left != 0 {
			l, h := b.left, b.right
			if r.d.at(b.axis) < 0 {
				l, h = h, l
			}
			stack[count], stack[count+1] = h, l
			count += 2
			continue
		}
		for _, fi := range m.Tree.ids[b.start:b.end] {
			f := m.Faces[fi]
			a, c, d := &m.Vert[f[0]], &m.Vert[f[1]], &m.Vert[f[2]]
			e1, e2 := c.P.sub(a.P), d.P.sub(a.P)
			p := r.d.cross(e2)
			det := e1.dot(p)
			if math.Abs(det) < 1e-14 {
				continue
			}
			s := r.p.sub(a.P)
			u := s.dot(p) / det
			if u < 0 || u > 1 {
				continue
			}
			q := s.cross(e1)
			v := r.d.dot(q) / det
			if v < 0 || u+v > 1 {
				continue
			}
			t := e2.dot(q) / det
			if t < eps || t >= limit {
				continue
			}
			if shadow {
				return t, V{}, true
			}
			limit, hit = t, true
			normal = a.N.mul(1 - u - v).add(c.N.mul(u)).add(d.N.mul(v))
		}
	}
	return limit, normal, hit
}
func (w *World) trace(r ray, limit float64, shadow bool) contact {
	result := contact{limit, -1, V{}}
	if len(w.tree.nodes) == 0 {
		return result
	}
	var stack [64]int
	count := 1
	for count > 0 {
		count--
		b := &w.tree.nodes[stack[count]]
		if !r.hits(b.box, result.distance) {
			continue
		}
		if b.left != 0 {
			l, h := b.left, b.right
			if r.d.at(b.axis) < 0 {
				l, h = h, l
			}
			stack[count], stack[count+1] = h, l
			count += 2
			continue
		}
		for _, id := range w.tree.ids[b.start:b.end] {
			a := &w.items[id]
			if !r.hits(a.box, result.distance) {
				continue
			}
			local := shoot(a.inv.point(r.p), a.inv.dir(r.d))
			// Do not normalize the transformed direction. Distances must stay
			// comparable across nonuniformly scaled meshes.
			t, n, ok := a.mesh.intersect(local, result.distance, shadow)
			if !ok {
				continue
			}
			result.distance = t
			result.index = id
			if shadow {
				return result
			}
			n = a.inv.transpose(n).unit()
			if n.dot(r.d) > 0 {
				n = n.mul(-1)
			}
			result.normal = n
		}
	}
	return result
}
