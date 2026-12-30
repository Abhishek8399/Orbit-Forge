package main

import (
	"bytes"
	"encoding/base64"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVoiceServerBoundary(t *testing.T) {
	const host = "127.0.0.1:51328"
	page := filepath.Join(t.TempDir(), "studio.html")
	required(t, os.WriteFile(page, []byte("studio"), 0600))
	count := 0
	h := studioHandler(host, page, func(line spokenLine) ([]byte, error) {
		count++
		if line.Text != "hello" {
			t.Fatal("unexpected line")
		}
		return []byte("RIFF audio"), nil
	})
	for _, tc := range []struct {
		method, path, authority, origin, body string
		want                                  int
	}{
		{"GET", "/", host, "", "", 200},
		{"GET", "/studio_local.go", host, "", "", 404},
		{"GET", "/", "example.com", "", "", 403},
		{"POST", "/voice", host, "https://other.example", "{}", 403},
		{"POST", "/voice", host, "http://" + host, `{"text":"hello","file":"other.wav"}`, 400},
		{"POST", "/voice", host, "http://" + host, "{}{}", 400},
		{"POST", "/voice", host, "http://" + host, strings.Repeat(" ", 8193) + "{}", 400},
		{"POST", "/voice", host, "http://" + host, `{"text":"hello"}`, 200},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Host = tc.authority
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Orbit-Request", "voice")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want || rec.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("%s %s returned %d", tc.method, tc.path, rec.Code)
		}
	}
	if count != 1 {
		t.Fatalf("worker invoked %d times", count)
	}
	if _, err := studioVoice(spokenLine{Text: "hello", Voice: "unknown"}); err == nil {
		t.Fatal("unknown voice accepted")
	}
}

func TestEditorLayers(t *testing.T) {
	if editorCLI([]string{"-layers", "-o", "unused.html"}) == nil {
		t.Fatal("missing film accepted")
	}
	file := filepath.Join(t.TempDir(), "shot.json")
	required(t, os.WriteFile(file, []byte(`{"version":2,"width":320,"height":180,"fps":24,"detail":12,"shots":[{"id":"A","seconds":1,"objects":[{"shape":"box"}],"effects":[{"kind":"step","at":0.15}]}]}`), 0600))
	data, err := projectData(file, t.TempDir(), true)
	required(t, err)
	layers := data["layers"].(object)
	shots := layers["shots"].([]object)
	model, err := base64.StdEncoding.DecodeString(shots[0]["model"].(string))
	required(t, err)
	if string(model[:4]) != "glTF" || shots[0]["frames"] != 24 {
		t.Fatal("invalid shot")
	}
	for _, k := range []string{"voice", "effects"} {
		wav, err := base64.StdEncoding.DecodeString(layers[k].(string))
		required(t, err)
		if !bytes.HasPrefix(wav, []byte("RIFF")) || len(wav) != 44+4*sampleRate || (peakPCM(wav[44:]) > 0) != (k == "effects") {
			t.Fatal(k, "bad stem")
		}
	}
	ed := editList{film: Film{FPS: 24}, frames: 24 * 600}
	if _, err := ed.productionLayers(); err == nil {
		t.Fatal("oversized layer package accepted")
	}
}
