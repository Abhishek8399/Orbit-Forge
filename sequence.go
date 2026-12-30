package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func checksum(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s must be a regular file", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, file); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}
func marker(path, value string) error {
	return publish(path, func(temp string) error { return os.WriteFile(temp, []byte(value+"\n"), 0644) })
}
func signature(path string, s *Studio, o Options, start float64, fps, count int) (string, error) {
	o.Workers = 0 // A scheduling change cannot change a pixel.
	exe, e := os.Executable()
	if e != nil {
		return "", e
	}
	files := []string{exe, path}
	var collect func([]Object)
	collect = func(items []Object) {
		for _, item := range items {
			if item.Shape == "obj" {
				files = append(files, filepath.Join(s.dir, item.File))
			}
			collect(item.Children)
		}
	}
	collect(s.Objects)
	h := sha256.New()
	if e := json.NewEncoder(h).Encode([]any{o, start, fps, count}); e != nil {
		return "", e
	}
	for _, file := range files {
		digest, e := checksum(file)
		if e != nil {
			return "", e
		}
		fmt.Fprintln(h, digest)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
func sequence(path string, s *Studio, o Options, dir string, start float64, fps, count int) error {
	token, err := signature(path, s, o, start, fps, count)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	items, e := os.ReadDir(dir)
	if e != nil {
		return e
	}
	manifest := filepath.Join(dir, "render.sha256")
	token = fmt.Sprintf("%s %d %d %d %d %s", token, o.Width, o.Height, fps, count, o.Pass)
	if len(items) == 0 {
		if e := marker(manifest, token); e != nil {
			return e
		}
	} else {
		saved, e := os.ReadFile(manifest)
		if e != nil || strings.TrimSpace(string(saved)) != token {
			return fmt.Errorf("scene, assets, renderer or settings differ. Choose a fresh .frames directory")
		}
	}
	for i := 0; i < count; i++ {
		dst := filepath.Join(dir, fmt.Sprintf("frame-%06d.png", i))
		receipt := dst + ".sha256"
		if digest, e := checksum(dst); e == nil {
			prior, e := os.ReadFile(receipt)
			if e != nil || strings.TrimSpace(string(prior)) != digest {
				return fmt.Errorf("%s changed or lacks a receipt. Move this frame and its receipt aside before resuming", dst)
			}
			continue
		} else if !os.IsNotExist(e) {
			return e
		}
		img, e := s.render(start+float64(i)/float64(fps), o)
		if e != nil {
			return e
		}
		if e := publish(dst, func(name string) error { return savePNG(name, img) }); e != nil {
			return e
		}
		digest, e := checksum(dst)
		if e != nil {
			return e
		}
		if existing, e := os.ReadFile(receipt); e == nil && strings.TrimSpace(string(existing)) == digest {
			continue
		}
		if e := marker(receipt, digest); e != nil {
			return e
		}
	}
	return nil
}
