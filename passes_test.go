package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPasses(t *testing.T) {
	s := sceneFor(t, "spin")
	opt := Options{Width: 96, Height: 96, AA: 2, AO: true}
	for _, pass := range []string{"cutout", "normal", "mask", "depth"} {
		opt.Pass = pass
		img, err := s.render(.1, opt)
		required(t, err)
		mid := img.RGBAAt(48, 48)
		corner := img.RGBAAt(0, 0)
		switch pass {
		case "cutout":
			if mid.A != 255 || corner.A != 0 {
				t.Fatal("incorrect background removal")
			}
		case "depth":
			if mid.R == 0 || mid.R >= 255 || mid.R != mid.G || corner.R != 0 {
				t.Fatal("incorrect depth")
			}
		case "normal":
			if mid.B < 175 || corner.G != 0 {
				t.Fatal("incorrect world-space normal")
			}
		case "mask":
			if mid.R != 255 || mid.G != 255 || corner.R != 0 {
				t.Fatal("incorrect matte")
			}
		}
	}
}
func TestEncodeSequence(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "bounce.frames")
	required(t, run([]string{"render", "examples/spin.json", "-o", dest, "-size", "320x180", "-to", "0.18"}))
	path := filepath.Join(dest, "frame-000000.png")
	if _, err := verifiedPNG(path, 321, 180); err == nil {
		t.Fatal("incompatible dimensions accepted")
	}
	if openMovie != nil {
		required(t, run([]string{"encode", dest, "-o", filepath.Join(dir, "assembled.mp4")}))
	}
	required(t, os.WriteFile(path, []byte("changed"), 0644))
	if _, e := verifiedPNG(path, 320, 180); e == nil {
		t.Fatal("modified frame accepted")
	}
}
