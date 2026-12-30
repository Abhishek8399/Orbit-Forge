package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShotClockAndSound(t *testing.T) {
	for _, fps := range []int{24, 25, 29, 30, 59, 60, 120} {
		total := 0
		for i := 0; i < 600*fps; i++ {
			n := sampleAt(i+1, fps) - sampleAt(i, fps)
			if math.Abs(float64(n)-48000/float64(fps)) >= 1 {
				t.Fatal("rounding drift")
			}
			total += n
		}
		if total != 28800000 {
			t.Fatal(fps, total)
		}
	}
	a, e := foley(soundEvent{Kind: "step", At: .125, Pan: -1})
	required(t, e)
	got := mixAudio([]take{a}, 0, sampleRate, "effects")
	if peakPCM(got[:6000*4]) != 0 || peakPCM(got) == 0 || peakPCM(got) > .999 {
		t.Fatal("incorrect mix or silence")
	}
	for i := 0; i < len(got); i += 4 {
		if binary.LittleEndian.Uint16(got[i+2:]) != 0 {
			t.Fatal("pan leaked")
		}
	}
	if peakPCM(mixAudio([]take{a}, 0, sampleRate, "voice")) != 0 {
		t.Fatal("effects leaked into voice")
	}
	if a.mouth(.01) != 0 || a.mouth(.135) == 0 {
		t.Fatal("incorrect envelope")
	}
	if _, err := foley(soundEvent{Kind: "invalid"}); err == nil {
		t.Fatal("unknown effect accepted")
	}
}
func TestHindiAndBilingual(t *testing.T) {
	q, e := speechRequest(Actor{Voice: "hf_beta"}, Line{Text: "namaste Neha, 08:15 पर ₹1,500 और ४ किताबें।", Emotion: "warm"}, map[string]string{"Neha": "नेहा"})
	required(t, e)
	if q.Spoken != "नमस्ते नेहा, 08 बजकर 15 मिनट पर 1500 रुपये और 4 किताबें।" || q.Language != "hi" || q.Pace >= 1 {
		t.Fatal(q)
	}
	q, e = speechRequest(Actor{Voice: "am_echo"}, Line{Text: "Main Street", Spoken: "Main Road"}, nil)
	required(t, e)
	if q.Language != "en" || q.Spoken != "Main Road" {
		t.Fatal(q)
	}
	for _, l := range []Line{{Voice: "unauthorized", Text: "x"}, {Emotion: "missing", Text: "x"}, {Pace: 120, Text: "x"}, {Pitch: 10, Text: "x"}, {Text: ""}} {
		if _, e := speechRequest(Actor{}, l, nil); e == nil {
			t.Fatal("invalid line accepted", l)
		}
	}
}
func TestLegContactAndCues(t *testing.T) {
	o := Object{Seat: "chair", Action: "stand", Cues: []Cue{{.1, "sit", "happy"}, {1.5, "wave", ""}, {2.1, "stand", "sad"}}}
	for i := 0; i <= 360; i++ {
		now := float64(i) / 120
		b := bodyAt(o, now)
		if b.pelvis.Y-hipRadius < seatTop-1e-7 {
			t.Fatal("seat penetration", now)
		}
		if now > 1 && now < 2.1 && math.Abs(b.pelvis.Y-hipRadius-seatTop) > 1e-7 {
			t.Fatal("lost contact", now)
		}
		for _, f := range []V{b.left, b.right} {
			if f.Y != ankleHeight || f.Z != .41 {
				t.Fatal("foot slip", now)
			}
			h := b.pelvis.add(V{f.X, 0, 0})
			k, ok := knee(h, f)
			if !ok || math.Abs(h.sub(k).length()-legLength) > 1e-6 || math.Abs(k.sub(f).length()-legLength) > 1e-6 {
				t.Fatal("disconnected leg", now)
			}
		}
	}
	o = Object{Action: "run", Travel: 3.1, Until: 1.4}
	required(t, validHuman(o, 2))
	b := bodyAt(o, 1.4)
	if math.Abs(b.left.Z-3.1)+math.Abs(b.right.Z-3.1) > 1e-6 {
		t.Fatal("missed travel target", b)
	}
	prior := bodyAt(o, 0)
	for i := 1; i <= 168; i++ {
		now := bodyAt(o, float64(i)/120)
		if math.Abs(now.left.Z-prior.left.Z) > 1e-8 && math.Abs(now.right.Z-prior.right.Z) > 1e-8 {
			t.Fatal("both feet slid", i)
		}
		prior = now
	}
	if _, ok := knee(V{}, V{0, -2, 0}); ok {
		t.Fatal("impossible target accepted")
	}
}
func TestSeatBinding(t *testing.T) {
	scene := Scene{Detail: 12, Objects: []Object{{ID: "c", Shape: "chair", Pos: V{1, 0, 2}, Rot: V{0, 35, 0}}, {ID: "p", Shape: "person", Seat: "c"}}}
	s, e := compile(scene, ".")
	required(t, e)
	if s.Objects[1].Pos != scene.Objects[0].Pos || s.Objects[1].Rot.Y != 35 {
		t.Fatal("unbound seat")
	}
	if scene.Objects[1].Pos != (V{}) {
		t.Fatal("mutated author input")
	}
	scene.Objects = append(scene.Objects, Object{ID: "q", Shape: "person", Seat: "c"})
	if _, e := compile(scene, "."); e == nil || !strings.Contains(e.Error(), "occupied") {
		t.Fatal(e)
	}
	scene.Objects[2].Seat = "missing"
	if _, e := compile(scene, "."); e == nil {
		t.Fatal("accepted missing seat")
	}
	scene.Objects = scene.Objects[:2]
	scene.Objects[0].Scale = &one
	if _, e := compile(scene, "."); e == nil {
		t.Fatal("scaled seat must be explicit")
	}
}
func TestFilmCompileReviewAndCache(t *testing.T) {
	dir := t.TempDir()
	pcm := make([]int16, 12000)
	pcm[500] = 28000
	wav := filepath.Join(dir, "take.wav")
	required(t, saveTake(wav, pcm))
	v, e := readTake(wav)
	required(t, e)
	if v[500] != pcm[500] || len(v) != 12000 {
		t.Fatal("bad wav")
	}
	src := `{"version":2,"fps":29,"width":128,"height":72,"detail":12,"cast":{"m":{}},"sets":{"c":{"objects":[{"shape":"chair","id":"seat"}]}},"shots":[{"id":"q1","set":"c","people":[{"id":"m","seat":"seat"}],"dialogue":[{"speaker":"m","wav":"take.wav","at":0.25,"text":"हाँ"}]},{"id":"q2","objects":[{"shape":"sphere"}],"seconds":1}]}`
	path := writeTest(t, dir, "film.json", src)
	ed, e := compileFilm(path, dir)
	required(t, e)
	if ed.frames != 58 || !strings.Contains(ed.subtitles(), "00:00:00,250 --> 00:00:00,500\nहाँ") {
		t.Fatal(ed.frames, ed.subtitles())
	}
	if e := ed.approve(dir, ed.revision); e == nil {
		t.Fatal("no preview yet")
	}
	movie := writeTest(t, dir, "first.mp4", "preview-fixture")
	required(t, ed.record(dir, movie))
	required(t, ed.approve(dir, ed.revision))
	writeTest(t, dir, "first.mp4", "changed")
	if ed.approve(dir, ed.revision) == nil {
		t.Fatal("changed preview permitted")
	}
	writeTest(t, dir, "film.json", strings.Replace(src, `"sphere"`, `"box"`, 1))
	revised, e := compileFilm(path, dir)
	required(t, e)
	if ed.cuts[0].key != revised.cuts[0].key || ed.cuts[1].key == revised.cuts[1].key || ed.revision == revised.revision {
		t.Fatal("incorrect per-shot invalidation")
	}
	out := filepath.Join(dir, "stems")
	required(t, ed.audioDir(out))
	b, e := os.ReadFile(filepath.Join(out, "mix.wav"))
	required(t, e)
	if len(b) != 44+sampleRate*2*4 || peakPCM(b[44:]) <= 0 {
		t.Fatal(len(b))
	}
	if ed.audioDir(out) == nil {
		t.Fatal("overwrote output")
	}
	p, e := newPass(128, 72, "cpu", 1)
	required(t, e)
	s, e := compile(ed.cuts[1].scene, dir)
	required(t, e)
	img, hit, e := p.cached(s, dir, 0)
	required(t, e)
	if hit {
		t.Fatal("cold cache hit")
	}
	again, hit, e := p.cached(s, dir, 0)
	required(t, e)
	if !hit || !bytes.Equal(img.Pix, again.Pix) {
		t.Fatal("bad resume")
	}
	writeTest(t, dir, "000000.png", "bad")
	if _, _, e = p.cached(s, dir, 0); e == nil {
		t.Fatal("corrupt frame accepted")
	}
	for _, bad := range []string{strings.Replace(src, `"q2"`, `"q1"`, 1), strings.Replace(src, "take.wav", "../take.wav", 1), strings.Replace(src, `"q1"`, `"q1","seconds":0.2`, 1), strings.Replace(src, `"fps"`, `"fpsx"`, 1), src + "{}"} {
		writeTest(t, dir, "bad.json", bad)
		if _, e := compileFilm(filepath.Join(dir, "bad.json"), dir); e == nil {
			t.Fatal("accepted invalid film", bad)
		}
	}
}
func TestMalformedWAV(t *testing.T) {
	dir := t.TempDir()
	for i, b := range [][]byte{[]byte("x"), wavHeader(10, 1), append(wavHeader(1, 3), make([]byte, 6)...)} {
		file := writeTest(t, dir, "bad.wav", string(b))
		if _, e := readTake(file); e == nil {
			t.Fatal("bad WAV", i)
		}
	}
}
func TestPilotLayout(t *testing.T) {
	f, e := loadFilm("films/home.json")
	required(t, e)
	jobs, e := validateFilm(f)
	required(t, e)
	if len(jobs) != 3 || len(f.Shots) != 5 {
		t.Fatal("missing pilot shots")
	}
	for _, sh := range f.Shots {
		set := f.Sets[sh.Set]
		parts := append(append([]Object(nil), set.Objects...), sh.Objects...)
		for _, p := range sh.People {
			a := f.Cast[p.ID]
			p.Person = &a
			p.Shape = "person"
			parts = append(parts, p)
		}
		s, e := compile(Scene{Camera: sh.Camera, Detail: 12, Objects: parts, Sky: set.Sky, Seconds: 6}, "films")
		required(t, e)
		if len(s.world(0).items) < 45 {
			t.Fatal("missing scene geometry", sh.ID)
		}
		for _, at := range []float64{0, .25, 1, 2, 3} {
			if _, e := s.lens(at, Options{Width: 640, Height: 360}); e != nil {
				t.Fatal(e)
			}
		}
	}
	var test Scene
	required(t, json.Unmarshal([]byte(`{"objects":[{"shape":"person","action":"teleport"}]}`), &test))
	if _, e := compile(test, "."); e == nil {
		t.Fatal("unsupported action accepted")
	}
}

