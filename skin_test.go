package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSkinMorphBeforeBlending(t *testing.T) {
	p := skinPart{
		rest:    &Mesh{Vert: []vertex{{P: V{1, 0, 0}, N: up}}},
		morphs:  [][]skinDelta{{{i: 0, p: V{2, 0, 0}}}},
		weights: []skinInfluence{{joint: [4]int{0, 1}, weight: [4]float64{.25, .75}}},
	}
	// The morphed (2,0,0) is turned 90 degrees and translated by the second bone.
	turn := Transform{up, V{-1, 0, 0}, V{0, 0, 1}, V{4, 0, 0}}
	out := p.pose([]Transform{identity, turn}, []float64{.5}, false)
	if out.Vert[0].P.sub(V{3.5, 1.5, 0}).length() > 1e-9 || out.Vert[0].N.sub((V{-.75, .25, 0}).unit()).length() > 1e-9 {
		t.Fatal("unexpected pose", out.Vert[0])
	}
	if p.rest.Vert[0].P.X != 1 || p.rest.Vert[0].N != up {
		t.Fatal("shared bind mesh modified")
	}
}

func TestSkinVisemeEnvelopeAndExpression(t *testing.T) {
	r := skinRig{names: []string{"aa", "ee", "blink"}, defaults: make([]float64, 3),
		tracks:  [][]MorphKey{nil, nil, {{0, 0}, {1, 1}, {2, 0}}},
		visemes: []VisemeKey{{0, "aa"}, {1, "ee"}, {2, ""}}}
	pcm := make([]int16, sampleRate*2)
	for i := sampleRate / 3; i < sampleRate; i++ {
		pcm[i] = 16000
	}
	r.speech = []take{{pcm: pcm}}
	if x := r.expression(.5); math.Abs(x[0]-.5) > 1e-6 || math.Abs(x[1]-.5) > 1e-6 || math.Abs(x[2]-.5) > 1e-6 {
		t.Fatal("crossfade", x)
	}
	if x := r.expression(1.5); x[0] != 0 || x[1] != 0 || x[2] != .5 {
		t.Fatal("silence should gate only the lips", x)
	}
}

// One triangle with an interleaved byte joint/normalized weight stream. The
// extra bytes between positions catch readers which ignore the declared stride.
func triangleGLTF(t *testing.T, dir string) string {
	t.Helper()
	var buf bytes.Buffer
	for _, v := range [][3]float32{{-1, -1, 0}, {1, -1, 0}, {0, 1, 0}} {
		required(t, binary.Write(&buf, binary.LittleEndian, v))
		required(t, binary.Write(&buf, binary.LittleEndian, [3]float32{0, 0, 1}))
		buf.Write([]byte{0, 1, 0, 0, 51, 204, 0, 0})
	}
	buf.Write([]byte{0, 1, 2})
	text := fmt.Sprintf(`{"asset":{"version":"2.0"},
    "buffers":[{"byteLength":99,"uri":"data:application/octet-stream;base64,%s"}],
    "bufferViews":[{"buffer":0,"byteLength":96,"byteStride":32},{"buffer":0,"byteOffset":96,"byteLength":3}],
    "accessors":[
      {"bufferView":0,"componentType":5126,"count":3,"type":"VEC3","min":[-1,-1,0],"max":[1,1,0]},
      {"bufferView":0,"byteOffset":12,"componentType":5126,"count":3,"type":"VEC3"},
      {"bufferView":0,"byteOffset":24,"componentType":5121,"count":3,"type":"VEC4"},
      {"bufferView":0,"byteOffset":28,"componentType":5121,"normalized":true,"count":3,"type":"VEC4"},
      {"bufferView":1,"componentType":5121,"count":3,"type":"SCALAR"},
      {"componentType":5126,"count":3,"type":"VEC3","min":[0,0,0],"max":[0,0,0]}],
    "nodes":[{"name":"head","rotation":[0,0,0,1]},{"name":"root","children":[0]},{"mesh":0,"skin":0}],
    "skins":[{"joints":[1,0],"skeleton":1}],
    "meshes":[{"extras":{"targetNames":["rest"]},"primitives":[{"attributes":{"POSITION":0,"NORMAL":1,"JOINTS_0":2,"WEIGHTS_0":3},"indices":4,"targets":[{"POSITION":5}]}]}],
    "scene":0,"scenes":[{"nodes":[1,2]}]}`, base64.StdEncoding.EncodeToString(buf.Bytes()))
	writeTest(t, dir, "test.gltf", text)
	return text
}

