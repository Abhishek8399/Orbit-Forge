package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// The interactive voice interface deliberately has no file, program or URL fields.
type spokenLine struct {
	Text, Voice, Emotion, Mastering, Engine, Language string
	Pace                                              float64
}

func studioVoice(line spokenLine) ([]byte, error) {
	if line.Engine == "voicestudio" {
		return localProfileSpeech(line)
	}
	if line.Engine != "" && line.Engine != "builtin" {
		return nil, fmt.Errorf("unknown speech engine")
	}
	q, err := speechRequest(Actor{}, Line{Mastering: line.Mastering, Language: line.Language, Text: line.Text, Voice: line.Voice, Emotion: line.Emotion, Pace: line.Pace}, nil)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "orbit-line-")
	if err != nil {
		return nil, err
	}
	defer os.Remove(dir)
	paths, err := batchVoice([]request{q}, dir)
	if err != nil {
		return nil, err
	}
	path := paths[digest(q)]
	defer os.Remove(path)
	if _, err := readTake(path); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func studioHandler(host, file string, synth func(spokenLine) ([]byte, error)) http.Handler {
	gate := make(chan struct{}, 1)
	var masters masterService
	videoGate := make(chan struct{}, 1)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		if r.Host != host {
			http.Error(w, "Local Studio only", http.StatusForbidden)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline' 'wasm-unsafe-eval'; style-src 'unsafe-inline'; media-src blob:; connect-src 'self' blob:; img-src blob: data:; worker-src blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
			http.ServeFile(w, r, file)
			return
		}
		if r.Method == "POST" && r.URL.Path == "/retake" {
			if r.Header.Get("Origin") != "http://"+host || r.Header.Get("X-Orbit-Request") != "retake" || r.Header.Get("Content-Type") != "application/json" {
				http.Error(w, "Expected an in-app retake", http.StatusForbidden)
				return
			}
			serveRetake(w, r, videoGate)
			return
		}
		if r.Method == "POST" && (r.URL.Path == "/ltx/status" || r.URL.Path == "/ltx/generate") {
			if r.Header.Get("Origin") != "http://"+host || r.Header.Get("X-Orbit-Request") != "ltx" || r.Header.Get("Content-Type") != "application/json" {
				http.Error(w, "Expected an in-app video request", http.StatusForbidden)
				return
			}
			serveLTX(w, r, videoGate)
			return
		}
		if r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/master/") {
			if r.Header.Get("Origin") != "http://"+host || r.Header.Get("X-Orbit-Request") != "master" {
				http.Error(w, "Expected an in-app export", http.StatusForbidden)
				return
			}
			masters.handle(w, r)
			return
		}
		if r.Method != "POST" || (r.URL.Path != "/voice" && r.URL.Path != "/voice/profiles") {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Origin") != "http://"+host || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-Orbit-Request") != "voice" {
			http.Error(w, "Expected an in-app voice request", http.StatusForbidden)
			return
		}
		var line spokenLine
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		d.DisallowUnknownFields()
		if d.Decode(&line) != nil || d.Decode(new(any)) != io.EOF {
			http.Error(w, "Expected one short voice line", http.StatusBadRequest)
			return
		}
		select {
		case gate <- struct{}{}:
			defer func() { <-gate }()
		default:
			http.Error(w, "Studio is generating a line. Try again shortly.", http.StatusTooManyRequests)
			return
		}
		if r.URL.Path == "/voice/profiles" {
			voices, err := localProfiles()
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if err = json.NewEncoder(w).Encode(voices); err != nil {
				return
			}
			return
		}
		pcm, err := synth(line)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		http.ServeContent(w, r, "voice.wav", time.Time{}, bytes.NewReader(pcm))
	})
}

func studioCLI(args []string) error {
	if len(args) > 1 || len(args) == 1 && args[0] != "-no-open" {
		return fmt.Errorf("use studio [-no-open]")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	file := filepath.Join(filepath.Dir(exe), "Orbit-Studio.html")
	if st, e := os.Lstat(file); e != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("keep Orbit-Studio.html beside the program")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	host := listener.Addr().String()
	url := "http://" + host + "/"
	fmt.Println("Orbit Forge Studio", url)
	fmt.Println("Leave this window open for offline speech. Press Ctrl+C to stop Studio.")
	if runtime.GOOS == "windows" && len(args) == 0 {
		if err := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start(); err != nil {
			fmt.Fprintln(os.Stderr, "Open the printed address in your browser.", err)
		}
	}
	server := http.Server{Handler: studioHandler(host, file, studioVoice), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	return server.Serve(listener)
}
