//go:build windows && amd64

package main

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeSound(t *testing.T) {
	if _, e := media(); e != nil {
		t.Skip(e)
	}
	p := filepath.Join(t.TempDir(), "sound.mp4")
	sink, e := openSoundMovie(p, 320, 180, 24)
	required(t, e)
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	a, e := foley(soundEvent{Kind: "door"})
	required(t, e)
	for i := 0; i < 24; i++ {
		required(t, sink.Write(img))
		required(t, sink.WritePCM(mixAudio([]take{a}, i*2000, (i+1)*2000, ""), i*2000))
	}
	required(t, sink.Close())
	data, e := os.ReadFile(p)
	required(t, e)
	for _, id := range []string{"avc1", "mp4a", "mdat", "moov"} {
		if !bytes.Contains(data, []byte(id)) {
			t.Fatalf("missing %s", id)
		}
	}
}