func TestStorySampling(t *testing.T) {
	for _, tc := range []struct {
		first, frames int
		want          []int
	}{
		{0, 1, []int{0}}, {0, 25, []int{0, 24}}, {19, 34, []int{0, 5, 29, 33}}, {24, 48, []int{0, 24, 47}},
	} {
		got := sampleFrames(cut{first: tc.first, frames: tc.frames}, 24)
		if len(got) != len(tc.want) {
			t.Fatalf("got %v want %v", got, tc.want)
		}
		for i, f := range got {
			if tc.want[i] != f {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		}
	}
}

func TestStoryAmbience(t *testing.T) {
	for _, name := range []string{"engine", "room", "village"} {
		event := soundEvent{Kind: name, Duration: 1.25}
		a, err := foley(event)
		required(t, err)
		b, err := foley(event)
		required(t, err)
		if len(a.pcm) != 60000 || a.pcm[0] != 0 || a.pcm[len(a.pcm)-1] != 0 {
			t.Fatal("ambience clock or fade", name)
		}
		maximum := 0
		for i, v := range a.pcm {
			if v != b.pcm[i] {
				t.Fatal("ambience changed on resume", name)
			}
			maximum = max(maximum, int(math.Abs(float64(v))))
		}
		if maximum < 100 || maximum >= 32767 {
			t.Fatalf("invalid %s peak %d", name, maximum)
		}
	}
	for _, event := range []soundEvent{{Kind: "engine"}, {Kind: "room", Duration: 61}, {Kind: "step", Duration: 2}, {Kind: "village", Duration: math.NaN()}} {
		if _, err := foley(event); err == nil {
			t.Errorf("accepted %#v", event)
		}
	}
}
