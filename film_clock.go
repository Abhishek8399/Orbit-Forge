package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
)

// Media Foundation's H.264 sample table can start composition one frame
// after timestamp zero. AAC can end on a padded packet. Bound playback with
// ISO BMFF edit lists, keeping the encoded samples and chunk offsets intact.
// Only work on the private, newly finalized film, before publish renames it.
func alignFilmClock(path string, frames, fps int) (err error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	moov, err := childBox(f, mp4Box{end: info.Size()}, "moov")
	if err != nil {
		return err
	}
	if moov.end != info.Size() || moov.end-moov.start > 64<<20 || moov.start < 8 {
		return fmt.Errorf("expected a trailing Media Foundation movie header")
	}
	raw := make([]byte, moov.end-moov.start+8)
	if _, err = f.ReadAt(raw, moov.start-8); err != nil {
		return err
	}
	header, err := filmHeader(raw, frames, fps)
	if err != nil {
		return err
	}
	_, err = f.WriteAt(header, moov.start-8)
	return err
}

func filmHeader(raw []byte, frames, fps int) ([]byte, error) {
	be := binary.BigEndian
	if len(raw) < 8 || int(be.Uint32(raw)) != len(raw) || string(raw[4:8]) != "moov" || fps <= 0 || frames <= 0 {
		return nil, fmt.Errorf("invalid movie header or film clock")
	}
	r := bytes.NewReader(raw)
	root := mp4Box{start: 8, end: int64(len(raw))}
	mv, err := childBox(r, root, "mvhd")
	if err != nil || mv.end-mv.start < 20 || raw[mv.start] != 0 {
		return nil, fmt.Errorf("expected v0 movie header")
	}
	scale := be.Uint32(raw[mv.start+12:])
	ticks := math.Round(float64(frames) * float64(scale) / float64(fps))
	if ticks < 1 || ticks > math.MaxUint32 {
		return nil, fmt.Errorf("invalid movie timescale")
	}
	length := uint32(ticks)
	boxes, err := children(r, root)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 8, len(raw)+72)
	copy(out, raw[:8])
	for _, box := range boxes {
		start := box.start - 8
		if int64(be.Uint32(raw[start:])) != box.end-start {
			return nil, fmt.Errorf("unexpected extended movie box")
		}
		if box.kind != "trak" {
			at := len(out)
			out = append(out, raw[start:box.end]...)
			if box.kind == "mvhd" {
				be.PutUint32(out[at+24:], length)
			}
			continue
		}
		tk, err := childBox(r, box, "tkhd")
		if err != nil || tk.end-tk.start < 24 || raw[tk.start] != 0 {
			return nil, fmt.Errorf("expected v0 track header")
		}
		if _, err = childBox(r, box, "edts"); err == nil {
			return nil, fmt.Errorf("unexpected preexisting film edit")
		}
		var first uint32
		table, err := childBox(r, box, "mdia", "minf", "stbl")
		if err != nil {
			return nil, err
		}
		if ct, e := childBox(r, table, "ctts"); e == nil {
			if ct.end-ct.start < 16 || raw[ct.start] != 0 || be.Uint32(raw[ct.start+4:]) == 0 {
				return nil, fmt.Errorf("invalid composition offsets")
			}
			// The first sample is the initial keyframe of our own closed GOP.
			first = be.Uint32(raw[ct.start+12:])
			if first > math.MaxInt32 {
				return nil, fmt.Errorf("invalid first composition time")
			}
		}
		at := int64(len(out))
		out = append(out, raw[start:tk.end]...)
		be.PutUint32(out[at+tk.start-start+20:], length)
		// edts > elst: one edit at rate 1, length in movie ticks, start in media ticks.
		for _, u := range []uint32{36, 0x65647473, 28, 0x656c7374, 0, 1, length, first, 0x10000} {
			out = be.AppendUint32(out, u)
		}
		out = append(out, raw[tk.end:box.end]...)
		be.PutUint32(out[at:], uint32(int64(len(out))-at))
	}
	be.PutUint32(out, uint32(len(out)))
	return out, nil
}
