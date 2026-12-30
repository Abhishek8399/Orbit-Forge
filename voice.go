package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

//go:embed studio/speech.py
var speechWorker string

//go:embed studio/pack.lock.json
var packLock []byte

func digest(v any) string {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func packDir() string {
	exe, _ := os.Executable()
	return filepath.Join(filepath.Dir(exe), "studio-pack")
}
func worker(program string) (*exec.Cmd, error) {
	dir := packDir()
	actual, err := os.ReadFile(filepath.Join(dir, "pack.lock.json"))
	if err != nil {
		return nil, fmt.Errorf("local studio pack missing, run studio/build_pack.py or use recorded WAV and cpu: %w", err)
	}
	var a, b map[string]any
	if json.Unmarshal(actual, &a) != nil || json.Unmarshal(packLock, &b) != nil || digest(a) != digest(b) {
		return nil, fmt.Errorf("incompatible studio pack, build from this release")
	}
	cmd := exec.Command(filepath.Join(dir, "python.exe"), "-I", "-B", "-X", "utf8", "-c", program)
	cmd.Dir = dir
	return cmd, nil
}
func readSpec(path string, dst any) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return e
	}
	if !info.Mode().IsRegular() || info.Size() > 16<<20 {
		return fmt.Errorf("%s: require regular JSON file up to 16 MiB", path)
	}
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if d.Decode(new(any)) != io.EOF {
		return fmt.Errorf("%s: unexpected trailing data", path)
	}
	return nil
}

type Actor struct {
	Voice, Language, Skin, Hair, Shirt, Trousers, Style string
	Eyes, Shoes                                         string
	Glasses                                             bool
	HeadScale, Build                                    float64
	Pitch                                               float64
}
type Line struct {
	Speaker, Text, Spoken, Language, Voice, Emotion, Wav string
	Mastering                                            string `json:",omitempty"`
	At                                                   *float64
	Pace, Pitch, Pause, Pan                              float64
	Gain                                                 *float64 `json:",omitempty"`
}
type request struct {
	Spoken, Voice, Language, File, Mastering string
	Pace, Pitch                              float64
}
type style struct{ speed, pitch float64 }

var moods = map[string]style{"neutral": {1, 0}, "sad": {.83, -1.2}, "excited": {1.15, 1.15}, "angry": {1.09, -.55}, "warm": {.95, .3}, "afraid": {1.08, 1.35}, "whisper": {.86, -.6}, "happy": {1.05, .85}, "surprised": {1.06, 1.45}, "calm": {.9, -.3}, "urgent": {1.19, .6}, "curious": {.97, .55}}
var voices = strings.Fields("hf_alpha hf_beta hm_omega hm_psi af_heart af_bella af_sarah am_michael am_adam am_echo bf_emma bm_george")
var wordToken = regexp.MustCompile(`[\p{L}\p{M}\p{N}']+`)
var money = regexp.MustCompile(`₹\s*([0-9][0-9,]*)`)
var timeToken = regexp.MustCompile(`\b([01]?[0-9]|2[0-3]):([0-5][0-9])\b`)
var hinglish = map[string]string{"namaste": "नमस्ते", "aaj": "आज", "kaise": "कैसे", "kya": "क्या", "hai": "है", "ho": "हो", "hain": "हैं", "main": "मैं", "tum": "तुम", "aap": "आप", "kal": "कल", "ghar": "घर", "chalo": "चलो", "nahi": "नहीं", "nahin": "नहीं", "haan": "हाँ", "dost": "दोस्त", "mera": "मेरा", "hum": "हम", "theek": "ठीक", "bahut": "बहुत", "dhanyavaad": "धन्यवाद", "baje": "बजे", "abhi": "अभी", "naam": "नाम", "phir": "फिर", "milte": "मिलते", "se": "से", "aur": "और", "kyun": "क्यों", "mein": "में", "aa": "आ", "raha": "रहा", "rahi": "रही", "hoon": "हूँ"}

