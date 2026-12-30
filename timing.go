package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
)

// Inspect the video track, not the container duration (which includes AAC padding).
type mp4Box struct {
	start, end int64
	kind       string
}

func children(r io.ReaderAt, p mp4Box) ([]mp4Box, error) {
	var out []mp4Box
	for off := p.start; off < p.end; {
		var b [16]byte
		if p.end-off < 8 || len(out) >= 65536 {
			return nil, fmt.Errorf("invalid MP4 box list")
		}
		if _, err := r.ReadAt(b[:8], off); err != nil {
			return nil, err
		}
		n, header := int64(binary.BigEndian.Uint32(b[:])), int64(8)
		if n == 1 {
			if _, err := r.ReadAt(b[8:], off+8); err != nil {
				return nil, err
			}
			n = int64(binary.BigEndian.Uint64(b[8:]))
			header = 16
		} else if n == 0 {
			n = p.end - off
		}
		if n < header || n > p.end-off {
			return nil, fmt.Errorf("invalid MP4 box size at %d", off)
		}
		out = append(out, mp4Box{off + header, off + n, string(b[4:8])})
		off += n
	}
	return out, nil
}
func childBox(r io.ReaderAt, p mp4Box, names ...string) (mp4Box, error) {
	for _, name := range names {
		boxes, err := children(r, p)
		if err != nil {
			return p, err
		}
		found := false
		for _, b := range boxes {
			if b.kind == name {
				p = b
				found = true
				break
			}
		}
		if !found {
			return p, fmt.Errorf("missing MP4 %s box", name)
		}
	}
	return p, nil
}
func checkMovie(path string, frames, fps int) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	moov, err := childBox(f, mp4Box{end: info.Size()}, "moov")
	if err != nil {
		return err
	}
	tracks, err := children(f, moov)
	if err != nil {
		return err
	}
	for _, track := range tracks {
		if track.kind != "trak" {
			continue
		}
		md, err := childBox(f, track, "mdia")
		if err != nil {
			return err
		}
		read := func(box mp4Box, n int) ([]byte, error) {
			if box.end-box.start < int64(n) {
				return nil, fmt.Errorf("truncated %s", box.kind)
			}
			b := make([]byte, n)
			_, err := f.ReadAt(b, box.start)
			return b, err
		}
		kind, err := childBox(f, md, "hdlr")
		if err != nil {
			return err
		}
		h, err := read(kind, 12)
		if err != nil {
			return err
		}
		if string(h[8:]) != "vide" {
			continue
		}
		sizes, err := childBox(f, md, "minf", "stbl", "stsz")
		if err != nil {
			return err
		}
		counts, err := read(sizes, 12)
		if err != nil {
			return err
		}
		n := int(binary.BigEndian.Uint32(counts[8:]))
		if n != frames {
			return fmt.Errorf("movie has %d video frames, film needs %d at %d fps. Choose its matching render", n, frames, fps)
		}
		header, err := childBox(f, md, "mdhd")
		if err != nil {
			return err
		}
		timing, err := read(header, 20)
		if err != nil {
			return err
		}
		scale := binary.BigEndian.Uint32(timing[12:])
		length := uint64(binary.BigEndian.Uint32(timing[16:]))
		if timing[0] == 1 {
			timing, err = read(header, 32)
			if err != nil {
				return err
			}
			scale = binary.BigEndian.Uint32(timing[20:])
			length = binary.BigEndian.Uint64(timing[24:])
		}
		if scale == 0 || math.Abs(float64(length)*float64(fps)/float64(scale)-float64(frames)) > .5 {
			return fmt.Errorf("movie timing differs from %d frames at %d fps", frames, fps)
		}
		return nil
	}
	return fmt.Errorf("movie has no video track")
}
