package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestNativeCharacterPresentationClock(t *testing.T) {
	be := binary.BigEndian
	box := func(kind string, body ...[]byte) []byte {
		data := append(make([]byte, 4), kind...)
		for _, a := range body {
			data = append(data, a...)
		}
		be.PutUint32(data, uint32(len(data)))
		return data
	}
	mv := make([]byte, 24)
	be.PutUint32(mv[12:], 48000)
	be.PutUint32(mv[16:], 240640)
	trak := func(first uint32) []byte {
		ct := make([]byte, 16)
		be.PutUint32(ct[4:], 1)
		be.PutUint32(ct[8:], 120)
		be.PutUint32(ct[12:], first)
		return box("trak", box("tkhd", make([]byte, 24)), box("mdia", box("minf", box("stbl", box("ctts", ct)))))
	}
	raw := box("moov", box("mvhd", mv), trak(1000), trak(0))
	data, e := filmHeader(raw, 120, 24)
	required(t, e)
	r := bytes.NewReader(data)
	root, e := childBox(r, mp4Box{end: int64(len(data))}, "moov")
	required(t, e)
	tracks, e := children(r, root)
	required(t, e)
	if len(tracks) != 3 || be.Uint32(data[tracks[0].start+16:]) != 240000 {
		t.Fatal("wrong movie duration")
	}
	for i, offset := range []uint32{1000, 0} {
		track := tracks[i+1]
		tk, e := childBox(r, track, "tkhd")
		required(t, e)
		edit, e := childBox(r, track, "edts", "elst")
		required(t, e)
		if be.Uint32(data[tk.start+20:]) != 240000 || be.Uint32(data[edit.start+8:]) != 240000 || be.Uint32(data[edit.start+12:]) != offset {
			t.Fatal("incorrect edit", i)
		}
	}
	if _, e = filmHeader(data, 120, 24); e == nil {
		t.Fatal("nested edits accepted")
	}
	if _, e = filmHeader(raw[:len(raw)-1], 120, 24); e == nil {
		t.Fatal("truncated header accepted")
	}
}
