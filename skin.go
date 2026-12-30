package main

import (
	"fmt"
	"math"
	"sort"
)

type MorphKey struct{ T, Value float64 }
type VisemeKey struct {
	T     float64
	Shape string
}
type skinInfluence struct {
	joint  [4]int
	weight [4]float64
}
type skinDelta struct {
	i    int
	p, n V
}
type skinPart struct {
	rest    *Mesh
	weights []skinInfluence
	morphs  [][]skinDelta
	recalc  bool
}
type skinBone struct {
	local  Transform
	parent int
	keys   []Key
}
type skinRig struct {
	id            string
	head          int
	bones         []skinBone
	order, joints []int
	inverseBind   []Transform
	parts         []skinPart
	names         []string
	defaults      []float64
	tracks        [][]MorphKey
	speech        []take
	visemes       []VisemeKey
}
type skinReport struct {
	File                                                     string
	Joints, Vertices, BlendedVertices, Triangles, Primitives int
	Targets                                                  []string
}

// Build parents first, even when the file stores the nodes out of order.
func (d *skinDocument) skeleton(o Object, seconds float64) (*skinRig, error) {
	sk := d.Skins[0]
	n := len(d.Nodes)
	if len(sk.Joints) < 1 || len(sk.Joints) > 512 {
		return nil, fmt.Errorf("a character needs 1..512 joints")
	}
	r := &skinRig{id: o.ID, head: -1, bones: make([]skinBone, n), joints: sk.Joints, inverseBind: make([]Transform, len(sk.Joints)), speech: o.speech, visemes: o.Visemes}
	names := map[string]int{}
	mesh := -1
	for i := range r.bones {
		r.bones[i].parent = -1
	}
	for i, node := range d.Nodes {
		if node.Mesh != nil || node.Skin != nil {
			if mesh != -1 || node.Mesh == nil || node.Skin == nil || *node.Mesh != 0 || *node.Skin != 0 {
				return nil, fmt.Errorf("expected one skinned mesh node")
			}
			mesh = i
		}
		b := &r.bones[i]
		x, err := d.nodeTransform(i)
		if err != nil {
			return nil, fmt.Errorf("node %d: %w", i, err)
		}
		b.local = x
		if node.Name != "" {
			names[node.Name]++
		}
		for _, j := range node.Children {
			if j < 0 || j >= n || r.bones[j].parent != -1 {
				return nil, fmt.Errorf("bad child or duplicate parent for node %d", j)
			}
			r.bones[j].parent = i
		}
		if keys, ok := o.Joints[node.Name]; ok {
			b.keys = keys
		}
	}
	if mesh < 0 {
		return nil, fmt.Errorf("missing skinned mesh node")
	}
	for name, keys := range o.Joints {
		if name == "" || names[name] != 1 || len(keys) == 0 || len(keys) > 20000 || keys[len(keys)-1].T > seconds || validKeys(keys, false) != nil {
			return nil, fmt.Errorf("unknown, ambiguous or invalid joint track %q", name)
		}
	}
	for i, b := range r.bones {
		if b.parent < 0 {
			r.order = append(r.order, i)
		}
	}
	for k := 0; k < len(r.order); k++ {
		r.order = append(r.order, d.Nodes[r.order[k]].Children...)
	}
	if len(r.order) != n {
		return nil, fmt.Errorf("cyclic skeleton")
	}
	var bind skinView
	if sk.InverseBindMatrices != nil {
		var err error
		bind, err = d.view(*sk.InverseBindMatrices, "MAT4", len(sk.Joints), 5126)
		if err != nil {
			return nil, err
		}
	}
	seen := map[int]bool{}
	for i, j := range sk.Joints {
		if j < 0 || j >= n || seen[j] || j == mesh {
			return nil, fmt.Errorf("invalid or repeated joint %d", j)
		}
		seen[j] = true
		if d.Nodes[j].Name == "head" {
			r.head = i
		}
		if sk.Skeleton != nil {
			parent := j
			for parent != -1 && parent != *sk.Skeleton {
				parent = r.bones[parent].parent
			}
			if parent == -1 {
				return nil, fmt.Errorf("joint %d outside skeleton", j)
			}
		}
		r.inverseBind[i] = identity
		if sk.InverseBindMatrices != nil {
			var m [16]float64
			for k := range m {
				m[k] = bind.value(i, k)
			}
			t, err := skinMatrix(m[:])
			if err != nil {
				return nil, fmt.Errorf("inverse bind %d: %w", i, err)
			}
			r.inverseBind[i] = t
		}
	}
	for name := range o.Joints {
		used := false
		for _, j := range sk.Joints {
			for k := j; k >= 0; k = r.bones[k].parent {
				if d.Nodes[k].Name == name {
					used = true
					break
				}
			}
			if used {
				break
			}
		}
		if !used {
			return nil, fmt.Errorf("track %q is outside skeleton", name)
		}
	}
	m := d.Meshes[0]
	if len(m.Primitives) == 0 || len(m.Primitives) > 256 {
		return nil, fmt.Errorf("need 1..256 character primitives")
	}
	count := len(m.Primitives[0].Targets)
	if count > 128 {
		return nil, fmt.Errorf("too many morphs")
	}
	r.names = m.Extras.TargetNames
	if len(r.names) == 0 {
		for i := 0; i < count; i++ {
			r.names = append(r.names, fmt.Sprintf("target%d", i))
		}
	}
	if count != len(r.names) {
		return nil, fmt.Errorf("morph target name count mismatch")
	}
	r.defaults = m.Weights
	if d.Nodes[mesh].Weights != nil {
		r.defaults = d.Nodes[mesh].Weights
	}
	if r.defaults == nil {
		r.defaults = make([]float64, count)
	}
	if len(r.defaults) != count {
		return nil, fmt.Errorf("invalid morph weight count")
	}
	known := map[string]bool{}
	for i, name := range r.names {
		if name == "" || known[name] || math.Abs(r.defaults[i]) > 1 {
			return nil, fmt.Errorf("invalid morph %q or weight", name)
		}
		known[name] = true
		r.tracks = append(r.tracks, o.Morphs[name])
	}
	for name, keys := range o.Morphs {
		if !known[name] || len(keys) == 0 || len(keys) > 20000 {
			return nil, fmt.Errorf("invalid morph track %q", name)
		}
		last := -1.
		for _, k := range keys {
			if k.T < 0 || k.T > seconds || k.T <= last || k.Value < 0 || k.Value > 1 {
				return nil, fmt.Errorf("invalid time or weight on %q", name)
			}
			last = k.T
		}
	}
	last := -1.
	for _, key := range r.visemes {
		if key.T < 0 || key.T > seconds || key.T <= last || key.Shape != "" && (!known[key.Shape] || o.Morphs[key.Shape] != nil) {
			return nil, fmt.Errorf("invalid or conflicting viseme %q at %.3f", key.Shape, key.T)
		}
		last = key.T
	}
	return r, nil
}

