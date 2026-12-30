package main

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed examples/*.json examples/*.obj
var examples embed.FS

func extractExamples(dir string) error {
	all, err := examples.ReadDir("examples")
	if err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0755); err != nil {
		return fmt.Errorf("choose a fresh project directory under an existing parent: %w", err)
	}
	var paths []string
	for _, entry := range all {
		src, err := examples.ReadFile("examples/" + entry.Name())
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, entry.Name())
		if err := publish(dst, func(temp string) error { return os.WriteFile(temp, src, 0644) }); err != nil {
			return err
		}
		paths = append(paths, dst)
	}
	return report(map[string]any{"created": paths})
}
