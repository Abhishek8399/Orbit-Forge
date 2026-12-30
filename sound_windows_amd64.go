//go:build windows && amd64

package main

import "unsafe"

// MF audio attributes from mfapi.h. The encoder consumes interleaved 48 kHz
// stereo 16-bit PCM and writes AAC-LC in the same MP4 as the H.264 stream.
func (v *mp4Writer) configureSound(output bool) error {
	var m *comObject
	if err := call(v.api.newType, uintptr(unsafe.Pointer(&m))); err != nil {
		return err
	}
	defer m.release()
	format, rate, align := uint32(1), sampleRate*4, 4
	if output {
		format, rate, align = 0x1610, 20000, 1
	}
	if err := m.setGUID(&majorType, fourcc(0x73647561)); err != nil {
		return err
	}
	if err := m.setGUID(&subType, fourcc(format)); err != nil {
		return err
	}
	for _, a := range []struct {
		key guid
		val int
	}{
		{guid{Data1: 0x37e48bf5, Data2: 0x645e, Data3: 0x4c5b, Data4: [8]byte{0x89, 0xde, 0xad, 0xa9, 0xe2, 0x9b, 0x69, 0x6a}}, 2},
		{guid{Data1: 0x5faeeae7, Data2: 0x0290, Data3: 0x4c31, Data4: [8]byte{0x9e, 0x8a, 0xc5, 0x34, 0xf6, 0x8d, 0x9d, 0xba}}, sampleRate},
		{guid{Data1: 0xf2deb57f, Data2: 0x40fa, Data3: 0x4764, Data4: [8]byte{0xaa, 0x33, 0xed, 0x4f, 0x2d, 0x1f, 0xf6, 0x69}}, 16},
		{guid{Data1: 0x1aab75c8, Data2: 0xcfef, Data3: 0x451c, Data4: [8]byte{0xab, 0x95, 0xac, 0x03, 0x4b, 0x8e, 0x17, 0x31}}, rate},
		{guid{Data1: 0x322de230, Data2: 0x9eeb, Data3: 0x43bd, Data4: [8]byte{0xab, 0x7a, 0xff, 0x41, 0x22, 0x51, 0x54, 0x1d}}, align},
	} {
		if err := m.set32(&a.key, a.val); err != nil {
			return err
		}
	}
	if output {
		return v.sink.method(3, "Add AAC stream", uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(&v.audio)))
	}
	return v.sink.method(4, "Set PCM input", uintptr(v.audio), uintptr(unsafe.Pointer(m)), 0)
}
