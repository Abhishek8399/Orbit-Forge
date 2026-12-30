package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
)

// A glTF primitive refers to reusable vertex data and one material. Sharing
// those separately keeps a 100-part rig small even when paint varies by part.
type object = map[string]any
type primitive struct{ pos, norm, indices int }
type surface struct {
	geometry *Mesh
	finish   Material
}
type glb struct {
	data                                                           bytes.Buffer
	views, accessors, materials, meshes, nodes, samplers, channels []object
	geometries                                                     map[*Mesh]primitive
	finishes                                                       map[Material]int
	surfaces                                                       map[surface]int
}

func (b *glb) accessor(data []byte, format string, count, kind, target int, lo, hi any) int {
	v := object{"buffer": 0, "byteOffset": b.data.Len(), "byteLength": len(data)}
	if target != 0 {
		v["target"] = target
	}
	a := object{"bufferView": len(b.views), "componentType": kind, "count": count, "type": format}
	if lo != nil {
		a["min"] = lo
		a["max"] = hi
	}
	b.views = append(b.views, v)
	b.accessors = append(b.accessors, a)
	b.data.Write(data)
	return len(b.accessors) - 1
}
func (b *glb) floats(values []float32, components int, vertexData bool, bounds bool) int {
	dst := make([]byte, 4*len(values))
	var lo, hi []float32
	if bounds {
		lo = append(lo, values[:components]...)
		hi = append(hi, values[:components]...)
	}
	for i, v := range values {
		binary.LittleEndian.PutUint32(dst[4*i:], math.Float32bits(v))
		if bounds {
			k := i % components
			lo[k] = min(lo[k], v)
			hi[k] = max(hi[k], v)
		}
	}
	target := 0
	if vertexData {
		target = 34962
	}
	format := []string{"", "SCALAR", "VEC2", "VEC3", "VEC4"}[components]
	if bounds {
		return b.accessor(dst, format, len(values)/components, 5126, target, lo, hi)
	}
	return b.accessor(dst, format, len(values)/components, 5126, target, nil, nil)
}
func v32(dst []float32, v V) []float32 { return append(dst, float32(v.X), float32(v.Y), float32(v.Z)) }
func (b *glb) mesh(m *Mesh, mat Material) int {
	key := surface{m, mat}
	if i, ok := b.surfaces[key]; ok {
		return i
	}
	prim, ok := b.geometries[m]
	if !ok {
		positions, normals := make([]float32, 0, len(m.Vert)*3), make([]float32, 0, len(m.Vert)*3)
		for _, v := range m.Vert {
			positions = v32(positions, v.P)
			n := v.N.unit()
			if n == (V{}) {
				n = up
			}
			normals = v32(normals, n)
		}
		idx := make([]byte, len(m.Faces)*12)
		for i, f := range m.Faces {
			for j, x := range f {
				binary.LittleEndian.PutUint32(idx[(i*3+j)*4:], uint32(x))
			}
		}
		prim = primitive{b.floats(positions, 3, true, true), b.floats(normals, 3, true, false), b.accessor(idx, "SCALAR", len(m.Faces)*3, 5125, 34963, nil, nil)}
		b.geometries[m] = prim
	}
	paint, ok := b.finishes[mat]
	if !ok {
		paint = len(b.materials)
		b.finishes[mat] = paint
		rgb := mat.Base
		emit := rgb.mul(mat.Glow)
		b.materials = append(b.materials, object{"pbrMetallicRoughness": object{
			"baseColorFactor": []float64{rgb.X, rgb.Y, rgb.Z, 1}, "roughnessFactor": mat.Rough, "metallicFactor": mat.Metal},
			"emissiveFactor": []float64{sat(emit.X), sat(emit.Y), sat(emit.Z)}, "doubleSided": true})
	}
	i := len(b.meshes)
	b.surfaces[key] = i
	b.meshes = append(b.meshes, object{"primitives": []object{{"attributes": object{"POSITION": prim.pos, "NORMAL": prim.norm}, "indices": prim.indices, "material": paint}}})
	return i
}
func quaternion(q Q) [4]float64 { return [4]float64{q.X, q.Y, q.Z, q.W} }
func (b *glb) add(n *node, t float64, live map[int]*node) int {
	p := n.sample(t)
	index := len(b.nodes)
	row := object{"name": n.name, "translation": p.P.arr(), "rotation": quaternion(euler(p.R)), "scale": p.S.arr()}
	if n.mesh != nil {
		row["mesh"] = b.mesh(n.mesh, n.mat)
	}
	b.nodes = append(b.nodes, row)
	if n.move != nil {
		live[index] = n
	}
	if len(n.kids) > 0 {
		children := make([]int, len(n.kids))
		for i, c := range n.kids {
			children[i] = b.add(c, t, live)
		}
		row["children"] = children
	}
	return index
}
func changed(data []float32, k int) bool {
	for i := k; i < len(data); i++ {
		if data[i] != data[i%k] {
			return true
		}
	}
	return false
}
func (b *glb) animate(live map[int]*node, seconds float64, fps int) error {
	frames := int(math.Ceil(seconds*float64(fps))) + 1
	if int64(frames)*int64(len(live))*40 > 1800000000 {
		return fmt.Errorf("split the GLB take or lower its sample rate to fit the animation buffer")
	}
	times := make([]float32, frames)
	for i := range times {
		times[i] = float32(min(seconds, float64(i)/float64(fps)))
		if i > 0 && times[i] <= times[i-1] {
			return fmt.Errorf("GLB times collide at single precision, shorten the take")
		}
	}
	var timeline int
	for id := range b.nodes {
		n := live[id]
		if n == nil {
			continue
		}
		pos, rot, size := make([]float32, 0, 3*frames), make([]float32, 0, 4*frames), make([]float32, 0, 3*frames)
		last := Q{}
		for _, sec := range times {
			p := n.sample(float64(sec))
			pos = v32(pos, p.P)
			size = v32(size, p.S)
			q := euler(p.R)
			if last.X*q.X+last.Y*q.Y+last.Z*q.Z+last.W*q.W < 0 {
				q = Q{-q.X, -q.Y, -q.Z, -q.W}
			}
			rot = append(rot, float32(q.X), float32(q.Y), float32(q.Z), float32(q.W))
			last = q
		}
		for _, track := range []struct {
			name   string
			values []float32
			stride int
		}{{"translation", pos, 3}, {"rotation", rot, 4}, {"scale", size, 3}} {
			if !changed(track.values, track.stride) {
				continue
			}
			if len(b.channels) == 0 {
				timeline = b.floats(times, 1, false, true)
			}
			output := b.floats(track.values, track.stride, false, false)
			b.channels = append(b.channels, object{"sampler": len(b.samplers), "target": object{"node": id, "path": track.name}})
			b.samplers = append(b.samplers, object{"input": timeline, "output": output, "interpolation": "LINEAR"})
		}
	}
	return nil
}
func writeGLB(w io.Writer, s *Studio, static bool, t float64, fps int) error {
	if len(s.skins) > 0 {
		return fmt.Errorf("skinned character re-export is unsupported; keep the original character file and film tracks")
	}
	b := glb{geometries: map[*Mesh]primitive{}, finishes: map[Material]int{}, surfaces: map[surface]int{}}
	live := map[int]*node{}
	root := b.add(s.root, t, live)
	position, target, fov := s.camera(t)
	if position == target {
		return fmt.Errorf("invalid camera at export time")
	}
	camera := &node{name: "Camera", pose: at(V{}), move: func(t float64, p Pose) Pose {
		eye, aim, _ := s.camera(t)
		v := aim.sub(eye).unit()
		p.P = eye
		p.R = V{math.Asin(clamp(v.Y, -1, 1)) / rad, math.Atan2(-v.X, -v.Z) / rad, 0}
		return p
	}}
	cameraID := b.add(camera, t, live)
	b.nodes[cameraID]["camera"] = 0
	if !static {
		if e := b.animate(live, s.Seconds, fps); e != nil {
			return e
		}
	}
	doc := object{
		"asset": object{"version": "2.0", "generator": "Orbit Forge " + version},
		"scene": 0, "scenes": []object{{"nodes": []int{root, cameraID}}},
		"cameras": []object{{"type": "perspective", "perspective": object{"yfov": fov * rad, "znear": .01, "aspectRatio": float64(s.Width) / float64(s.Height)}}},
		"nodes":   b.nodes, "meshes": b.meshes, "materials": b.materials,
		"accessors": b.accessors, "bufferViews": b.views, "buffers": []object{{"byteLength": b.data.Len()}},
	}
	if len(b.channels) > 0 {
		doc["animations"] = []object{{"name": "Performance", "channels": b.channels, "samplers": b.samplers}}
	}
	text, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	for len(text)%4 != 0 {
		text = append(text, ' ')
	}
	total := 28 + len(text) + b.data.Len()
	if int64(total) > math.MaxUint32 {
		return fmt.Errorf("GLB exceeds the 32-bit container size")
	}
	put := func(a ...uint32) error { return binary.Write(w, binary.LittleEndian, a) }
	if err := put(0x46546c67, 2, uint32(total), uint32(len(text)), 0x4E4F534A); err != nil {
		return err
	}
	if _, e := w.Write(text); e != nil {
		return e
	}
	if e := put(uint32(b.data.Len()), 0x004e4942); e != nil {
		return e
	}
	_, e := b.data.WriteTo(w)
	return e
}
