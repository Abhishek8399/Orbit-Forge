//go:build windows && amd64

package main

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"
)

func TestNV12BlackAndWhite(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var dst [6]byte
	nv12(dst[:], img)
	if dst != [6]byte{16, 16, 16, 16, 128, 128} {
		t.Fatal(dst)
	}
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	nv12(dst[:], img)
	if dst != [6]byte{235, 235, 235, 235, 128, 128} {
		t.Fatal(dst)
	}
}
func TestNativeH264(t *testing.T) {
	if _, e := media(); e != nil {
		t.Skipf("Windows media components unavailable: %v", e)
	}
	out := filepath.Join(t.TempDir(), "clip.mp4")
	required(t, run([]string{"render", "examples/spin.json", "-size", "320x180", "-to", "0.17", "-o", out}))
	data, e := os.ReadFile(out)
	required(t, e)
	for _, chunk := range []string{"ftyp", "moov", "mdat", "avc1"} {
		if !bytes.Contains(data, []byte(chunk)) {
			t.Fatal("missing MP4 element", chunk)
		}
	}
}
