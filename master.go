package main

import (
	"encoding/json"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// The editor supplies evaluated RGBA frames and stereo PCM, never filenames
// or commands. A single goroutine owns the encoder and its COM thread.
type masterSpec struct{ Width, Height, FPS, Frames int }
type frameRequest struct {
	pixels []byte
	result chan error
}
type masterJob struct {
	spec     masterSpec
	id, path string
	input    chan frameRequest
	stop     chan struct{}
	done     chan struct{}
}
type masterService struct {
	mu     sync.Mutex
	active *masterJob
	next   int
}

func (j *masterJob) run(ready chan error) {
	defer close(j.done)
	defer os.Remove(filepath.Dir(j.path))
	defer os.Remove(j.path)
	s := j.spec
	m, err := openSoundMovie(j.path, s.Width, s.Height, s.FPS)
	ready <- err
	if err != nil {
		return
	}
	defer func() {
		if m != nil {
			m.Close()
		}
	}()
	timer := time.NewTimer(2 * time.Minute)
	defer timer.Stop()
	for i := 0; i <= s.Frames; i++ {
		select {
		case <-j.stop:
			return
		case <-timer.C:
			return
		case req := <-j.input:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(2 * time.Minute)
			if i == s.Frames {
				err = m.Close()
				m = nil
				if err == nil {
					err = checkMovie(j.path, s.Frames, s.FPS)
				}
				req.result <- err
				// Keep the completed movie available until the response is copied.
				<-j.stop
				return
			}
			split := 4 * s.Width * s.Height
			img := &image.RGBA{Pix: req.pixels[:split], Stride: s.Width * 4, Rect: image.Rect(0, 0, s.Width, s.Height)}
			err = m.Write(img)
			if err == nil {
				err = m.WritePCM(req.pixels[split:], sampleAt(i, s.FPS))
			}
			req.result <- err
			if err != nil {
				return
			}
		}
	}
}
func (s *masterService) begin(w http.ResponseWriter, r *http.Request) error {
	if openSoundMovie == nil {
		return fmt.Errorf("native MP4 requires Windows x64 with Media Foundation")
	}
	if s.active != nil {
		return fmt.Errorf("an export is already running")
	}
	var spec masterSpec
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	d.DisallowUnknownFields()
	if d.Decode(&spec) != nil || d.Decode(new(any)) != io.EOF || spec.Width < 64 || spec.Height < 64 || spec.Width > 4096 || spec.Height > 4096 || spec.Width%2 != 0 || spec.Height%2 != 0 || spec.Width*spec.Height > 3840*2160 || spec.FPS < 1 || spec.FPS > 120 || spec.Frames < 1 || spec.Frames > spec.FPS*14400 {
		return fmt.Errorf("invalid even dimensions, frame rate or length for native MP4")
	}
	id, err := newID()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "orbit-master-")
	if err != nil {
		return err
	}
	j := &masterJob{spec, id, filepath.Join(dir, "master.mp4"), make(chan frameRequest), make(chan struct{}), make(chan struct{})}
	ready := make(chan error)
	go j.run(ready)
	if e := <-ready; e != nil {
		return e
	}
	s.active = j
	s.next = 0
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(object{"job": id})
}
func (s *masterService) handle(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active != nil {
		select {
		case <-s.active.done:
			s.active = nil
		default:
		}
	}
	if r.URL.Path == "/master/start" {
		if e := s.begin(w, r); e != nil {
			http.Error(w, e.Error(), 400)
		}
		return
	}
	j := s.active
	if j == nil || r.Header.Get("X-Orbit-Job") != j.id {
		http.Error(w, "export expired", 409)
		return
	}
	stop := func() { close(j.stop); s.active = nil }
	if r.URL.Path == "/master/cancel" {
		stop()
		w.WriteHeader(204)
		return
	}
	finish := r.URL.Path == "/master/finish"
	if finish != (s.next == j.spec.Frames) || !finish && r.URL.Path != "/master/frame" {
		http.Error(w, "unexpected export phase", 409)
		return
	}
	req := frameRequest{result: make(chan error, 1)}
	if !finish {
		i, e := strconv.Atoi(r.Header.Get("X-Orbit-Frame"))
		if e != nil || i != s.next {
			http.Error(w, "unexpected frame number", 409)
			return
		}
		n := int64(4 * (j.spec.Width*j.spec.Height + sampleAt(i+1, j.spec.FPS) - sampleAt(i, j.spec.FPS)))
		if r.ContentLength != n {
			http.Error(w, "unexpected frame length", 400)
			return
		}
		req.pixels = make([]byte, n)
		if _, e = io.ReadFull(r.Body, req.pixels); e != nil {
			http.Error(w, "incomplete frame", 400)
			return
		}
	}
	select {
	case j.input <- req:
	case <-j.done:
		s.active = nil
		http.Error(w, "export timed out", 409)
		return
	}
	if err := <-req.result; err != nil {
		stop()
		http.Error(w, err.Error(), 422)
		return
	}
	if !finish {
		s.next++
		w.WriteHeader(204)
		return
	}
	defer stop()
	f, err := os.Open(j.path)
	if err != nil {
		http.Error(w, "completed movie unavailable", 500)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("X-Orbit-Frames", strconv.Itoa(s.next))
	http.ServeContent(w, r, "orbit-master.mp4", time.Time{}, f)
}
