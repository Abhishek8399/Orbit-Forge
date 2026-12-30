package main

// Native glTF 2.0 character input. Only self-contained, single-skin assets
// are accepted. No URI is opened and animation comes from the film clock.
import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type skinDocument struct {
	Asset              struct{ Version string }
	ExtensionsRequired []string
	Buffers            []struct {
		ByteLength int
		URI        string
	}
	BufferViews []struct{ Buffer, ByteOffset, ByteLength, ByteStride int }
	Accessors   []struct {
		BufferView                       *int
		ByteOffset, Count, ComponentType int
		Type                             string
		Normalized                       bool
		Sparse                           json.RawMessage
	}
	Nodes []struct {
		Name                      string
		Children                  []int
		Translation, Scale        *V
		Rotation, Matrix, Weights []float64
		Skin, Mesh                *int
	}
	Skins []struct {
		Joints                        []int
		InverseBindMatrices, Skeleton *int
	}
	Meshes []struct {
		Weights []float64
		Extras  struct {
			TargetNames   []string
			OrbitSoftToon bool
		}
		Primitives []struct {
			Attributes              map[string]int
			Material, Indices, Mode *int
			Targets                 []map[string]int
		}
	}
	Materials []struct {
		PBRMetallicRoughness struct {
			BaseColorFactor                 []float64
			MetallicFactor, RoughnessFactor *float64
			BaseColorTexture                json.RawMessage
		}
		EmissiveFactor []float64
		AlphaMode      string
	}
	data []byte
}

