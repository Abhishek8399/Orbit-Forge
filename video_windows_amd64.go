//go:build windows && amd64

package main

import (
	"fmt"
	"image"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// Windows Media Foundation is already on standard Windows 10/11 systems.
// The encoder is owned by one locked OS thread for its entire COM lifetime.
type mediaAPI struct {
	initCOM, uninitCOM, start, stop, newWriter, newType, newBuffer, newSample *syscall.LazyProc
}
type comObject struct{ table *[48]uintptr }
type guid = syscall.GUID

var (
	majorType    = guid{Data1: 0x48eba18e, Data2: 0xf8c9, Data3: 0x4687, Data4: [8]byte{0xbf, 0x11, 0x0a, 0x74, 0xc9, 0xf9, 0x6a, 0x8f}}
	subType      = guid{Data1: 0xf7e34c9a, Data2: 0x42e8, Data3: 0x4714, Data4: [8]byte{0xb7, 0x4b, 0xcb, 0x29, 0xd7, 0x2c, 0x35, 0xe5}}
	frameSize    = guid{Data1: 0x1652c33d, Data2: 0xd6b2, Data3: 0x4012, Data4: [8]byte{0xb8, 0x34, 0x72, 0x03, 0x08, 0x49, 0xa3, 0x7d}}
	frameRate    = guid{Data1: 0xc459a2e8, Data2: 0x3d2c, Data3: 0x4e44, Data4: [8]byte{0xb1, 0x32, 0xfe, 0xe5, 0x15, 0x6c, 0x7b, 0xb0}}
	pixelAspect  = guid{Data1: 0xc6376a1e, Data2: 0x8d0a, Data3: 0x4027, Data4: [8]byte{0xbe, 0x45, 0x6d, 0x9a, 0x0a, 0xd3, 0x9b, 0x6b}}
	interlace    = guid{Data1: 0xe2724bb8, Data2: 0xe676, Data3: 0x4806, Data4: [8]byte{0xb4, 0xb2, 0xa8, 0xd6, 0xef, 0xb4, 0x4c, 0xcd}}
	bitrate      = guid{Data1: 0x20332624, Data2: 0xfb0d, Data3: 0x4d9e, Data4: [8]byte{0xbd, 0x0d, 0xcb, 0xf6, 0x78, 0x6c, 0x10, 0x2e}}
	videoProfile = guid{Data1: 0xad76a80b, Data2: 0x2d5c, Data3: 0x4e0b, Data4: [8]byte{0xb3, 0x75, 0x64, 0xe5, 0x20, 0x13, 0x70, 0x36}}
)

func fourcc(v uint32) guid {
	return guid{Data1: v, Data2: 0, Data3: 0x10, Data4: [8]byte{0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71}}
}
func media() (*mediaAPI, error) {
	var path [1024]uint16
	get := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW")
	n, _, e := get.Call(uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)))
	if n == 0 || n >= uintptr(len(path)) {
		return nil, fmt.Errorf("system directory: %v", e)
	}
	lib := func(name string) *syscall.LazyDLL {
		return syscall.NewLazyDLL(filepath.Join(syscall.UTF16ToString(path[:n]), name))
	}
	ole, mf, rw := lib("ole32.dll"), lib("mfplat.dll"), lib("mfreadwrite.dll")
	a := &mediaAPI{ole.NewProc("CoInitializeEx"), ole.NewProc("CoUninitialize"), mf.NewProc("MFStartup"), mf.NewProc("MFShutdown"), rw.NewProc("MFCreateSinkWriterFromURL"), mf.NewProc("MFCreateMediaType"), mf.NewProc("MFCreateMemoryBuffer"), mf.NewProc("MFCreateSample")}
	for _, f := range []*syscall.LazyProc{a.initCOM, a.uninitCOM, a.start, a.stop, a.newWriter, a.newType, a.newBuffer, a.newSample} {
		if err := f.Find(); err != nil {
			return nil, fmt.Errorf("Windows Media Foundation unavailable, use .frames: %w", err)
		}
	}
	return a, nil
}
func hresult(where string, hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("%s failed with HRESULT 0x%08X", where, uint32(hr))
	}
	return nil
}

