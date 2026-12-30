package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioRequestBoundaries(t *testing.T) {
	const host = "127.0.0.1:56130"
	h := studioHandler(host, "", nil)
	for _, item := range []struct {
		path, action, body string
		want               int
	}{
		{"/master/start", "master", `{"width":-2}`, 400},
		{"/master/frame", "master", "{}", 409},
		{"/master/finish", "master", "{}", 409},
		{"/ltx/status", "ltx", "{}", 200},
		{"/retake", "retake", `{"version":2,"shots":[]}`, 422},
		{"/ltx/generate", "ltx", `{"program":"custom"}`, 400},
		{"/ltx/generate", "ltx", `{"prompt":"a moving train","seed":3,"width":1024,"height":576,"frames":49,"pipeline":"fast","offload":"cpu"}`, 409},
	} {
		for _, mode := range []string{"ok", "origin", "header", "host"} {
			r := httptest.NewRequest("POST", item.path, strings.NewReader(item.body))
			r.Host = host
			r.Header.Set("Origin", "http://"+host)
			r.Header.Set("X-Orbit-Request", item.action)
			r.Header.Set("Content-Type", "application/json")
			want := item.want
			switch mode {
			case "origin":
				r.Header.Set("Origin", "https://other.example")
				want = 403
			case "header":
				r.Header.Del("X-Orbit-Request")
				want = 403
			case "host":
				r.Host = "other.example"
				want = 403
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != want || w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatalf("%s %s got %d, want %d", mode, item.path, w.Code, want)
			}
		}
	}
}

func TestFrameOrderAndLength(t *testing.T) {
	s := masterService{active: &masterJob{id: "job", done: make(chan struct{}), spec: masterSpec{128, 128, 24, 2}}}
	for _, x := range []struct {
		index string
		want  int
	}{{"1", 409}, {"0", 400}} {
		r := httptest.NewRequest("POST", "/master/frame", bytes.NewReader([]byte("short")))
		r.Header.Set("X-Orbit-Job", "job")
		r.Header.Set("X-Orbit-Frame", x.index)
		w := httptest.NewRecorder()
		s.handle(w, r)
		if w.Code != x.want || s.next != 0 {
			t.Fatal(w.Code, s.next)
		}
	}
}

func TestVoiceStudioContract(t *testing.T) {
	original := profilesClient
	defer func() { profilesClient = original }()
	calls := 0
	profilesClient = &http.Client{Transport: profileRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "127.0.0.1:3900" || r.URL.Scheme != "http" {
			t.Fatal("nonlocal profile request")
		}
		kind, data := "application/json", `{"voices":[{"voice_id":"v_1","name":"Pilot"},{"voice_id":"../x","name":"skip"}]}`
		if r.Method == "POST" {
			if r.URL.RequestURI() != "/elevenlabs/v1/text-to-speech/v_1?output_format=pcm_48000" {
				t.Fatal("unexpected route")
			}
			var body struct {
				Language string                  `json:"language_code"`
				Settings struct{ Speed float64 } `json:"voice_settings"`
			}
			required(t, json.NewDecoder(r.Body).Decode(&body))
			if body.Language != "en" || body.Settings.Speed != 1.05 {
				t.Fatal("unexpected settings")
			}
			kind = "audio/pcm"
			data = strings.Repeat("\x05\x02", 480)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {kind}}, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
	list, e := localProfiles()
	required(t, e)
	if len(list) != 1 || list[0].ID != "v_1" {
		t.Fatal("profile validation")
	}
	line := spokenLine{Text: "Ready", Engine: "voicestudio", Voice: "v_1", Language: "en", Pace: 1.05}
	wav, e := studioVoice(line)
	required(t, e)
	if len(wav) != 1004 || string(wav[:4]) != "RIFF" {
		t.Fatal("invalid WAV")
	}
	line.Voice = "../x"
	if _, e = studioVoice(line); e == nil || calls != 2 {
		t.Fatal("invalid profile accepted")
	}
}

type profileRoundTrip func(*http.Request) (*http.Response, error)

func (f profileRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLTXArguments(t *testing.T) {
	q := ltxShot{Width: 1024, Height: 576, Prompt: "light across water", Pipeline: "detail", Offload: "cpu", Frames: 49, Seed: 42, Image: "guide"}
	args, e := q.args("engine", "job")
	required(t, e)
	text := strings.Join(args, " ")
	for _, token := range []string{"ltx_pipelines.dfr_pipeline", "--detailing-lora", "--image", "--prompt=light across water", filepath.Join("job", "start.png")} {
		if !strings.Contains(text, token) {
			t.Fatal("missing " + token)
		}
	}
	q.Frames = 48
	if _, e = q.args("engine", "job"); e == nil {
		t.Fatal("off-grid length accepted")
	}
	if saveLTXGuide(t.TempDir(), "invalid") == nil {
		t.Fatal("bad guide accepted")
	}
}

func TestCommandAcknowledgments(t *testing.T) {
	s := localShow{}
	open, e := s.call("open_editor", nil)
	required(t, e)
	a := object{"session": open["session"], "op": "select", "base": 0., "value": 0.}
	_, e = s.call("orbit_edit", a)
	required(t, e)
	if _, e = s.call("orbit_edit", a); e == nil {
		t.Fatal("stale base accepted")
	}
	a = object{"session": open["session"], "id": 1., "ok": false}
	_, e = s.call("orbit_ack", a)
	required(t, e)
	status, e := s.call("orbit_status", a)
	required(t, e)
	if status["blocked"] != 1 || len(s.queue) != 1 {
		t.Fatal(status)
	}
	a["ok"] = true
	for i := 0; i < 2; i++ {
		_, e = s.call("orbit_ack", a)
		required(t, e)
	}
	if s.applied != 1 || len(s.queue) != 0 || s.rejected != 0 {
		t.Fatal("bad ack state")
	}
}

func TestCustomRig(t *testing.T) {
	dir := t.TempDir()
	ed, e := compileFilm("films/sky-harbor.json", dir)
	required(t, e)
	if ed.frames != 120 || len(ed.warnings) > 0 {
		t.Fatal(ed.frames, ed.warnings)
	}
	sh := ed.cuts[0].scene
	sh.Objects[len(sh.Objects)-1].Joints["missing"] = []Key{{T: .1}}
	if _, e = compile(sh, dir); e == nil {
		t.Fatal("unknown joint accepted")
	}
}