func (d *skinDocument) primitive(index int, r *skinRig, stats *skinReport) (skinPart, error) {
	a := d.Meshes[0].Primitives[index]
	p := skinPart{}
	if a.Mode != nil && *a.Mode != 4 || a.Indices == nil || len(a.Targets) != len(r.names) {
		return p, fmt.Errorf("expected indexed triangles with matching morphs")
	}
	for _, key := range []string{"POSITION", "NORMAL", "JOINTS_0", "WEIGHTS_0"} {
		if _, ok := a.Attributes[key]; !ok {
			return p, fmt.Errorf("missing %s", key)
		}
	}
	if _, ok := a.Attributes["JOINTS_1"]; ok {
		return p, fmt.Errorf("more than four influences per vertex")
	}
	pos, err := d.view(a.Attributes["POSITION"], "VEC3", 0, 5126)
	if err != nil {
		return p, err
	}
	n := pos.count
	normal, err := d.view(a.Attributes["NORMAL"], "VEC3", n, 5126)
	if err != nil {
		return p, err
	}
	joints, err := d.view(a.Attributes["JOINTS_0"], "VEC4", n, 5121, 5123)
	if err != nil || joints.normalized {
		return p, fmt.Errorf("invalid JOINTS_0 accessor")
	}
	weights, err := d.view(a.Attributes["WEIGHTS_0"], "VEC4", n, 5126, 5121, 5123)
	if err != nil || weights.component != 5126 && !weights.normalized {
		return p, fmt.Errorf("invalid WEIGHTS_0 accessor")
	}
	ix, err := d.view(*a.Indices, "SCALAR", 0, 5121, 5123, 5125)
	if err != nil || ix.count%3 != 0 || ix.normalized {
		return p, fmt.Errorf("invalid triangle indices")
	}
	stats.Vertices += n
	stats.Triangles += ix.count / 3
	if stats.Vertices > 500000 || stats.Triangles > 1000000 || stats.Vertices*len(r.names) > 12000000 {
		return p, fmt.Errorf("character exceeds geometry budget")
	}
	p.rest = &Mesh{Vert: make([]vertex, n), Faces: make([]Face, ix.count/3)}
	p.weights = make([]skinInfluence, n)
	for i := 0; i < n; i++ {
		v := vertex{pos.vec(i), normal.vec(i)}
		if !finiteVec(v.P) || !finiteVec(v.N) || v.N.length() < 1e-6 {
			return p, fmt.Errorf("invalid vertex %d", i)
		}
		p.rest.Vert[i] = v
		w := &p.weights[i]
		sum := 0.
		active := 0
		for j := 0; j < 4; j++ {
			b, f := int(joints.value(i, j)), weights.value(i, j)
			if b < 0 || b >= len(r.joints) || !(f >= 0 && f <= 1) {
				return p, fmt.Errorf("invalid joint or weight at vertex %d", i)
			}
			w.joint[j], w.weight[j] = b, f
			sum += f
			if f > 0 {
				active++
			}
		}
		if math.Abs(sum-1) > .012 {
			return p, fmt.Errorf("weights at vertex %d sum to %g", i, sum)
		}
		if active > 1 {
			stats.BlendedVertices++
		}
		for j := range w.weight {
			w.weight[j] /= sum
		}
	}
	for i := 0; i < ix.count; i++ {
		j := int(ix.value(i, 0))
		if j < 0 || j >= n {
			return p, fmt.Errorf("triangle index %d out of range", j)
		}
		p.rest.Faces[i/3][i%3] = j
	}
	for _, target := range a.Targets {
		var dv, dn skinView
		if id, ok := target["POSITION"]; ok {
			if dv, err = d.view(id, "VEC3", n, 5126); err != nil {
				return p, err
			}
		}
		if id, ok := target["NORMAL"]; ok {
			if dn, err = d.view(id, "VEC3", n, 5126); err != nil {
				return p, err
			}
		} else if dv.data != nil {
			p.recalc = true
		}
		var changes []skinDelta
		if dv.data != nil || dn.data != nil {
			for i := 0; i < n; i++ {
				dp, norm := dv.vec(i), dn.vec(i)
				if !finiteVec(dp) || !finiteVec(norm) {
					return p, fmt.Errorf("invalid target delta")
				}
				if dp != (V{}) || norm != (V{}) {
					changes = append(changes, skinDelta{i, dp, norm})
				}
			}
		}
		p.morphs = append(p.morphs, changes)
	}
	return p, nil
}