//go:uintptrescapes
func call(f *syscall.LazyProc, args ...uintptr) error {
	hr, _, _ := f.Call(args...)
	return hresult(f.Name, hr)
}

//go:uintptrescapes
func (c *comObject) method(i int, name string, args ...uintptr) error {
	params := append([]uintptr{uintptr(unsafe.Pointer(c))}, args...)
	hr, _, _ := syscall.SyscallN(c.table[i], params...)
	runtime.KeepAlive(c)
	return hresult(name, hr)
}
func (c *comObject) release() {
	if c != nil {
		_ = c.method(2, "Release")
	}
}
func (c *comObject) setGUID(k *guid, v guid) error {
	return c.method(24, "SetGUID", uintptr(unsafe.Pointer(k)), uintptr(unsafe.Pointer(&v)))
}
func (c *comObject) set32(k *guid, v int) error {
	return c.method(21, "SetUINT32", uintptr(unsafe.Pointer(k)), uintptr(v))
}
func (c *comObject) pair(k *guid, a, b int) error {
	return c.method(22, "SetUINT64", uintptr(unsafe.Pointer(k)), uintptr(a)<<32|uintptr(b))
}

type mp4Writer struct {
	api                       *mediaAPI
	sink                      *comObject
	stream                    uint32
	audio                     uint32
	width, height, fps, frame int
}

