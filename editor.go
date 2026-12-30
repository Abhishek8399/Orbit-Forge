package main

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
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
	for _, name := range []string{"index.html", "style.css", "cut.js", "inspector.js", "scene.js", "mix.js", "project.js", "delivery.js", "generate.js", "host.js", "model.bundle.js"} {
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
	program := strings.Join([]string{parts["model.bundle.js"], parts["cut.js"], parts["inspector.js"], parts["scene.js"], parts["mix.js"], parts["project.js"], parts["delivery.js"], parts["generate.js"], parts["host.js"]}, "\n")
	boot := "window.orbitProject=" + string(init) + ";"
	return strings.NewReplacer("/* ORBIT_STYLE */", parts["style.css"], "/* ORBIT_BOOT */", boot, "/* ORBIT_SCRIPT */", program).Replace(parts["index.html"]), nil
}

func projectData(path, cache string, layers bool) (object, error) {
	ed, e := compileFilm(path, cache)
	if e != nil {
		return nil, e
	}
	return ed.editorData(path, layers)
}
func (ed *editList) editorData(path string, layers bool) (object, error) {
	var e error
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
	linked := fs.Bool("linked", false, "stream movie, stems and 3D layers to a companion .orbit file")
	layers := fs.Bool("layers", false, "embed live 3D shots and separate voice and effects for in-studio editing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || !strings.EqualFold(filepath.Ext(*out), ".html") {
		return fmt.Errorf("use editor -o cut.html [-movie clip.mp4 -film film.json] [-reel]")
	}
	data := object{}
	if *linked {
		*layers = true
	}
	if *layers && *project == "" {
		return fmt.Errorf("use -layers with -film and its matching -movie")
	}
	if *project != "" {
		if *movie == "" {
			return fmt.Errorf("pair -film with a matching -movie")
		}
		ed, e := compileFilm(*project, filepath.Join(filepath.Dir(*project), ".orbit-cache"))
		if e != nil {
			return e
		}
		st, e := os.Lstat(*movie)
		if e != nil {
			return e
		}
		if !st.Mode().IsRegular() || !strings.EqualFold(filepath.Ext(*movie), ".mp4") {
			return fmt.Errorf("choose a regular MP4 file")
		}
		if e = checkMovie(*movie, ed.frames, ed.film.FPS); e != nil {
			return fmt.Errorf("cannot pair film and movie: %w", e)
		}
		disk := *linked || *layers && st.Size() > 96<<20
		data, e = ed.editorData(*project, *layers && !disk)
		if errors.Is(e, errLayerBudget) {
			disk = true
			data, e = ed.editorData(*project, false)
		}
		if e != nil {
			return e
		}
		if disk {
			if *portrait != "" || *voice != "" {
				return fmt.Errorf("import additional portraits and audio after opening a linked reel")
			}
			if _, err := os.Lstat(*out); !os.IsNotExist(err) {
				return fmt.Errorf("choose a fresh HTML output")
			}
			data["reel"] = *reel
			linkedPath := *out + ".orbit"
			if e = ed.linkedReel(*movie, linkedPath, data); e != nil {
				return e
			}
			data = object{"companion": filepath.Base(linkedPath)}
			*movie = ""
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
	result := object{"editor": *out, "bytes": len(html)}
	if file, ok := data["companion"]; ok {
		result["import"] = file
	}
	return report(result)
}
