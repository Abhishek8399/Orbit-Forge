package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Retakes use the same no-file-reference, bounded scene format as the connector.
// The browser stages a complete replacement before swapping anything in the cut.
func renderRetake(src []byte, dir, id string) (string, error) {
	if err := safePreview(src); err != nil {
		return "", err
	}
	root, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	input := filepath.Join(dir, "project.json")
	if err = os.WriteFile(input, src, 0600); err != nil {
		return "", err
	}
	defer os.Remove(input)
	cache := filepath.Join(root, "OrbitForge", "media")
	ed, err := compileFilm(input, cache)
	if err != nil {
		return "", err
	}
	if ed.frames > 60*ed.film.FPS {
		return "", fmt.Errorf("retake exceeds one minute, use the film command")
	}
	data, err := ed.editorData(input, false)
	if err != nil {
		return "", err
	}
	w, h := previewSize(ed.film, 1920)
	pass, err := newPass(w, h, "gpu", 1)
	if err != nil {
		return "", err
	}
	defer pass.close()
	movie := filepath.Join(dir, "Take "+id+".mp4")
	defer os.Remove(movie)
	defer os.Remove(strings.TrimSuffix(movie, ".mp4") + ".srt")
	if err = ed.movie(pass, movie, cache, false, object{}); err != nil {
		return "", err
	}
	if err = checkMovie(movie, ed.frames, ed.film.FPS); err != nil {
		return "", err
	}
	reel := filepath.Join(dir, "retake.orbit")
	if err = ed.linkedReel(movie, reel, data); err != nil {
		return "", err
	}
	return reel, nil
}
func serveRetake(w http.ResponseWriter, r *http.Request, gate chan struct{}) {
	select {
	case gate <- struct{}{}:
		defer func() { <-gate }()
	default:
		http.Error(w, "A video job is already running.", 429)
		return
	}
	src, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "Film exceeds the 1 MiB interactive limit.", 400)
		return
	}
	id, err := newID()
	if err != nil {
		http.Error(w, "Cannot allocate a job.", 500)
		return
	}
	dir, err := os.MkdirTemp("", "orbit-retake-")
	if err != nil {
		http.Error(w, "Cannot prepare a local take.", 500)
		return
	}
	defer os.Remove(dir)
	path, err := renderRetake(src, dir, id)
	if err != nil {
		http.Error(w, err.Error(), 422)
		return
	}
	defer os.Remove(path)
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeFile(w, r, path)
}
