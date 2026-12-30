package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// The desktop bridge has no socket or arbitrary file API. The app can only
// receive its packaged demo, its own in-memory take and explicit edit commands.
const editorURI = "ui://orbit-forge/cut-room.html"
const appType = "text/html;profile=mcp-app"

type editCommand struct {
	ID     int    `json:"id"`
	Action object `json:"action"`
}
type localShow struct {
	mu                        sync.Mutex
	id, job                   string
	queue                     []editCommand
	serial, applied, rejected int
	selection                 string
	demo, output              []byte
	result                    object
	processing                bool
}

func newID() (string, error) {
	var b [12]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
	}
	return fmt.Sprintf("%x", b), nil
}
func schema(properties object, required ...string) object {
	v := object{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		v["required"] = required
	}
	return v
}
func editorTools() []object {
	session := object{"type": "string", "description": "The session returned by open_editor."}
	tools := []object{
		{"name": "open_editor", "description": "Open the interactive Orbit Forge video and photo editor. Keep the session value for orbit_edit. In unsupported clients, open the packaged Cut Room HTML manually.", "inputSchema": schema(object{}), "_meta": object{"ui": object{"resourceUri": editorURI}}},
		{"name": "orbit_edit", "description": "Queue one reversible change for the open Cut Room. Indices are zero based. Use select, seek seconds, split, trimL, trimR, earlier, later, remove, undo, format (9:16 or 16:9) or set. For live 3D use workspace (Edit, Scene, Mixer), newScene, addShape (Box, Sphere, Cone, Cylinder, Ring, Knot, Crystal), setPart on the added part (x, y, z, rx, ry, rz, sx, sy, sz, color, rough, metal, glow, twist, taper, bevel) or keyframe at the current playhead. Set supports caption, fit (Fit/Fill), zoom, x, y, rotate, opacity, brightness, contrast, saturation, hue, blur, gain, motion, fade, ink, textY, fontSize and background. For an imported GLB use yaw, pitch, turn, dolly or expression (Rest, Smile, Sad, Surprised, Angry). For 3D project edits, set expression3d, dialogue, emotion, action or fov on the first actor or line. These need a new render. Use orbit_status to confirm the applied sequence. Pass base for compare-and-queue, clipId for a guarded edit, or select by clip ID. Do not claim visual review without a shared frame.", "inputSchema": schema(object{"session": session, "op": object{"type": "string", "enum": []string{"select", "seek", "split", "trimL", "trimR", "earlier", "later", "remove", "undo", "format", "set", "workspace", "newScene", "addShape", "setPart", "keyframe"}}, "field": object{"type": "string"}, "base": object{"type": "integer", "minimum": 0}, "clipId": object{"type": "string", "maxLength": 80}, "value": object{"type": []string{"string", "number"}}}, "session", "op")},
	}
	add := func(name string, properties object, required ...string) {
		properties["session"] = session
		tools = append(tools, object{"name": name, "description": "Internal editor operation for the active local view.", "inputSchema": schema(properties, append(required, "session")...), "_meta": object{"ui": object{"visibility": []string{"app"}}}})
	}
	tools = append(tools, object{"name": "orbit_status", "description": "Read queued, applied and blocked edit numbers and the selected clip ID. A queued edit is pending until applied.", "inputSchema": schema(object{"session": session}, "session")})
	add("orbit_ack", object{"id": object{"type": "integer", "minimum": 1}, "ok": object{"type": "boolean"}, "clipId": object{"type": "string", "maxLength": 80}}, "id", "ok")
	add("orbit_project", object{})
	add("orbit_voice", object{"text": object{"type": "string", "maxLength": 500}, "voice": object{"type": "string"}, "emotion": object{"type": "string"}, "pace": object{"type": "number"}, "mastering": object{"type": "string", "enum": []string{"raw", "studio", "warm", "clear"}}}, "text", "voice")
	add("orbit_pull", object{"after": object{"type": "integer", "minimum": 0}}, "after")
	add("orbit_media", object{"offset": object{"type": "integer", "minimum": 0}, "job": object{"type": "string"}}, "offset")
	add("orbit_preview", object{"film": object{"type": "object"}}, "film")
	add("orbit_progress", object{"job": object{"type": "string"}}, "job")
	return tools
}
func number(v any) (int, error) {
	n, ok := v.(float64)
	if !ok || n < 0 || n > 1<<30 || n != float64(int(n)) {
		return 0, fmt.Errorf("expected a nonnegative integer")
	}
	return int(n), nil
}
func (s *localShow) call(name string, args object) (object, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == "open_editor" {
		if s.processing {
			return nil, fmt.Errorf("finish the current preview first")
		}
		id, e := newID()
		if e != nil {
			return nil, e
		}
		s.id = id
		s.serial, s.applied, s.rejected, s.selection = 0, 0, 0, ""
		s.queue = nil
		s.job = ""
		s.output = nil
		shots := []object{}
		for i, count := range []int{60, 48, 90, 95, 65} {
			shots = append(shots, object{"id": []string{"street", "arrival", "sit", "reply", "smile"}[i], "seconds": float64(count) / 24})
		}
		return object{"session": id, "size": len(s.demo), "fps": 24, "name": "First Rain.mp4", "reel": true, "shots": shots}, nil
	}
	if s.id == "" || args["session"] != s.id {
		return nil, fmt.Errorf("open the editor again, this view has expired")
	}
	switch name {
	case "orbit_voice":
		text, _ := args["text"].(string)
		voice, _ := args["voice"].(string)
		emotion, _ := args["emotion"].(string)
		pace, _ := args["pace"].(float64)
		preset, _ := args["mastering"].(string)
		wav, e := studioVoice(spokenLine{Text: text, Voice: voice, Emotion: emotion, Pace: pace, Mastering: preset})
		if e != nil {
			return nil, e
		}
		return object{"wav": base64.StdEncoding.EncodeToString(wav)}, nil
	case "orbit_project":
		raw, e := cutFiles.ReadFile("films/home.json")
		if e != nil {
			return nil, e
		}
		var f object
		if e = json.Unmarshal(raw, &f); e != nil {
			return nil, e
		}
		return object{"film": f}, nil
	case "orbit_status":
		return object{"queued": s.serial, "applied": s.applied, "blocked": s.rejected, "clipId": s.selection}, nil
	case "orbit_ack":
		id, e := number(args["id"])
		ok, valid := args["ok"].(bool)
		selection, _ := args["clipId"].(string)
		if e != nil || !valid || id < 1 || id > s.serial || id > s.applied+1 || len(selection) > 80 {
			return nil, fmt.Errorf("invalid edit acknowledgment")
		}
		if id == s.applied+1 {
			s.selection = selection
			if ok {
				s.applied = id
				s.rejected = 0
				s.queue = s.queue[1:]
			} else {
				s.rejected = id
			}
		}
		return object{"applied": s.applied}, nil
	case "orbit_edit":
		if len(s.queue) >= 128 || s.rejected != 0 {
			return nil, fmt.Errorf("pending edits need attention in the active editor")
		}
		if raw, ok := args["base"]; ok {
			if base, e := number(raw); e != nil || base != s.serial {
				return nil, fmt.Errorf("stale edit sequence, check orbit_status")
			}
		}
		if raw, ok := args["clipId"]; ok {
			if clip, valid := raw.(string); !valid || clip == "" || len(clip) > 80 {
				return nil, fmt.Errorf("invalid clip id")
			}
		}
		op, ok := args["op"].(string)
		if !ok || !strings.Contains(" select seek split trimL trimR earlier later remove undo format set workspace newScene addShape setPart keyframe ", " "+op+" ") || strings.Contains(op, " ") {
			return nil, fmt.Errorf("unsupported edit")
		}
		raw, e := json.Marshal(args)
		if e != nil || len(raw) > 4096 {
			return nil, fmt.Errorf("edit exceeds 4 KiB")
		}
		s.serial++
		s.queue = append(s.queue, editCommand{s.serial, object{"op": op, "field": args["field"], "value": args["value"], "clipId": args["clipId"]}})
		return object{"queued": s.serial, "status": "pending in active editor"}, nil
	case "orbit_pull":
		after, e := number(args["after"])
		if e != nil {
			return nil, e
		}
		commands := []editCommand{}
		if after < s.applied || after > s.serial || len(s.queue) > 0 && s.queue[0].ID > after+1 {
			return nil, fmt.Errorf("missed edits, reopen the editor")
		}
		for _, entry := range s.queue {
			if entry.ID > after {
				commands = append(commands, entry)
			}
		}
		return object{"commands": commands}, nil
	case "orbit_media":
		data := s.demo
		if job, ok := args["job"].(string); ok && job != "" {
			if job != s.job || s.processing {
				return nil, fmt.Errorf("preview is unavailable")
			}
			data = s.output
		}
		n, e := number(args["offset"])
		if e != nil || n >= len(data) {
			return nil, fmt.Errorf("media offset out of range")
		}
		return object{"data": base64.StdEncoding.EncodeToString(data[n:min(n+180000, len(data))])}, nil
	case "orbit_progress":
		if s.job == "" || s.job != args["job"] {
			return nil, fmt.Errorf("unknown preview job")
		}
		return s.result, nil
	case "orbit_preview":
		if s.processing {
			return nil, fmt.Errorf("one preview is already in progress")
		}
		src, e := json.Marshal(args["film"])
		if e != nil {
			return nil, e
		}
		if err := safePreview(src); err != nil {
			return nil, err
		}
		job, e := newID()
		if e != nil {
			return nil, e
		}
		s.job = job
		s.result = object{"job": job, "done": false}
		s.processing = true
		s.output = nil
		go s.runPreview(job, src)
		return object{"job": job}, nil
	}
	return nil, fmt.Errorf("unknown tool %q", name)
}

