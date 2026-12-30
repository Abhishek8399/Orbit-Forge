package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The separately licensed filter speaks plain signed PCM, and never receives
// script text, content filenames, consent records or network parameters.
const voiceFilterHash = "932e4a754b4b77b8f6a1d578e8dab85635fa4aba42e3f5b989fc5ec61f89f43c"

func validMastering(name string) bool {
	switch name {
	case "", "raw", "studio", "warm", "clear":
		return true
	}
	return false
}

func finishVoice(pcm []int16, preset string) ([]int16, error) {
	if !validMastering(preset) {
		return nil, fmt.Errorf("choose raw, studio, warm or clear mastering")
	}
	if preset == "" || preset == "raw" {
		return pcm, nil
	}
	code, err := os.ReadFile(filepath.Join(packDir(), "voicestudio", "finish.py"))
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(code)) != voiceFilterHash {
		return nil, fmt.Errorf("missing or mismatched VoiceStudio filter, use the matching studio pack or select Raw")
	}
	cmd, err := worker(string(code))
	if err != nil {
		return nil, err
	}
	cmd.Args = append(cmd.Args, preset)
	var src, stderr bytes.Buffer
	if err = binary.Write(&src, binary.LittleEndian, pcm); err != nil {
		return nil, err
	}
	cmd.Stdin = &src
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("voice finishing failed: %w: %.350s", err, stderr.String())
	}
	if len(data) != len(pcm)*2 {
		return nil, fmt.Errorf("voice finishing changed the sample count")
	}
	out := make([]int16, len(pcm))
	if err = binary.Read(bytes.NewReader(data), binary.LittleEndian, out); err != nil {
		return nil, err
	}
	return out, nil
}

func finishCLI(args []string) error {
	fs := flag.NewFlagSet("voice finish", flag.ContinueOnError)
	preset := fs.String("preset", "studio", "raw, studio, warm or clear")
	dest := fs.String("o", "", "new mono WAV")
	if e := fs.Parse(args[1:]); e != nil {
		return e
	}
	if fs.NArg() != 0 || !strings.EqualFold(filepath.Ext(*dest), ".wav") {
		return fmt.Errorf("use voice finish SOURCE.wav -preset studio -o NEW.wav")
	}
	pcm, e := readTake(args[0])
	if e != nil {
		return e
	}
	out, e := finishVoice(pcm, *preset)
	if e != nil {
		return e
	}
	if e = saveTake(*dest, out); e != nil {
		return e
	}
	return report(object{"preset": *preset, "samples": len(out), "wav": *dest})
}
