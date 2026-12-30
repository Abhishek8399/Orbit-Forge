package main

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed editor/*.html editor/*.css editor/*.js films/home.json
var cutFiles embed.FS

func editorPage(data object) (string, error) {
	parts := map[string]string{}
	for _, name := range []string{"index.html", "style.css", "cut.js", "inspector.js", "scene.js", "mix.js", "host.js", "model.bundle.js"} {
		b, e := cutFiles.ReadFile("editor/" + name)
		if e != nil {
			return "", e
		}
		parts[name] = string(b)
	}
	init, e := json.Marshal(data)
	if e != nil {
		return "", e
	}
	program := strings.Join([]string{parts["model.bundle.js"], parts["cut.js"], parts["inspector.js"], parts["scene.js"], parts["mix.js"], parts["host.js"]}, "\n")
	boot := "window.orbitProject=" + string(init) + ";"
	return strings.NewReplacer("/* ORBIT_STYLE */", parts["style.css"], "/* ORBIT_BOOT */", boot, "/* ORBIT_SCRIPT */", program).Replace(parts["index.html"]), nil
}

func projectData(path, cache string, layers bool) (object, error) {
	ed, e := compileFilm(path, cache)
	if e != nil {
		return nil, e
	}
	var source object
	if err := readSpec(path, &source); err != nil {
		return nil, err
	}
	var shots []object
	for _, c := range ed.cuts {
		shots = append(shots, object{"id": c.id, "seconds": float64(c.frames) / float64(ed.film.FPS)})
	}
	data := object{"film": source, "shots": shots, "fps": ed.film.FPS, "revision": ed.revision}
	if layers {
		data["layers"], e = ed.productionLayers()
	}
	return data, e
}

func editorCLI(args []string) error {
	fs := flag.NewFlagSet("editor", flag.ContinueOnError)
	movie := fs.String("movie", "", "optional local MP4 to embed")
	project := fs.String("film", "", "matching film project for shot boundaries")
	portrait := fs.String("portrait", "", "optional self-contained GLB to open on the timeline")
	voice := fs.String("voice", "", "optional portrait dialogue WAV")
	out := fs.String("o", "", "new standalone HTML editor")
	reel := fs.Bool("reel", false, "open as vertical social edit")
	layers := fs.Bool("layers", false, "embed live 3D shots and separate voice and effects for in-studio editing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || !strings.EqualFold(filepath.Ext(*out), ".html") {
		return fmt.Errorf("use editor -o cut.html [-movie clip.mp4 -film film.json] [-reel]")
	}
	data := object{}
	if *layers && *project == "" {
		return fmt.Errorf("use -layers with -film and its matching -movie")
	}
	if *project != "" {
		if *movie == "" {
			return fmt.Errorf("pair -film with a matching -movie")
		}
		var e error
		data, e = projectData(*project, filepath.Join(filepath.Dir(*project), ".orbit-cache"), *layers)
		if e != nil {
			return e
		}
	}
	if *movie != "" {
		stat, e := os.Lstat(*movie)
		if e != nil {
			return e
		}
		if !strings.EqualFold(filepath.Ext(*movie), ".mp4") || !stat.Mode().IsRegular() || stat.Size() > 96<<20 {
			return fmt.Errorf("embed a regular MP4 up to 96 MiB, or import it from the editor")
		}
		b, e := os.ReadFile(*movie)
		if e != nil {
			return e
		}
		data["media"] = base64.StdEncoding.EncodeToString(b)
		data["name"] = filepath.Base(*movie)
	}
	if *voice != "" && *portrait == "" {
		return fmt.Errorf("use -voice together with -portrait")
	}
	for _, asset := range []struct {
		path, key, ext string
		max            int64
	}{{*portrait, "portrait", ".glb", 128 << 20}, {*voice, "voice", ".wav", 24 << 20}} {
		if asset.path == "" {
			continue
		}
		info, e := os.Lstat(asset.path)
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() || info.Size() > asset.max || !strings.EqualFold(filepath.Ext(asset.path), asset.ext) {
			return fmt.Errorf("invalid %s asset", asset.key)
		}
		b, e := os.ReadFile(asset.path)
		if e != nil {
			return e
		}
		data[asset.key] = base64.StdEncoding.EncodeToString(b)
	}
	data["reel"] = *reel
	html, e := editorPage(data)
	if e != nil {
		return e
	}
	if e = marker(*out, html); e != nil {
		return e
	}
	return report(object{"editor": *out, "bytes": len(html)})
}