// The web view can only render a short bounded preview of self-contained
// scenes. Bigger productions and project-local files stay in the CLI.
func safePreview(src []byte) error {
	if len(src) > 1<<20 {
		return fmt.Errorf("preview project exceeds 1 MiB")
	}
	var f Film
	dec := json.NewDecoder(bytes.NewReader(src))
	dec.DisallowUnknownFields()
	if e := dec.Decode(&f); e != nil {
		return e
	}
	if f.Version != 2 || f.Width < 64 || f.Height < 64 || f.Width > 4096 || f.Height > 4096 || f.Detail < 12 || f.Detail > 48 || f.FPS < 1 || f.FPS > 30 || len(f.Shots) < 1 || len(f.Shots) > 16 {
		return fmt.Errorf("interactive preview requires v2, 64..4096 pixels, detail 12..48, 1..30 fps and 1..16 shots")
	}
	count := 0
	var walk func([]Object, int) error
	walk = func(items []Object, depth int) error {
		if depth > 10 {
			return fmt.Errorf("preview hierarchy too deep")
		}
		for _, o := range items {
			count++
			if o.Array != nil {
				if len(o.Children) > 0 || o.Array.Count < 1 || o.Array.Count > 32 || o.Shape == "house" || o.Shape == "person" {
					return fmt.Errorf("reduce preview array complexity")
				}
				count += o.Array.Count
			}
			if len(o.Joints) > 64 {
				return fmt.Errorf("too many preview pivots")
			}
			for _, keys := range o.Joints {
				if len(keys) > 120 {
					return fmt.Errorf("reduce preview joint keys")
				}
			}
			if count > 600 || o.File != "" || o.Shape == "obj" || o.Shape == "glb" || o.Travel > 80 || o.Until > 60 || len(o.Keys) > 120 || len(o.Profile) > 64 || len(o.Path) > 64 || len(o.Cues) > 32 {
				return fmt.Errorf("preview too complex or contains a file reference")
			}
			if e := walk(o.Children, depth+1); e != nil {
				return e
			}
		}
		return nil
	}
	for _, set := range f.Sets {
		if err := walk(set.Objects, 0); err != nil {
			return err
		}
	}
	seconds := 0.
	lines := 0
	for _, sh := range f.Shots {
		if len(sh.People) > 8 || len(sh.Effects) > 64 || sh.Seconds < 0 {
			return fmt.Errorf("reduce actors, effects or duration")
		}
		if e := walk(sh.Objects, 0); e != nil {
			return e
		}
		if e := walk(sh.People, 0); e != nil {
			return e
		}
		seconds += sh.Seconds
		lines += len(sh.Dialogue)
		for _, l := range sh.Dialogue {
			if l.Wav != "" || len(l.Text) > 600 || len(l.Spoken) > 600 {
				return fmt.Errorf("use short synthesized lines in this view")
			}
		}
	}
	if seconds > 60 || lines > 24 {
		return fmt.Errorf("use at most 60 seconds and 24 lines per interactive preview")
	}
	_, e := validateFilm(f)
	return e
}
func (s *localShow) runPreview(job string, src []byte) {
	result := object{"job": job, "done": true}
	var data []byte
	err := func() error {
		root, e := os.UserCacheDir()
		if e != nil {
			return e
		}
		dir := filepath.Join(root, "OrbitForge", "previews", job)
		if e = os.MkdirAll(dir, 0700); e != nil {
			return e
		}
		path := filepath.Join(dir, "film.json")
		if e = marker(path, string(src)); e != nil {
			return e
		}
		cache := filepath.Join(root, "OrbitForge", "media")
		ed, e := compileFilm(path, cache)
		if e != nil {
			return e
		}
		if ed.frames > 60*ed.film.FPS {
			return fmt.Errorf("audio extends past 60 seconds")
		}
		w, h := previewSize(ed.film, 640)
		pass, e := newPass(w, h, "gpu", 1)
		if e != nil {
			return e
		}
		defer pass.close()
		dest := filepath.Join(dir, "take.mp4")
		if e = ed.movie(pass, dest, cache, true, result); e != nil {
			return e
		}
		ed.bindProfile(pass)
		result["revision"] = ed.revision
		if e = ed.record(cache, dest); e != nil {
			return e
		}
		data, e = os.ReadFile(dest)
		if e != nil {
			return e
		}
		var cuts []object
		for _, c := range ed.cuts {
			cuts = append(cuts, object{"id": c.id, "seconds": float64(c.frames) / float64(ed.film.FPS)})
		}
		result["size"] = len(data)
		result["shots"] = cuts
		result["fps"] = ed.film.FPS
		return nil
	}()
	if err != nil {
		result["error"] = err.Error()
	}
	s.mu.Lock()
	s.output = data
	s.result = result
	s.processing = false
	s.mu.Unlock()
}