func normalize(text, language string, dict map[string]string) string {
	if language == "hi" {
		text = money.ReplaceAllStringFunc(text, func(v string) string {
			return strings.ReplaceAll(strings.TrimSpace(strings.TrimPrefix(v, "₹")), ",", "") + " रुपये"
		})
		text = timeToken.ReplaceAllStringFunc(text, func(v string) string {
			a, b, _ := strings.Cut(v, ":")
			if b == "00" {
				return a + " बजे"
			}
			return a + " बजकर " + strings.TrimPrefix(b, "0") + " मिनट"
		})
		text = strings.NewReplacer("०", "0", "१", "1", "२", "2", "३", "3", "४", "4", "५", "5", "६", "6", "७", "7", "८", "8", "९", "9").Replace(text)
	}
	return wordToken.ReplaceAllStringFunc(text, func(w string) string {
		if p, ok := dict[w]; ok {
			return p
		}
		if language == "hi" {
			if p := hinglish[strings.ToLower(w)]; p != "" {
				return p
			}
		}
		return w
	})
}
func speechRequest(a Actor, l Line, dict map[string]string) (request, error) {
	if !validMastering(l.Mastering) {
		return request{}, fmt.Errorf("choose raw, studio, warm or clear mastering")
	}
	q := request{Mastering: l.Mastering, Voice: l.Voice, Language: l.Language, Pace: l.Pace, Pitch: l.Pitch + a.Pitch}
	if q.Voice == "" {
		q.Voice = a.Voice
	}
	if q.Language == "" {
		q.Language = a.Language
	}
	if q.Language == "" {
		q.Language = "hi"
		if len(q.Voice) > 0 && q.Voice[0] != 'h' {
			q.Language = "en"
		}
	}
	if q.Language != "hi" && q.Language != "en" {
		return q, fmt.Errorf("use hi or en")
	}
	if q.Voice == "" {
		q.Voice = "hf_alpha"
		if q.Language == "en" {
			q.Voice = "af_heart"
		}
	}
	found := false
	for _, v := range voices {
		if q.Voice == v {
			found = true
		}
	}
	if !found {
		return q, fmt.Errorf("unknown voice %q, run voice list", q.Voice)
	}
	if l.Emotion == "" {
		l.Emotion = "neutral"
	}
	m, ok := moods[l.Emotion]
	if !ok {
		return q, fmt.Errorf("unknown emotion %q", l.Emotion)
	}
	if q.Pace == 0 {
		q.Pace = 1
	}
	q.Pace *= m.speed
	q.Pitch += m.pitch
	if q.Pace < .55 || q.Pace > 1.65 || q.Pitch < -4 || q.Pitch > 4 {
		return q, fmt.Errorf("combined pace must be 0.55..1.65, pitch -4..4 semitones")
	}
	text := l.Spoken
	if text == "" {
		text = l.Text
	}
	q.Spoken = normalize(strings.TrimSpace(text), q.Language, dict)
	if q.Spoken == "" || utf8.RuneCountInString(q.Spoken) > 500 || strings.ContainsRune(q.Spoken, 0) {
		return q, fmt.Errorf("use a line of 1..500 characters")
	}
	return q, nil
}
func batchVoice(jobs []request, dir string) (map[string]string, error) {
	paths := map[string]string{}
	var pending []request
	if len(jobs) == 0 {
		return paths, nil
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(dir, ".orbit-voices-")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp)
	for _, q := range jobs {
		id := digest(q)
		if paths[id] != "" {
			continue
		}
		path := filepath.Join(dir, digest([]any{q, speechWorker, string(packLock), voiceFilterHash})+".wav")
		paths[id] = path
		if _, e := os.Lstat(path); e == nil {
			if _, e := readTake(path); e != nil {
				return nil, e
			}
			continue
		} else if !os.IsNotExist(e) {
			return nil, e
		}
		q.File, err = filepath.Abs(filepath.Join(tmp, id+".wav"))
		if err != nil {
			return nil, err
		}
		defer os.Remove(q.File)
		pending = append(pending, q)
	}
	if len(pending) == 0 {
		return paths, nil
	}
	cmd, err := worker(speechWorker)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(pending)
	if err != nil {
		return nil, err
	}
	cmd.Stdin = bytes.NewReader(data)
	if output, e := cmd.CombinedOutput(); e != nil {
		return nil, fmt.Errorf("speech inference: %w: %s", e, output)
	}
	for _, q := range pending {
		pcm, e := readTake(q.File)
		if e != nil {
			return nil, e
		}
		pcm, e = finishVoice(pcm, q.Mastering)
		if e != nil {
			return nil, e
		}
		q.File = ""
		if err := saveTake(paths[digest(q)], pcm); err != nil {
			return nil, err
		}
	}
	return paths, nil
}
func voiceCLI(args []string) error {
	if len(args) >= 2 && args[0] == "finish" {
		return finishCLI(args[1:])
	}
	if len(args) == 1 && args[0] == "list" {
		var keys []string
		for k := range moods {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return report(object{"mastering": []string{"raw", "studio", "warm", "clear"}, "voices": voices, "delivery": keys, "languages": []string{"hi", "en"}})
	}
	if len(args) < 2 || args[0] != "preview" {
		return fmt.Errorf("use voice list, voice preview LINE.json -o new.wav or voice finish INPUT.wav -preset studio -o new.wav")
	}
	fs := flag.NewFlagSet("voice", flag.ContinueOnError)
	out := fs.String("o", "", "new WAV")
	if e := fs.Parse(args[2:]); e != nil {
		return e
	}
	if fs.NArg() != 0 || !strings.EqualFold(filepath.Ext(*out), ".wav") {
		return fmt.Errorf("supply -o new.wav")
	}
	var line Line
	if e := readSpec(args[1], &line); e != nil {
		return e
	}
	q, e := speechRequest(Actor{}, line, nil)
	if e != nil {
		return e
	}
	paths, e := batchVoice([]request{q}, filepath.Join(filepath.Dir(*out), ".orbit-voices"))
	if e != nil {
		return e
	}
	pcm, e := readTake(paths[digest(q)])
	if e != nil {
		return e
	}
	if e := saveTake(*out, pcm); e != nil {
		return e
	}
	return report(object{"voice": q.Voice, "seconds": float64(len(pcm)) / sampleRate, "wav": *out})
}