func readCharacter(dir, name string) (*skinDocument, error) {
	ext := strings.ToLower(filepath.Ext(name))
	if (ext != ".glb" && ext != ".gltf") || filepath.Base(name) != name || strings.ContainsAny(name, "/\\:") || !filepath.IsLocal(name) {
		return nil, fmt.Errorf("use a sibling .glb or embedded .gltf character")
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 64<<20 {
		return nil, fmt.Errorf("expected a regular character file up to 64 MiB")
	}
	file, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc := new(skinDocument)
	meta := file
	if ext == ".glb" {
		u := binary.LittleEndian.Uint32
		if len(file) < 28 || string(file[:4]) != "glTF" || u(file[4:]) != 2 || int(u(file[8:])) != len(file) {
			return nil, fmt.Errorf("invalid GLB 2.0 header or length")
		}
		data := file[12:]
		for _, tag := range []string{"JSON", "BIN\x00"} {
			if len(data) < 8 || string(data[4:8]) != tag {
				return nil, fmt.Errorf("expected GLB %q chunk", tag)
			}
			size := int(u(data))
			if size < 0 || size%4 != 0 || size > len(data)-8 {
				return nil, fmt.Errorf("bad GLB chunk size")
			}
			if tag == "JSON" {
				meta = data[8 : 8+size]
			} else {
				doc.data = data[8 : 8+size]
			}
			data = data[8+size:]
		}
		if len(data) != 0 {
			return nil, fmt.Errorf("unexpected extra GLB chunk")
		}
	}
	if err = json.Unmarshal(meta, doc); err != nil {
		return nil, fmt.Errorf("character JSON: %w", err)
	}
	if doc.Asset.Version != "2.0" || len(doc.ExtensionsRequired) > 0 || len(doc.Buffers) != 1 || len(doc.Skins) != 1 || len(doc.Nodes) > 2048 || len(doc.Meshes) != 1 {
		return nil, fmt.Errorf("need glTF 2.0 with one embedded buffer, one skinned mesh, <=2048 nodes and no required extensions")
	}
	b := doc.Buffers[0]
	if ext == ".gltf" {
		const dataURI = "data:application/octet-stream;base64,"
		if !strings.HasPrefix(b.URI, dataURI) {
			return nil, fmt.Errorf("glTF requires an embedded base64 buffer")
		}
		doc.data, err = base64.StdEncoding.DecodeString(b.URI[len(dataURI):])
		if err != nil {
			return nil, fmt.Errorf("invalid embedded buffer: %w", err)
		}
	} else if b.URI != "" {
		return nil, fmt.Errorf("external GLB buffers are unsupported")
	}
	if b.ByteLength <= 0 || b.ByteLength > len(doc.data) || len(doc.data)-b.ByteLength > 3 {
		return nil, fmt.Errorf("buffer length mismatch")
	}
	doc.data = doc.data[:b.ByteLength]
	return doc, nil
}

// A bounded view handles packed and interleaved attributes alike. Validate the
// last strided element before any access, including the accessor's own offset.
type skinView struct {
	data                            []byte
	stride, count, component, width int
	normalized                      bool
}

func (d *skinDocument) view(idx int, kind string, expected int, formats ...int) (skinView, error) {
	var v skinView
	if idx < 0 || idx >= len(d.Accessors) {
		return v, fmt.Errorf("missing accessor %d", idx)
	}
	a := d.Accessors[idx]
	n := map[string]int{"SCALAR": 1, "VEC3": 3, "VEC4": 4, "MAT4": 16}[kind]
	if a.Type != kind || n == 0 || a.Count <= 0 || a.Count > 3000000 || (expected > 0 && a.Count != expected) || a.ByteOffset < 0 || len(a.Sparse) > 0 {
		return v, fmt.Errorf("invalid %s accessor %d (count %d, expected %d, sparse unsupported)", kind, idx, a.Count, expected)
	}
	for _, f := range formats {
		if f == a.ComponentType {
			v.width = map[int]int{5121: 1, 5123: 2, 5125: 4, 5126: 4}[f]
		}
	}
	if v.width == 0 || a.Normalized && a.ComponentType >= 5125 {
		return v, fmt.Errorf("unsupported component format for accessor %d", idx)
	}
	v.component, v.count, v.normalized = a.ComponentType, a.Count, a.Normalized
	if a.BufferView == nil {
		if a.ByteOffset != 0 {
			return v, fmt.Errorf("offset on empty accessor")
		}
		return v, nil // glTF zero-initialized morph deltas
	}
	if *a.BufferView < 0 || *a.BufferView >= len(d.BufferViews) {
		return v, fmt.Errorf("missing buffer view on accessor %d", idx)
	}
	b := d.BufferViews[*a.BufferView]
	if b.Buffer != 0 || b.ByteOffset < 0 || b.ByteLength < 1 || b.ByteLength > len(d.data) || b.ByteOffset > len(d.data)-b.ByteLength || a.ByteOffset > b.ByteLength || (a.ByteOffset+b.ByteOffset)%v.width != 0 || a.ByteOffset%v.width != 0 {
		return v, fmt.Errorf("accessor %d outside or misaligned with buffer", idx)
	}
	v.stride = b.ByteStride
	if v.stride == 0 {
		v.stride = n * v.width
	} else if v.stride < n*v.width || v.stride > 252 || v.stride%4 != 0 {
		return v, fmt.Errorf("bad byte stride on accessor %d", idx)
	}
	if (v.count-1)*v.stride+n*v.width > b.ByteLength-a.ByteOffset {
		return v, fmt.Errorf("accessor %d exceeds view", idx)
	}
	v.data = d.data[b.ByteOffset+a.ByteOffset : b.ByteOffset+b.ByteLength]
	return v, nil
}
func (v skinView) value(i, k int) float64 {
	if v.data == nil {
		return 0
	}
	b := v.data[i*v.stride+k*v.width:]
	switch v.component {
	case 5121:
		if v.normalized {
			return float64(b[0]) / 255
		}
		return float64(b[0])
	case 5123:
		x := float64(binary.LittleEndian.Uint16(b))
		if v.normalized {
			return x / 65535
		}
		return x
	case 5125:
		return float64(binary.LittleEndian.Uint32(b))
	default:
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
	}
}
func (v skinView) vec(i int) V { return V{v.value(i, 0), v.value(i, 1), v.value(i, 2)} }
func finiteVec(v V) bool       { return v.low() >= -1e5 && v.peak() <= 1e5 }
func skinMatrix(m []float64) (Transform, error) {
	if len(m) != 16 || m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 {
		return Transform{}, fmt.Errorf("expected affine matrix")
	}
	for _, x := range m {
		if !(math.Abs(x) <= 1e5) {
			return Transform{}, fmt.Errorf("invalid matrix value")
		}
	}
	t := Transform{V{m[0], m[1], m[2]}, V{m[4], m[5], m[6]}, V{m[8], m[9], m[10]}, V{m[12], m[13], m[14]}}
	if math.Abs(t.X.dot(t.Y.cross(t.Z))) < 1e-12 {
		return t, fmt.Errorf("singular skin matrix")
	}
	return t, nil
}

func (d *skinDocument) nodeTransform(i int) (Transform, error) {
	n := d.Nodes[i]
	if n.Matrix != nil {
		if n.Translation != nil || n.Scale != nil || n.Rotation != nil {
			return Transform{}, fmt.Errorf("mixed matrix and TRS")
		}
		return skinMatrix(n.Matrix)
	}
	t := identity
	if n.Translation != nil {
		t.P = *n.Translation
	}
	if n.Scale != nil {
		if n.Scale.low() <= 0 {
			return t, fmt.Errorf("nonpositive joint scale")
		}
		t.X.X, t.Y.Y, t.Z.Z = n.Scale.X, n.Scale.Y, n.Scale.Z
	}
	if r := n.Rotation; r != nil {
		if len(r) != 4 {
			return t, fmt.Errorf("expected XYZW rotation")
		}
		q := Q{r[0], r[1], r[2], r[3]}
		if math.Abs(q.X*q.X+q.Y*q.Y+q.Z*q.Z+q.W*q.W-1) > .0001 {
			return t, fmt.Errorf("invalid joint quaternion")
		}
		t.X, t.Y, t.Z = q.rotate(t.X), q.rotate(t.Y), q.rotate(t.Z)
	}
	return t, nil
}
func (d *skinDocument) finish(idx *int) (Material, error) {
	m := Material{Base: one, Rough: 1, Metal: 1}
	if idx == nil {
		return m, nil
	}
	if *idx < 0 || *idx >= len(d.Materials) {
		return m, fmt.Errorf("missing character material")
	}
	item := d.Materials[*idx]
	p := item.PBRMetallicRoughness
	if len(p.BaseColorTexture) > 0 || item.AlphaMode != "" && item.AlphaMode != "OPAQUE" {
		return m, fmt.Errorf("character needs opaque factor materials without textures")
	}
	if c := p.BaseColorFactor; c != nil {
		if len(c) != 4 || c[3] != 1 {
			return m, fmt.Errorf("expected opaque RGBA base color")
		}
		m.Base = V{c[0], c[1], c[2]}
	}
	if p.MetallicFactor != nil {
		m.Metal = *p.MetallicFactor
	}
	if p.RoughnessFactor != nil {
		m.Rough = *p.RoughnessFactor
	}
	if m.Base.low() < 0 || m.Base.peak() > 1 || m.Rough < 0 || m.Rough > 1 || m.Metal < 0 || m.Metal > 1 {
		return m, fmt.Errorf("material factors outside 0..1")
	}
	m.Rough = max(.04, m.Rough)
	if c := item.EmissiveFactor; c != nil {
		if len(c) != 3 || min(c[0], c[1], c[2]) < 0 || max(c[0], c[1], c[2]) > 1 {
			return m, fmt.Errorf("invalid emissive color")
		}
		m.Glow = max(c[0], c[1], c[2]) / max(.001, m.Base.peak())
	}
	return m, nil
}