func TestSkinEmbeddedFilmAndCache(t *testing.T) {
	d := t.TempDir()
	source := triangleGLTF(t, d)
	f := `{"version":2,"fps":24,"cast":{"a":{}},"shots":[{"id":"s","seconds":1,"people":[{"id":"a","file":"test.gltf","joints":{"head":[{"t":1,"pos":[1,0,0]}]}}]}]}`
	file := writeTest(t, d, "film.json", f)
	cache := filepath.Join(d, "cache")
	e, err := compileFilm(file, cache)
	required(t, err)
	if len(e.imports) != 1 || e.imports[0].BlendedVertices != 3 {
		t.Fatalf("missing import: %+v", e.imports)
	}
	s, err := compile(e.cuts[0].scene, d)
	required(t, err)
	rest := s.skins[0].parts[0].rest
	atOne := s.deformed(1, false)[rest]
	if math.Abs(atOne.Vert[2].P.X-.8) > 1e-6 || rest.Vert[2].P != up {
		t.Fatal("wrong interleaved pose", atOne.Vert[2])
	}
	if err := writeGLB(io.Discard, s, false, 0, 24); err == nil {
		t.Fatal("silently dropped skin on re-export")
	}
	writeTest(t, d, "test.gltf", strings.Replace(source, `"name":"root"`, `"name":"spine"`, 1))
	next, err := compileFilm(file, cache)
	required(t, err)
	if next.revision == e.revision || next.cuts[0].key == e.cuts[0].key {
		t.Fatal("file content missing from film cache key")
	}
	if err := safePreview([]byte(strings.Replace(f, `"version":2`, `"version":2,"width":320,"height":240,"detail":24`, 1))); err == nil || !strings.Contains(err.Error(), "file reference") {
		t.Fatalf("MCP file isolation: %v", err)
	}
}

func TestSkinRejectsMalformedInputs(t *testing.T) {
	dir := t.TempDir()
	source := triangleGLTF(t, dir)
	for _, name := range []string{"../test.gltf", "sub/test.gltf", `..\test.glb`, "x.obj", "https://example.invalid/file.glb"} {
		if _, e := readCharacter(dir, name); e == nil || !strings.Contains(e.Error(), "sibling") {
			t.Fatal("path", name, e)
		}
	}
	writeTest(t, dir, "bad.glb", "glTF")
	if _, e := readCharacter(dir, "bad.glb"); e == nil {
		t.Fatal("truncated GLB accepted")
	}
	writeTest(t, dir, "bad.gltf", strings.Replace(source, "data:application/octet-stream;base64,", "file:", 1))
	if _, e := readCharacter(dir, "bad.gltf"); e == nil {
		t.Fatal("external URI accepted")
	}
	for _, edit := range []struct {
		name   string
		change func(*skinDocument)
	}{
		{"cycle", func(d *skinDocument) { d.Nodes[0].Children = []int{1} }},
		{"duplicate joint", func(d *skinDocument) { d.Skins[0].Joints[1] = 1 }},
		{"short attribute", func(d *skinDocument) { d.BufferViews[0].ByteLength = 94 }},
		{"bad stride", func(d *skinDocument) { d.BufferViews[0].ByteStride = 6 }},
		{"bad offset", func(d *skinDocument) { d.Accessors[0].ByteOffset = math.MaxInt }},
		{"invalid weight", func(d *skinDocument) { d.data[28] = 0 }},
		{"invalid joint", func(d *skinDocument) { d.data[24] = 9 }},
		{"bad index", func(d *skinDocument) { d.data[98] = 3 }},
		{"NaN position", func(d *skinDocument) { binary.LittleEndian.PutUint32(d.data, 0x7fc00000) }},
	} {
		t.Run(edit.name, func(t *testing.T) {
			d, err := readCharacter(dir, "test.gltf")
			required(t, err)
			edit.change(d)
			r, err := d.skeleton(Object{}, 1)
			if err == nil {
				_, err = d.primitive(0, r, &skinReport{})
			}
			if err == nil {
				t.Fatal("malformed asset accepted")
			}
		})
	}
	d, err := readCharacter(dir, "test.gltf")
	required(t, err)
	for _, o := range []Object{
		{Joints: map[string][]Key{"missing": {{T: 0}}}},
		{Morphs: map[string][]MorphKey{"rest": {{0, 2}}}},
		{Morphs: map[string][]MorphKey{"rest": {{0, 0}, {0, .1}}}},
		{Visemes: []VisemeKey{{.5, "missing"}}},
		{Visemes: []VisemeKey{{.1, "rest"}, {.9, ""}}, Morphs: map[string][]MorphKey{"rest": {{0, 0}}}},
	} {
		if _, e := d.skeleton(o, 1); e == nil {
			t.Fatal("invalid animation accepted", o)
		}
	}
}

