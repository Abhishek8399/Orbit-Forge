package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExplicitSilence(t *testing.T) {
	dir := t.TempDir()
	required(t, saveTake(filepath.Join(dir, "a.wav"), []int16{30000, 30000, 30000}))
	src := `{"version":2,"detail":12,"cast":{"m":{}},"shots":[{"id":"q","objects":[{"shape":"box"}],"dialogue":[{"speaker":"m","wav":"a.wav","text":"test","gain":0}],"effects":[{"kind":"step","at":0,"gain":0}]}]}`
	for _, mute := range []bool{true, false} {
		if !mute {
			src = strings.ReplaceAll(src, `,"gain":0`, "")
		}
		ed, err := compileFilm(writeTest(t, dir, "voice.json", src), dir)
		required(t, err)
		for _, stem := range []string{"voice", "effects"} {
			b := ed.mix(ed.cuts[0], 0, stem)
			if bytes.Equal(b, make([]byte, len(b))) != mute {
				t.Errorf("%s mute=%v peak=%v", stem, mute, peakPCM(b))
			}
		}
	}
}

func TestReplacementReview(t *testing.T) {
	dir := t.TempDir()
	ed := editList{revision: "revision"}
	first := writeTest(t, dir, "a.mp4", "review")
	required(t, ed.record(dir, first))
	required(t, os.Rename(first, filepath.Join(dir, "moved.mp4")))
	required(t, ed.record(dir, writeTest(t, dir, "b.mp4", "new preview")))
	required(t, ed.approve(dir, ed.revision))
}

func TestContactWarnings(t *testing.T) {
	dir := t.TempDir()
	src := `{"version":2,"detail":12,"cast":{"a":{},"b":{}},"shots":[{"id":"two","people":[{"id":"a"},{"id":"b"}],"seconds":1}]}`
	ed, err := compileFilm(writeTest(t, dir, "crowd.json", src), dir)
	required(t, err)
	if !strings.Contains(strings.Join(ed.warnings, " "), "overlap") {
		t.Fatal(ed.warnings)
	}
}
