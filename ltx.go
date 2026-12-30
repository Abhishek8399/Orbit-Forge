package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The model runs in a separate, optional virtual environment. No executable,
// argument list, weights path or output path is accepted from project data.
type ltxShot struct {
	Prompt, Pipeline, Offload, Image string
	Width, Height, Frames, Seed      int
}
type ltxFile struct{ flag, path string }

var ltxFiles = []ltxFile{
	{"--transformer-path", "diffusion_models/ltx-2.5-22b-distilled-transformer-bf16.safetensors"},
	{"--text-encoder-path", "text_encoders/gemma4-12b-with-proj-ltx-2.5-bf16.safetensors"},
	{"--video-vae-path", "vae/ltx-2.5-video-vae-bf16.safetensors"},
	{"--audio-vae-path", "vae/ltx-2.5-audio-vae-bf16.safetensors"},
	{"--spatial-upsampler-path", "latent_upscale_models/ltx-2.5-latent-spatial-upscaler-x2-bf16-1.0.safetensors"},
	{"--detailing-lora", "loras/ltx-2.5-22b-ic-lora-pixel-spatial-upscaler-x2-1.0.safetensors"},
}

func ltxHome() string { return filepath.Join(filepath.Dir(packDir()), "ltx") }
func ltxPython(root string) string {
	return filepath.Join(root, "LTX-2", ".venv", "Scripts", "python.exe")
}
func ltxModel(root string, file ltxFile) string {
	return filepath.Join(root, "models", "ltx-2.5", filepath.FromSlash(file.path))
}
func ltxMissing(root string, detail bool) []string {
	missing := []string{}
	files := []string{ltxPython(root)}
	for i, file := range ltxFiles {
		if i == 5 && !detail {
			continue
		}
		files = append(files, ltxModel(root, file))
	}
	for _, path := range files {
		st, e := os.Stat(path)
		if e != nil || !st.Mode().IsRegular() || st.Size() < 1 {
			missing = append(missing, filepath.Base(path))
		}
	}
	return missing
}

func (q ltxShot) args(root, dir string) ([]string, error) {
	if strings.TrimSpace(q.Prompt) == "" || utf8.RuneCountInString(q.Prompt) > 1600 || strings.ContainsRune(q.Prompt, 0) ||
		q.Width < 256 || q.Height < 256 || q.Width%64 != 0 || q.Height%64 != 0 || q.Width > 3840 || q.Height > 3840 || q.Width*q.Height > 3840*2160 ||
		q.Frames < 9 || q.Frames > 257 || q.Frames%8 != 1 || q.Seed < 0 || q.Seed > 2147483647 ||
		(q.Offload != "cpu" && q.Offload != "disk" && q.Offload != "none") {
		return nil, fmt.Errorf("invalid LTX prompt, dimensions, frame count, seed or memory mode")
	}
	module := "ltx_pipelines.distilled"
	if q.Pipeline == "detail" {
		module = "ltx_pipelines.dfr_pipeline"
	} else if q.Pipeline != "fast" {
		return nil, fmt.Errorf("choose fast or detail")
	}
	args := []string{"-I", "-B", "-m", module}
	for i, file := range ltxFiles {
		if i == 5 && q.Pipeline != "detail" {
			continue
		}
		args = append(args, file.flag, ltxModel(root, file))
	}
	args = append(args, "--width", strconv.Itoa(q.Width), "--height", strconv.Itoa(q.Height), "--num-frames", strconv.Itoa(q.Frames),
		"--frame-rate", "24", "--seed", strconv.Itoa(q.Seed), "--offload", q.Offload, "--output-path", filepath.Join(dir, "take.mp4"), "--prompt="+q.Prompt)
	if q.Image != "" {
		args = append(args, "--image", filepath.Join(dir, "start.png"), "0", "1.0")
	}
	return args, nil
}
func saveLTXGuide(dir, encoded string) error {
	data, e := base64.StdEncoding.DecodeString(encoded)
	if e != nil || len(data) > 12<<20 {
		return fmt.Errorf("invalid guide image")
	}
	info, e := png.DecodeConfig(bytes.NewReader(data))
	if e != nil || info.Width < 1 || info.Height < 1 || info.Width > 4096 || info.Height > 4096 || info.Width*info.Height > 3840*2160 {
		return fmt.Errorf("invalid guide dimensions")
	}
	img, e := png.Decode(bytes.NewReader(data))
	if e != nil {
		return fmt.Errorf("invalid guide PNG")
	}
	return withFile(filepath.Join(dir, "start.png"), func(w io.Writer) error { return png.Encode(w, img) })
}

func serveLTX(w http.ResponseWriter, r *http.Request, gate chan struct{}) {
	if r.URL.Path == "/ltx/status" {
		w.Header().Set("Content-Type", "application/json")
		root := ltxHome()
		if e := json.NewEncoder(w).Encode(object{"missing": ltxMissing(root, false), "detail": len(ltxMissing(root, true)) == 0}); e != nil {
			return
		}
		return
	}
	select {
	case gate <- struct{}{}:
		defer func() { <-gate }()
	default:
		http.Error(w, "One local video job is already running.", 429)
		return
	}
	var q ltxShot
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 17<<20))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF {
		http.Error(w, "Invalid local video request.", 400)
		return
	}
	dir, err := os.MkdirTemp("", "orbit-ltx-")
	if err != nil {
		http.Error(w, "Cannot prepare video workspace.", 500)
		return
	}
	defer os.Remove(dir)
	defer os.Remove(filepath.Join(dir, "start.png"))
	dst := filepath.Join(dir, "take.mp4")
	defer os.Remove(dst)
	root := ltxHome()
	args, err := q.args(root, dir)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if len(ltxMissing(root, q.Pipeline == "detail")) != 0 {
		http.Error(w, "Finish local LTX setup first. See ltx/README.md.", 409)
		return
	}
	if q.Image != "" {
		if err = saveLTXGuide(dir, q.Image); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Hour)
	defer cancel()
	cmd := exec.CommandContext(ctx, ltxPython(root), args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HF_HUB_OFFLINE=1", "TRANSFORMERS_OFFLINE=1", "HF_HUB_DISABLE_TELEMETRY=1")
	if err = cmd.Run(); err != nil {
		msg := "Local LTX inference failed. Verify your model files, Python environment and available GPU memory."
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			msg = "LTX reached the four-hour job limit. Try fewer frames."
		}
		http.Error(w, msg, 422)
		return
	}
	if err = checkMovie(dst, q.Frames, 24); err != nil {
		http.Error(w, "LTX output failed the frame count or timing check.", 422)
		return
	}
	f, err := os.Open(dst)
	if err != nil {
		http.Error(w, "Generated file unavailable.", 500)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "video/mp4")
	http.ServeContent(w, r, "take.mp4", time.Time{}, f)
}