func TestAvirBodyAndPerformance(t *testing.T) {
	f, err := loadFilm(filepath.Join("films", "blue-signal.json"))
	required(t, err)
	shot := f.Shots[0]
	actor := shot.People[0]
	actor.Shape = "person"
	src, err := readCharacter("films", actor.File)
	required(t, err)
	s, err := compile(Scene{Objects: []Object{actor}, Camera: shot.Camera, Seconds: shot.Seconds}, "films")
	required(t, err)
	if len(s.skins) != 1 || len(s.imports) != 1 || s.imports[0].BlendedVertices == 0 {
		t.Fatal("missing skinning data")
	}
	r := s.skins[0]
	body := r.parts[0]
	mesh := body.rest
	// Count opposite uses of each undirected edge and check all vertices
	// belong to one island. Clothing and facial patches are separate overlays.
	type edge struct{ uses, direction int }
	edges := map[[2]int]edge{}
	parent := make([]int, len(mesh.Vert))
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for _, f := range mesh.Faces {
		a, b, c := mesh.Vert[f[0]].P, mesh.Vert[f[1]].P, mesh.Vert[f[2]].P
		if b.sub(a).cross(c.sub(a)).length() < 1e-13 {
			t.Fatal("degenerate skin triangle", f)
		}
		for i, x := range f {
			y := f[(i+1)%3]
			parent[find(x)] = find(y)
			dir := 1
			if x > y {
				x, y = y, x
				dir = -1
			}
			k := [2]int{x, y}
			e := edges[k]
			e.uses++
			e.direction += dir
			edges[k] = e
		}
	}
	for k, e := range edges {
		if e.uses != 2 || e.direction != 0 {
			t.Fatal("open or inconsistent body edge", k, e)
		}
	}
	weighted := map[string]int{}
	for i, w := range body.weights {
		if find(i) != find(0) {
			t.Fatal("detached vertex", i)
		}
		for j, amount := range w.weight {
			if amount > .5 {
				weighted[src.Nodes[r.joints[w.joint[j]]].Name]++
			}
		}
	}
	for _, side := range []string{".L", ".R"} {
		for _, name := range []string{"thumb", "index", "middle", "ring", "little"} {
			if weighted[name+side] < 10 {
				t.Fatal("digit lacks weighted geometry", name+side)
			}
		}
	}
	t.Logf("continuous body: %d vertices, %d triangles, %d paired edges, 1 component, 5 weighted digits per hand", len(mesh.Vert), len(mesh.Faces), len(edges))
	for _, name := range strings.Fields("aa ee ih oh oo mbp fv tdn sh blink browsUp browsDown eyesWide smile frown lookLeft lookRight lookUp lookDown contract worry archLeft sweat grin gasp fear clench shout aside whisper") {
		i := slices.Index(r.names, name)
		if i < 0 {
			t.Fatal("missing", name)
		}
		count := 0
		for _, p := range r.parts {
			for _, d := range p.morphs[i] {
				if d.p.length() > 1e-6 {
					count++
				}
			}
		}
		if count == 0 {
			t.Fatal("empty morph", name)
		}
	}
	bind, err := src.skeleton(Object{}, 5)
	required(t, err)
	posed := body.pose(bind.palette(0), bind.defaults, false)
	for i, v := range posed.Vert {
		if v.P.sub(mesh.Vert[i].P).length() > 1e-6 {
			t.Fatal("bind drift", i)
		}
	}
	before, after := r.palette(.7)[r.head], r.palette(1.94)[r.head]
	if before.Z.sub(after.Z).length() < .3 || r.expression(1)[slices.Index(r.names, "blink")] < .99 || r.expression(3.42)[slices.Index(r.names, "browsUp")] < .9 {
		t.Fatal("missing acting beats")
	}
	opt := Options{Width: 112, Height: 64, AA: 1, Workers: 2, Pass: "mask"}
	a, err := s.render(.7, opt)
	required(t, err)
	b, err := s.render(1.94, opt)
	required(t, err)
	if bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("CPU renderer ignored deformation")
	}
	t.Logf("%d joints, %d blended vertices, %d nonempty face shapes; bind, blink, brow raise, head turn and CPU mask verified", len(r.joints), s.imports[0].BlendedVertices, len(r.names))
}