func (s *Studio) character(n *node, o Object) error {
	if o.Action != "" && o.Action != "idle" || o.Face != "" || len(o.Cues) > 0 || o.Seat != "" || o.Travel != 0 || o.Look != nil || o.Hold != "" || o.Until != 0 {
		return fmt.Errorf("drive imported characters with joints, morphs and visemes")
	}
	d, err := readCharacter(s.dir, o.File)
	if err != nil {
		return err
	}
	r, err := d.skeleton(o, s.Seconds)
	if err != nil {
		return err
	}
	stats := skinReport{File: o.File, Joints: len(r.joints), Targets: r.names, Primitives: len(d.Meshes[0].Primitives)}
	for i, a := range d.Meshes[0].Primitives {
		part, err := d.primitive(i, r, &stats)
		if err != nil {
			return fmt.Errorf("primitive %d: %w", i, err)
		}
		child := n.child(fmt.Sprintf("%s part %d", o.ID, i), V{})
		child.mesh = part.rest
		child.softToon = d.Meshes[0].Extras.OrbitSoftToon
		child.mat, err = d.finish(a.Material)
		if err != nil {
			return err
		}
		r.parts = append(r.parts, part)
	}
	s.skins = append(s.skins, r)
	s.imports = append(s.imports, stats)
	return nil
}