func (v *mp4Writer) configure(output bool) error {
	var m *comObject
	if e := call(v.api.newType, uintptr(unsafe.Pointer(&m))); e != nil {
		return e
	}
	defer m.release()
	format := fourcc(0x3231564e) // NV12
	if output {
		format = fourcc(0x34363248)
	} // H264
	if e := m.setGUID(&majorType, fourcc(0x73646976)); e != nil {
		return e
	}
	if e := m.setGUID(&subType, format); e != nil {
		return e
	}
	if e := m.pair(&frameSize, v.width, v.height); e != nil {
		return e
	}
	if e := m.pair(&frameRate, v.fps, 1); e != nil {
		return e
	}
	if e := m.pair(&pixelAspect, 1, 1); e != nil {
		return e
	}
	if e := m.set32(&interlace, 2); e != nil {
		return e
	}
	if output {
		if e := m.set32(&bitrate, min(180000000, max(2500000, v.width*v.height*v.fps*2/3))); e != nil {
			return e
		}
		if e := m.set32(&videoProfile, 77); e != nil {
			return e
		}
		return v.sink.method(3, "AddStream", uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(&v.stream)))
	}
	return v.sink.method(4, "SetInputMediaType", uintptr(v.stream), uintptr(unsafe.Pointer(m)), 0)
}
func init() {
	openMovie = nativeMovie
	openSoundMovie = func(path string, w, h, fps int) (soundSink, error) { return newMP4(path, w, h, fps, true) }
}
func nativeMovie(path string, w, h, fps int) (movieSink, error) {
	return newMP4(path, w, h, fps, false)
}
func newMP4(path string, w, h, fps int, sound bool) (*mp4Writer, error) {
	api, e := media()
	if e != nil {
		return nil, e
	}
	absolute, e := filepath.Abs(path)
	if e != nil {
		return nil, e
	}
	name, e := syscall.UTF16PtrFromString(absolute)
	if e != nil {
		return nil, e
	}
	runtime.LockOSThread()
	if e = call(api.initCOM, 0, 0); e != nil {
		runtime.UnlockOSThread()
		return nil, e
	}
	if e = call(api.start, 0x20070, 0); e != nil {
		api.uninitCOM.Call()
		runtime.UnlockOSThread()
		return nil, e
	}
	v := &mp4Writer{api: api, width: w, height: h, fps: fps}
	e = call(api.newWriter, uintptr(unsafe.Pointer(name)), 0, 0, uintptr(unsafe.Pointer(&v.sink)))
	if e == nil {
		e = v.configure(true)
	}
	if e == nil {
		e = v.configure(false)
	}
	if e == nil && sound {
		e = v.configureSound(true)
	}
	if e == nil && sound {
		e = v.configureSound(false)
	}
	if e == nil {
		e = v.sink.method(5, "BeginWriting")
	}
	if e != nil {
		v.shutdown()
		return nil, fmt.Errorf("H.264 initialization: %w. Try an even 1280x720 frame at 24 fps or output .frames", e)
	}
	return v, nil
}
func (v *mp4Writer) shutdown() {
	v.sink.release()
	v.api.stop.Call()
	v.api.uninitCOM.Call()
	runtime.UnlockOSThread()
}
func (v *mp4Writer) Close() error { defer v.shutdown(); return v.sink.method(11, "Finalize") }
func (v *mp4Writer) Write(img *image.RGBA) error {
	start := v.frame * 10000000 / v.fps
	end := (v.frame + 1) * 10000000 / v.fps
	err := v.sample(v.stream, v.width*v.height*3/2, start, end, func(b []byte) { nv12(b, img) })
	if err == nil {
		v.frame++
	}
	return err
}
func (v *mp4Writer) WritePCM(pcm []byte, first int) error {
	if len(pcm) == 0 || len(pcm)%4 != 0 || first < 0 {
		return fmt.Errorf("expected interleaved stereo PCM and a nonnegative sample position")
	}
	return v.sample(v.audio, len(pcm), first*10000000/sampleRate, (first+len(pcm)/4)*10000000/sampleRate, func(b []byte) { copy(b, pcm) })
}
func (v *mp4Writer) sample(stream uint32, length, start, end int, fill func([]byte)) error {
	var buf, sample *comObject
	if err := call(v.api.newBuffer, uintptr(length), uintptr(unsafe.Pointer(&buf))); err != nil {
		return err
	}
	defer buf.release()
	var data *byte
	if e := buf.method(3, "Lock", uintptr(unsafe.Pointer(&data)), 0, 0); e != nil {
		return e
	}
	fill(unsafe.Slice(data, length))
	if e := buf.method(4, "Unlock"); e != nil {
		return e
	}
	if e := buf.method(6, "SetCurrentLength", uintptr(length)); e != nil {
		return e
	}
	if e := call(v.api.newSample, uintptr(unsafe.Pointer(&sample))); e != nil {
		return e
	}
	defer sample.release()
	if e := sample.method(42, "AddBuffer", uintptr(unsafe.Pointer(buf))); e != nil {
		return e
	}
	if e := sample.method(36, "SetSampleTime", uintptr(start)); e != nil {
		return e
	}
	if e := sample.method(38, "SetSampleDuration", uintptr(end-start)); e != nil {
		return e
	}
	return v.sink.method(6, "WriteSample", uintptr(stream), uintptr(unsafe.Pointer(sample)))
}

// Convert four adjacent sRGB pixels to four studio-range luminances and
// one interleaved Cb/Cr pair. The encoder expects top-to-bottom NV12.
func nv12(out []byte, img *image.RGBA) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	for y := 0; y < h; y += 2 {
		for x := 0; x < w; x += 2 {
			sr, sg, sb := 0, 0, 0
			for j := 0; j < 2; j++ {
				for i := 0; i < 2; i++ {
					k := (y+j)*img.Stride + (x+i)*4
					r, g, b := int(img.Pix[k]), int(img.Pix[k+1]), int(img.Pix[k+2])
					sr += r
					sg += g
					sb += b
					out[(y+j)*w+x+i] = byte(16 + ((66*r + 129*g + 25*b + 128) >> 8))
				}
			}
			k := w*h + y/2*w + x
			out[k] = byte(128 + ((-38*sr - 74*sg + 112*sb + 512) >> 10))
			out[k+1] = byte(128 + ((112*sr - 94*sg - 18*sb + 512) >> 10))
		}
	}
}