type rpcCall struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  struct {
		Name, URI, ProtocolVersion string
		Arguments                  object
	} `json:"params"`
}

func serveEditor(in io.Reader, out io.Writer, demo []byte) error {
	session := &localShow{demo: demo}
	reader := bufio.NewScanner(in)
	reader.Buffer(make([]byte, 4096), 2<<20)
	send := json.NewEncoder(out)
	for reader.Scan() {
		var req rpcCall
		response := object{"jsonrpc": "2.0", "id": nil}
		if e := json.Unmarshal(reader.Bytes(), &req); e != nil {
			response["error"] = object{"code": -32700, "message": "Malformed JSON-RPC request"}
		} else {
			if len(req.ID) == 0 {
				continue
			}
			response["id"] = req.ID
			switch req.Method {
			case "initialize":
				v := req.Params.ProtocolVersion
				switch v {
				case "2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25":
				default:
					v = "2025-11-25"
				}
				response["result"] = object{"protocolVersion": v, "capabilities": object{"tools": object{}, "resources": object{}}, "serverInfo": object{"name": "orbit-forge", "version": version}}
			case "ping":
				response["result"] = object{}
			case "tools/list":
				response["result"] = object{"tools": editorTools()}
			case "resources/list":
				response["result"] = object{"resources": []object{{"name": "Cut Room", "uri": editorURI, "mimeType": appType}}}
			case "resources/templates/list":
				response["result"] = object{"resourceTemplates": []any{}}
			case "resources/read":
				if req.Params.URI != editorURI {
					response["error"] = object{"code": -32002, "message": "Unknown editor resource"}
					break
				}
				page, e := editorPage(nil)
				if e != nil {
					return e
				}
				response["result"] = object{"contents": []object{{"uri": editorURI, "mimeType": appType, "text": page, "_meta": object{"ui": object{"csp": object{"connectDomains": []string{}, "resourceDomains": []string{}}}}}}}
			case "tools/call":
				result, e := session.call(req.Params.Name, req.Params.Arguments)
				if e != nil {
					response["result"] = object{"isError": true, "content": []object{{"type": "text", "text": e.Error()}}}
					break
				}
				text := "Editor operation complete."
				if req.Params.Name == "open_editor" {
					text = "Orbit Forge session " + result["session"].(string) + ". Use orbit_edit to queue changes in this view."
				}
				if req.Params.Name == "orbit_edit" {
					text = "Queued. Check orbit_status for confirmation."
				}
				response["result"] = object{"structuredContent": result, "content": []object{{"type": "text", "text": text}}}
			default:
				response["error"] = object{"code": -32601, "message": "Method not found"}
			}
		}
		if e := send.Encode(response); e != nil {
			return e
		}
	}
	return reader.Err()
}
func mcpCLI() error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	demo, e := os.ReadFile(filepath.Join(filepath.Dir(exe), "first-rain.mp4"))
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	return serveEditor(os.Stdin, os.Stdout, demo)
}