func (s *Studio) characterFocus(o Object, t float64) V {
	p := at(o.Pos)
	p.R = o.Rot
	if o.Scale != nil {
		p.S = *o.Scale
	}
	pose, _, _ := track(o.Keys, t, p, V{}, 0)
	pose.R = pose.R.add(o.Spin.mul(t))
	for _, r := range s.skins {
		if r.id == o.ID && r.head >= 0 {
			head := r.palette(t)[r.head].point(r.inverseBind[r.head].inverse().P)
			return pose.matrix().point(head)
		}
	}
	return pose.P
}
func (r *skinRig) palette(t float64) []Transform {
	world := make([]Transform, len(r.bones))
	for _, i := range r.order {
		b := r.bones[i]
		x := b.local
		if len(b.keys) > 0 {
			delta, _, _ := track(b.keys, t, at(V{}), V{}, 0)
			x = x.compose(delta.matrix())
		}
		if b.parent >= 0 {
			x = world[b.parent].compose(x)
		}
		world[i] = x
	}
	out := make([]Transform, len(r.joints))
	for i, j := range r.joints {
		out[i] = world[j].compose(r.inverseBind[i])
	}
	return out
}
func (r *skinRig) expression(t float64) []float64 {
	w := append([]float64(nil), r.defaults...)
	for i, keys := range r.tracks {
		if len(keys) == 0 {
			continue
		}
		k := sort.Search(len(keys), func(j int) bool { return keys[j].T > t })
		if k == len(keys) {
			w[i] = keys[k-1].Value
			continue
		}
		prev := MorphKey{0, w[i]}
		if k > 0 {
			prev = keys[k-1]
		}
		w[i] = mix(prev.Value, keys[k].Value, smooth((t-prev.T)/(keys[k].T-prev.T)))
	}
	// Crossfade adjacent mouth poses. A silent gap closes the jaw even if
	// the director has left a vowel on the track. Plosive holds stay closed.
	if len(r.visemes) > 0 {
		strength := 1.
		if len(r.speech) > 0 {
			strength = 0
			for _, a := range r.speech {
				strength = max(strength, a.mouth(t+.018), a.mouth(t-.014))
			}
			strength = math.Sqrt(strength)
		}
		k := sort.Search(len(r.visemes), func(i int) bool { return r.visemes[i].T > t })
		if k > 0 && k < len(r.visemes) {
			a, b := r.visemes[k-1], r.visemes[k]
			u := smooth((t - a.T) / (b.T - a.T))
			for i, name := range r.names {
				if name == a.Shape {
					w[i] += strength * (1 - u)
				}
				if name == b.Shape {
					w[i] += strength * u
				}
				w[i] = min(1., w[i])
			}
		}
	}
	return w
}

func (p *skinPart) pose(joints []Transform, weights []float64, ray bool) *Mesh {
	m := &Mesh{Faces: p.rest.Faces, Vert: append([]vertex(nil), p.rest.Vert...)}
	// glTF applies the mesh-local shape deltas before skinning.
	for i, morph := range p.morphs {
		w := weights[i]
		if w == 0 {
			continue
		}
		for _, d := range morph {
			v := &m.Vert[d.i]
			v.P = v.P.add(d.p.mul(w))
			v.N = v.N.add(d.n.mul(w))
		}
	}
	for i, influence := range p.weights {
		v := &m.Vert[i]
		var x Transform
		for k, w := range influence.weight {
			if w == 0 {
				continue
			}
			b := joints[influence.joint[k]]
			if w == 1 {
				x = b
				break
			}
			x.X = x.X.add(b.X.mul(w))
			x.Y = x.Y.add(b.Y.mul(w))
			x.Z = x.Z.add(b.Z.mul(w))
			x.P = x.P.add(b.P.mul(w))
		}
		v.P = x.point(v.P)
		if p.recalc {
			v.N = V{}
		} else if math.Abs(x.X.dot(x.Y.cross(x.Z))) > 1e-12 {
			v.N = x.inverse().transpose(v.N).unit()
		} else {
			v.N = x.dir(v.N).unit()
		}
	}
	if p.recalc {
		for _, f := range m.Faces {
			a, b, c := &m.Vert[f[0]], &m.Vert[f[1]], &m.Vert[f[2]]
			n := b.P.sub(a.P).cross(c.P.sub(a.P))
			a.N = a.N.add(n)
			b.N = b.N.add(n)
			c.N = c.N.add(n)
		}
		for i := range m.Vert {
			m.Vert[i].N = m.Vert[i].N.unit()
		}
	}
	if ray {
		m.finish()
	}
	return m
}

// Pose data belongs to a sample, never to the shared bind mesh. The CPU can
// hold several shutter samples at once. GPU buffer identities stay stable.
func (s *Studio) deformed(t float64, ray bool) map[*Mesh]*Mesh {
	if len(s.skins) == 0 {
		return nil
	}
	result := make(map[*Mesh]*Mesh)
	for _, r := range s.skins {
		bones, w := r.palette(t), r.expression(t)
		for i := range r.parts {
			p := &r.parts[i]
			result[p.rest] = p.pose(bones, w, ray)
		}
	}
	return result
}