func TestAvirExpressionReel(t *testing.T) {
	ed, err := compileFilm(filepath.Join("films", "avir-expressions.json"), t.TempDir())
	required(t, err)
	if len(ed.cuts) != 1 || ed.frames != 144 {
		t.Fatal("expected 12 one-second holds at 12 fps")
	}
	s, err := compile(ed.cuts[0].scene, ed.dir)
	required(t, err)
	rig := s.skins[0]
	seen := map[string]bool{}
	for i := 0; i < 12; i++ {
		values := rig.expression(float64(i) + .5)
		seen[fmt.Sprint(values)] = true
	}
	// Fear looks out with contracted pupils. Sadness looks down through lowered lids.
	fear, sad := rig.expression(3.5), rig.expression(7.5)
	for _, name := range []string{"eyesWide", "contract"} {
		i := slices.Index(rig.names, name)
		if i < 0 || fear[i] < .85 || sad[i] > .1 {
			t.Fatalf("fear and sadness lost distinct %s poses", name)
		}
	}
	if i := slices.Index(rig.names, "lookDown"); i < 0 || sad[i] < .9 || fear[i] > .1 {
		t.Fatal("sad gaze must lower independently of fear")
	}
	if len(seen) != 12 {
		t.Fatal("duplicate expressions", len(seen))
	}
}

func TestAvirTurntable(t *testing.T) {
	f, err := loadFilm(filepath.Join("films", "avir-turntable.json"))
	required(t, err)
	character := f.Shots[0].People[0]
	character.Shape = "person"
	s, err := compile(Scene{Objects: []Object{character}, Seconds: 8}, "films")
	required(t, err)
	root := s.root.kids[0]
	m := root.sample(0).matrix()
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, p := range s.skins[0].parts {
		for _, v := range p.rest.Vert {
			y := m.point(v.P).Y
			lo, hi = min(lo, y), max(hi, y)
		}
	}
	if math.Abs(lo) > .0001 || math.Abs(hi-1.7) > .0001 {
		t.Fatalf("unexpected height bounds %f..%f", lo, hi)
	}
	facing := m.Z.unit()
	for i := 0; i < 8; i++ {
		view := root.sample(float64(i)).matrix().Z.unit()
		if math.Abs(view.dot(facing)-math.Cos(float64(i)*math.Pi/4)) > 1e-7 {
			t.Fatal("missing turntable angle", i*45)
		}
	}
	t.Logf("eight views, world y = %.5f to %.5f m", lo, hi)
}
