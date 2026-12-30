package main

import (
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

func movie(path string, w, h, fps, frames int, get func(int) (*image.RGBA, error)) error {
	if openMovie == nil {
		return fmt.Errorf("native H.264 needs Windows x64 with Media Foundation, use .frames on this platform")
	}
	if w%2 != 0 || h%2 != 0 {
		return fmt.Errorf("H.264 needs even dimensions")
	}
	sink, e := openMovie(path, w, h, fps)
	if e != nil {
		return e
	}
	for i := 0; i < frames; i++ {
		img, err := get(i)
		if err == nil {
			err = sink.Write(img)
		}
		if err != nil {
			_ = sink.Close()
			return fmt.Errorf("frame %d: %w", i, err)
		}
	}
	return sink.Close()
}

func verifiedPNG(path string, w, h int) (*image.RGBA, error) {
	sum, e := checksum(path)
	if e != nil {
		return nil, e
	}
	saved, e := os.ReadFile(path + ".sha256")
	if e != nil || strings.TrimSpace(string(saved)) != sum {
		return nil, fmt.Errorf("PNG differs from recorded frame")
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	cfg, e := png.DecodeConfig(f)
	if e != nil {
		return nil, e
	}
	if cfg.Width != w || cfg.Height != h {
		return nil, fmt.Errorf("frame dimensions do not match manifest")
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}
	src, e := png.Decode(f)
	if e != nil {
		return nil, e
	}
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Src)
	return dst, nil
}

func encodeSequence(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: orbitforge encode DIR.frames -o clip.mp4")
	}
	fs := flag.NewFlagSet("encode", flag.ContinueOnError)
	out := fs.String("o", "", "new MP4 output")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 || !strings.EqualFold(filepath.Ext(*out), ".mp4") {
		return fmt.Errorf("use -o NEWFILE.mp4")
	}
	dir := args[0]
	raw, e := os.ReadFile(filepath.Join(dir, "render.sha256"))
	if e != nil {
		return e
	}
	var digest, pass string
	var w, h, fps, count int
	if _, err := fmt.Sscan(string(raw), &digest, &w, &h, &fps, &count, &pass); err != nil || len(digest) != 64 || fps < 1 || fps > 240 || count < 1 || count > fps*86400 {
		return fmt.Errorf("invalid sequence manifest")
	}
	if pass != "beauty" {
		return fmt.Errorf("only beauty sequences can be encoded directly. Preserve auxiliary passes as PNG")
	}
	if err := (Options{Width: w, Height: h, AA: 1}).validate(); err != nil {
		return err
	}
	err := publish(*out, func(tmp string) error {
		return movie(tmp, w, h, fps, count, func(i int) (*image.RGBA, error) {
			return verifiedPNG(filepath.Join(dir, fmt.Sprintf("frame-%06d.png", i)), w, h)
		})
	})
	if err != nil {
		return err
	}
	return report(map[string]any{"ok": true, "frames": count, "output": *out, "fps": fps})
}
