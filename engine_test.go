package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func writeTest(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}
func required(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func sceneFor(t *testing.T, name string) *Studio {
	t.Helper()
	s, e := readScene(filepath.Join("examples", name+".json"))
	required(t, e)
	return s
}
func TestTransformAndRayDistance(t *testing.T) {
	m := Pose{V{1, 2, 3}, V{73, 92, -24}, V{1.2, 2.1, .3}}.matrix()
	p := V{2, 3, 4}
	if m.inverse().point(m.point(p)).sub(p).length() > 1e-9 {
		t.Fatal("affine inverse lost a component")
	}
	v := V{2, 1, 2}
	s, err := compile(Scene{Objects: []Object{{Shape: "sphere", Pos: V{0, 0, -4}}, {Shape: "sphere", Scale: &v}}}, ".")
	required(t, err)
	w := s.world(0)
	r := shoot(V{0, 0, 5}, V{0, 0, -1})
	got := w.trace(r, 10, false)
	if got.index != 1 || math.Abs(got.distance-4) > 1e-8 || got.normal.Z < .999 {
		t.Fatalf("nearest scaled hit %+v", got)
	}
	if w.trace(r, 3.99, true).index != -1 {
		t.Fatal("occluder beyond light")
	}
}
func TestAnimatedHierarchy(t *testing.T) {
	origin := at(V{})
	a := V{6, 0, 0}
	p, _, _ := track([]Key{{T: 2, Pos: &a, Ease: "cut"}}, 1.999, origin, V{}, 0)
	if p.P != (V{}) {
		t.Fatal("hard cut started early")
	}
	p, _, _ = track([]Key{{T: 2, Pos: &a, Ease: "linear"}}, 1, origin, V{}, 0)
	if p.P.X != 3 {
		t.Fatal("wrong interpolation")
	}
	s := sceneFor(t, "spin")
	w := s.world(.2)
	if len(w.items) != 31 {
		t.Fatalf("expected 31 instances, got %d", len(w.items))
	}
	if w.items[3].mesh != w.items[20].mesh {
		t.Fatal("instance geometry not shared")
	}
	if w.items[3].box.lo == w.items[20].box.lo {
		t.Fatal("copy pivots coincided")
	}
	f, _, _ := s.camera(0)
	g, _, _ := s.camera(1)
	if f.sub(g).length() < 5 {
		t.Fatal("orbit failed")
	}
}
func TestMalformedInputs(t *testing.T) {
	dir := t.TempDir()
	for _, src := range []string{
		"{}",
		"{\"objects\":[{\"shape\":\"sphere\",\"typo\":1}]}",
		"{\"objects\":[{\"shape\":\"sphere\",\"pos\":[1,2]}]}",
		"{\"objects\":[{\"shape\":\"sphere\",\"scale\":[0,1,2]}]}",
		"{\"objects\":[{\"shape\":\"lathe\",\"profile\":[[1],[2,3]]}]}",
		"{\"objects\":[{\"shape\":\"obj\",\"file\":\"../private.obj\"}]}",
		"{\"objects\":[{\"shape\":\"sphere\",\"keys\":[{\"t\":2},{\"t\":1}]}]}",
		"{\"objects\":[{\"shape\":\"sphere\",\"array\":{\"count\":-1}}]}",
		"{\"objects\":[{\"shape\":\"robot\",\"face\":\"unknown\"}]}",
		"{\"objects\":[{\"shape\":\"group\",\"children\":[]}]}",
		"{\"objects\":[{\"shape\":\"sphere\"}]} {}",
	} {
		if _, err := readScene(writeTest(t, dir, "bad.json", src)); err == nil {
			t.Fatalf("accepted %s", src)
		}
	}
}
func TestLocalOBJ(t *testing.T) {
	dir := t.TempDir()
	src := "v 0 0 0\nv 1 0 0\nv 1 1 0\nv 0 1 0\n"
	writeTest(t, dir, "plate.obj", src+"f -4 -3 -2 -1\n")
	m, err := loadOBJ(dir, "plate.obj")
	required(t, err)
	if len(m.Faces) != 2 {
		t.Fatal("quad not triangulated")
	}
	m.finish()
	d, n, hit := m.intersect(shoot(V{.1, .2, 1}, V{0, 0, -1}), 3, false)
	if !hit || d != 1 || n.Z < .999 {
		t.Fatal("missed OBJ")
	}
	for _, bad := range []string{"f 0 1 2", "f -7 -2 -1", "f 1//9 2 3", "v NaN 0 0", "f 1 2 7"} {
		writeTest(t, dir, "plate.obj", src+bad)
		if _, e := loadOBJ(dir, "plate.obj"); e == nil {
			t.Fatal("accepted invalid OBJ", bad)
		}
	}
}
func TestImageAndDeterminism(t *testing.T) {
	s := sceneFor(t, "hello")
	opt := Options{Width: 128, Height: 72, AA: 2, Bounces: 1, Workers: 1, AO: true}
	a, e := s.render(.34, opt)
	required(t, e)
	opt.Workers = 4
	b, e := s.render(.34, opt)
	required(t, e)
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("worker scheduling changed pixels")
	}
	c, e := s.render(2.09, opt)
	required(t, e)
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatal("poses rendered identically")
	}
	varied := 0
	for i := 0; i < len(a.Pix); i += 4 {
		if a.Pix[i] > 180 && a.Pix[i+2] < 140 {
			varied++
		}
	}
	if varied < 25 {
		t.Fatal("missing warm surfaces")
	}
	s = sceneFor(t, "launch")
	d, e := s.render(2.3, opt)
	required(t, e)
	s.Camera.Shutter = 0
	s.Camera.Aperture = 0
	f, e := s.render(2.3, opt)
	required(t, e)
	if bytes.Equal(d.Pix, f.Pix) {
		t.Fatal("lens and shutter ignored")
	}
}
func TestGLBContainer(t *testing.T) {
	s := sceneFor(t, "hello")
	for _, posed := range []bool{false, true} {
		var out bytes.Buffer
		required(t, writeGLB(&out, s, posed, 0, 12))
		b := out.Bytes()
		word := func(i int) int { return int(binary.LittleEndian.Uint32(b[i:])) }
		if string(b[:4]) != "glTF" || word(4) != 2 || word(8) != len(b) || string(b[16:20]) != "JSON" {
			t.Fatal("invalid header")
		}
		n := word(12)
		if n%4 != 0 || word(20+n) != len(b)-28-n || word(24+n) != 0x004e4942 {
			t.Fatal("GLB chunk size or alignment")
		}
		var doc struct {
			Nodes       []object
			Animations  []struct{ Channels []object }
			BufferViews []struct{ ByteLength, ByteOffset int }
		}
		required(t, json.Unmarshal(b[20:20+n], &doc))
		if len(doc.Nodes) < 100 {
			t.Fatal("hierarchy flattened")
		}
		if posed && len(doc.Animations) != 0 || !posed && (len(doc.Animations) != 1 || len(doc.Animations[0].Channels) < 15) {
			t.Fatal("missing or extraneous tracks")
		}
		for _, v := range doc.BufferViews {
			if v.ByteOffset%4 != 0 || v.ByteLength < 1 || v.ByteLength+v.ByteOffset > word(20+n) {
				t.Fatal("invalid buffer view")
			}
		}
	}
}
func TestPreserveAndResume(t *testing.T) {
	dir := t.TempDir()
	path := writeTest(t, dir, "shot.json", "{\"objects\":[{\"shape\":\"sphere\"}]}")
	dst := filepath.Join(dir, "output.frames")
	args := []string{"render", path, "-o", dst, "-to", "0.1", "-fps", "20", "-size", "48x32"}
	required(t, run(args))
	frame := filepath.Join(dst, "frame-000000.png")
	second := filepath.Join(dst, "frame-000001.png")
	a, e := os.Stat(frame)
	required(t, e)
	required(t, os.Remove(second))
	required(t, run(args))
	b, e := os.Stat(frame)
	required(t, e)
	if !os.SameFile(a, b) || !a.ModTime().Equal(b.ModTime()) {
		t.Fatal("verified frame rewritten")
	}
	file, e := os.Open(second)
	required(t, e)
	_, e = png.Decode(file)
	required(t, e)
	required(t, file.Close())
	if e := run(append(args, "-aa", "2")); e == nil {
		t.Fatal("incompatible cache reused")
	}
	writeTest(t, dir, "output.frames/frame-000000.png", "altered")
	if e := run(args); e == nil {
		t.Fatal("corrupt frame reused")
	}
	if e := run([]string{"render", path, "-o", frame}); e == nil {
		t.Fatal("existing file replaced")
	}
	data, e := os.ReadFile(frame)
	required(t, e)
	if string(data) != "altered" {
		t.Fatal("original file changed")
	}
}
func TestBundledExamples(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "project")
	required(t, extractExamples(dir))
	if extractExamples(dir) == nil {
		t.Fatal("existing project replaced")
	}
	for _, name := range []string{"hello.json", "robot.json", "launch.json", "spin.json"} {
		s, e := readScene(filepath.Join(dir, name))
		required(t, e)
		if len(s.world(0).items) < 1 {
			t.Fatal("empty project", name)
		}
	}
}
