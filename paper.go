package main

import (
	"archive/zip"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Paper Studio draws hand-inked 3D films in the local browser. This server only hands out
// files from the paper folder, queues named jobs and stores their results. A job can choose
// among the fixed actions of the page. It can never name a program, a path or an address.

//go:embed paper/app paper/engine paper/lib paper/films paper/README.md
var paperKit embed.FS

// unpackPaper adds files that are missing. Files already on disk belong to the owner and stay.
func unpackPaper(base string) error {
	return fs.WalkDir(paperKit, "paper", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dest := filepath.Join(base, filepath.FromSlash(name))
		if d.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		if _, err = os.Lstat(dest); err == nil {
			return nil
		}
		raw, err := paperKit.ReadFile(name)
		if err != nil {
			return err
		}
		return os.WriteFile(dest, raw, 0o644)
	})
}

const paperPort = "47811"

var paperName = regexp.MustCompile(`^[\p{L}\p{M}\p{N}][\p{L}\p{M}\p{N}._ -]{0,90}$`)
var paperActs = map[string]bool{"sheet": true, "still": true, "check": true, "steady": true, "speed": true, "sound": true, "info": true, "video": true, "lips": true, "episode": true, "review": true}

func safeName(s string) bool {
	if !paperName.MatchString(s) || strings.Contains(s, "..") || strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") {
		return false
	}
	return filepath.IsLocal(s)
}

type paperDesk struct {
	root  string
	mu    sync.Mutex
	again []json.RawMessage // jobs to repeat in a fresh window
	fresh func()
	quit  func()
	key   string // only the newest studio window carries out jobs
}

func (p *paperDesk) newKey() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.key = strconv.FormatInt(time.Now().UnixNano(), 36)
	return p.key
}

func (p *paperDesk) dir(parts ...string) string {
	return filepath.Join(append([]string{p.root}, parts...)...)
}

// next returns the oldest job that has not been started and marks it.
func (p *paperDesk) next() (json.RawMessage, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.again) > 0 {
		job := p.again[0]
		p.again = p.again[1:]
		return job, nil
	}
	p.unpackInbox()
	found, err := os.ReadDir(p.dir("jobs"))
	if err != nil {
		return nil, err
	}
	for _, f := range found {
		id, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok || !f.Type().IsRegular() || !safeName(id) {
			continue
		}
		folder := p.dir("results", id)
		if _, err = os.Stat(folder); err == nil {
			continue
		}
		info, err := f.Info()
		if err != nil || info.Size() > 1<<16 || time.Since(info.ModTime()) < 400*time.Millisecond {
			continue
		}
		raw, err := os.ReadFile(p.dir("jobs", f.Name()))
		if err != nil {
			continue
		}
		var job map[string]any
		problem := ""
		if json.Unmarshal(raw, &job) != nil {
			problem = "the job is not readable JSON"
		} else if act, _ := job["do"].(string); !paperActs[act] {
			problem = "unknown action"
		} else if film, _ := job["film"].(string); !safeName(film) {
			problem = "unknown film"
		}
		if err = os.Mkdir(folder, 0o755); err != nil {
			return nil, err
		}
		if problem != "" {
			note, _ := json.Marshal(map[string]any{"id": id, "ok": false, "error": problem})
			if err = os.WriteFile(filepath.Join(folder, "done.json"), note, 0o644); err != nil {
				return nil, err
			}
			continue
		}
		job["id"] = id
		return json.Marshal(job)
	}
	return nil, nil
}

// unpackInbox lets an update arrive as one zip in paper/inbox. Only drawing files may come this way,
// only into the four film folders, and only while no job is running.
func (p *paperDesk) unpackInbox() {
	list, _ := filepath.Glob(p.dir("inbox", "*.zip"))
	for _, name := range list {
		info, err := os.Lstat(name)
		if err != nil || !info.Mode().IsRegular() || time.Since(info.ModTime()) < 400*time.Millisecond {
			continue
		}
		note := "ok"
		if n, err := p.unzip(name); err != nil {
			note = "stopped: " + err.Error()
		} else {
			note = fmt.Sprintf("ok, %d files", n)
		}
		_ = os.WriteFile(name+".txt", []byte(note+"\n"), 0o644)
		_ = os.Remove(name + ".done")
		_ = os.Rename(name, name+".done")
	}
}

func (p *paperDesk) unzip(name string) (int, error) {
	z, err := zip.OpenReader(name)
	if err != nil {
		return 0, err
	}
	defer z.Close()
	kinds := map[string]bool{".js": true, ".mjs": true, ".html": true, ".json": true, ".ttf": true, ".wav": true, ".jpg": true, ".png": true, ".txt": true, ".md": true}
	total := uint64(0)
	for _, f := range z.File { // look at everything before changing anything
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		parts := strings.Split(f.Name, "/")
		if len(parts) < 2 || !map[string]bool{"app": true, "engine": true, "films": true, "lib": true}[parts[0]] || !kinds[strings.ToLower(filepath.Ext(f.Name))] || !f.Mode().IsRegular() {
			return 0, fmt.Errorf("%q does not belong here", f.Name)
		}
		for _, s := range parts {
			if !safeName(s) {
				return 0, fmt.Errorf("unusable name %q", f.Name)
			}
		}
		if total += f.UncompressedSize64; total > 1<<30 {
			return 0, errors.New("the update is too large")
		}
	}
	n := 0
	for _, f := range z.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		dest := p.dir(filepath.FromSlash(f.Name))
		if err = os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return n, err
		}
		in, err := f.Open()
		if err != nil {
			return n, err
		}
		raw, err := io.ReadAll(io.LimitReader(in, 1<<30))
		in.Close()
		if err != nil {
			return n, err
		}
		if old, e := os.ReadFile(dest); e == nil && string(old) == string(raw) {
			continue // unchanged files keep their date, so saved video pieces stay usable
		}
		if err = os.WriteFile(dest, raw, 0o644); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// resume puts work that a power cut or a closed window interrupted back at the front, at most three times.
func (p *paperDesk) resume() {
	dirs, err := os.ReadDir(p.dir("results"))
	if err != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, d := range dirs {
		id := d.Name()
		if !d.IsDir() || !safeName(id) {
			continue
		}
		if _, err := os.Stat(p.dir("results", id, "done.json")); err == nil {
			continue
		}
		raw, err := os.ReadFile(p.dir("jobs", id+".json"))
		if err != nil {
			continue
		}
		var job map[string]any
		if json.Unmarshal(raw, &job) != nil {
			continue
		}
		act, _ := job["do"].(string)
		film, _ := job["film"].(string)
		if (act != "video" && act != "episode") || !safeName(film) { // pictures and checks are quick to ask for again
			continue
		}
		note := p.dir("results", id, "tries.txt")
		old, _ := os.ReadFile(note)
		tries, _ := strconv.Atoi(strings.TrimSpace(string(old)))
		if tries >= 3 || os.WriteFile(note, []byte(strconv.Itoa(tries+1)), 0o644) != nil {
			continue
		}
		job["id"] = id
		if again, err := json.Marshal(job); err == nil {
			p.again = append(p.again, again)
		}
	}
}

func (p *paperDesk) version() string {
	latest := int64(0)
	for _, part := range []string{"app", "engine", "films"} {
		_ = filepath.WalkDir(p.dir(part), func(_ string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if i, e := d.Info(); e == nil && i.ModTime().UnixNano() > latest {
				latest = i.ModTime().UnixNano()
			}
			return nil
		})
	}
	return strconv.FormatInt(latest/1e6, 36)
}

// save streams an upload through a temporary name so a broken transfer never looks finished.
func save(w http.ResponseWriter, r *http.Request, dest string, limit int64) error {
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, http.MaxBytesReader(w, r.Body, limit))
	if err == nil {
		err = f.Sync() // on the disk, not only in memory, before the power can go
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dest)
}

func (p *paperDesk) results() []json.RawMessage {
	list := []json.RawMessage{}
	dirs, _ := os.ReadDir(p.dir("results"))
	type item struct {
		at  time.Time
		raw json.RawMessage
	}
	var all []item
	for _, d := range dirs {
		path := p.dir("results", d.Name(), "done.json")
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if raw, err := os.ReadFile(path); err == nil && json.Valid(raw) {
			all = append(all, item{info.ModTime(), raw})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].at.After(all[j].at) })
	for i, a := range all {
		if i == 40 {
			break
		}
		list = append(list, a.raw)
	}
	return list
}

func (p *paperDesk) api(w http.ResponseWriter, r *http.Request, host, act string) {
	if r.Header.Get("X-Orbit-Request") != "paper" || (r.Method == "POST" && r.Header.Get("Origin") != "http://"+host) {
		http.Error(w, "Expected an in-app request", http.StatusForbidden)
		return
	}
	reply := func(v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	bad := func(err error) { http.Error(w, err.Error(), http.StatusUnprocessableEntity) }
	q := r.URL.Query()
	if r.Method == "GET" {
		switch act {
		case "version":
			fmt.Fprint(w, p.version())
		case "films":
			out := []string{}
			dirs, _ := os.ReadDir(p.dir("films"))
			for _, d := range dirs {
				if _, err := os.Stat(p.dir("films", d.Name(), "main.js")); err == nil && safeName(d.Name()) {
					out = append(out, d.Name())
				}
			}
			reply(out)
		case "results":
			reply(p.results())
		case "next":
			p.mu.Lock()
			stale := p.key != "" && q.Get("k") != p.key
			p.mu.Unlock()
			if stale {
				http.Error(w, "A newer studio window is open", http.StatusGone)
				return
			}
			for end := time.Now().Add(20 * time.Second); time.Now().Before(end); {
				job, err := p.next()
				if err != nil {
					bad(err)
					return
				}
				if job != nil {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write(job)
					return
				}
				select {
				case <-r.Context().Done():
					return
				case <-time.After(400 * time.Millisecond):
				}
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.Method != "POST" {
		http.Error(w, "Not supported", http.StatusMethodNotAllowed)
		return
	}
	switch act {
	case "result", "done":
		id, name := q.Get("job"), q.Get("name")
		if act == "done" {
			name = "done.json"
		}
		if !safeName(id) || !safeName(name) {
			bad(errors.New("unusable name"))
			return
		}
		if err := os.MkdirAll(p.dir("results", id), 0o755); err != nil {
			bad(err)
			return
		}
		if err := save(w, r, p.dir("results", id, name), 1<<30); err != nil {
			bad(err)
			return
		}
		if act == "done" { // the saved pieces of a video are only needed until it is joined
			if raw, err := os.ReadFile(p.dir("results", id, name)); err == nil && strings.Contains(string(raw[:min(len(raw), 4000)]), `"ok":true`) {
				pieces, _ := filepath.Glob(p.dir("results", id, "part-*.bin"))
				for _, f := range pieces {
					_ = os.Remove(f)
				}
			}
		}
		reply(true)
	case "fresh": // a crashed graphics process never recovers inside the same browser
		var job map[string]any
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&job); err != nil {
			bad(err)
			return
		}
		act, _ := job["do"].(string)
		film, _ := job["film"].(string)
		id, _ := job["id"].(string)
		if p.fresh == nil || !paperActs[act] || !safeName(film) || !safeName(id) {
			bad(errors.New("no fresh window here"))
			return
		}
		job["retry"] = true
		raw, _ := json.Marshal(job)
		p.mu.Lock()
		p.again = append(p.again, raw)
		p.mu.Unlock()
		reply(true)
		time.AfterFunc(700*time.Millisecond, p.fresh)
	case "video":
		name := q.Get("name")
		stem, ok := strings.CutSuffix(name, ".mp4")
		if !ok || !safeName(name) {
			bad(errors.New("unusable name"))
			return
		}
		p.mu.Lock()
		for i := 2; ; i++ { // earlier takes are kept
			if _, err := os.Stat(p.dir("out", name)); errors.Is(err, fs.ErrNotExist) {
				break
			}
			name = fmt.Sprintf("%s take %d.mp4", stem, i)
		}
		err := save(w, r, p.dir("out", name), 16<<30)
		p.mu.Unlock()
		if err != nil {
			bad(err)
			return
		}
		reply(map[string]string{"name": name})
	case "quit": // a newer copy of the app takes over
		reply(true)
		if p.quit != nil {
			time.AfterFunc(300*time.Millisecond, p.quit)
		}
	case "note":
		var n struct {
			Film string  `json:"film"`
			At   float64 `json:"at"`
			Shot int     `json:"shot"`
			Note string  `json:"note"`
			When string  `json:"when"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&n); err != nil {
			bad(err)
			return
		}
		n.When = time.Now().Format(time.RFC3339)
		line, _ := json.Marshal(n)
		p.mu.Lock()
		defer p.mu.Unlock()
		f, err := os.OpenFile(p.dir("notes.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			bad(err)
			return
		}
		_, err = f.Write(append(line, '\n'))
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			bad(err)
			return
		}
		reply(true)
	default:
		http.NotFound(w, r)
	}
}

func (p *paperDesk) file(w http.ResponseWriter, r *http.Request, rel string) {
	parts := strings.Split(rel, "/")
	switch parts[0] {
	case "app", "engine", "films", "lib", "results", "out":
	default:
		http.NotFound(w, r)
		return
	}
	for _, s := range parts {
		if !safeName(s) {
			http.NotFound(w, r)
			return
		}
	}
	path := p.dir(parts...)
	real, err := filepath.EvalSymlinks(path)
	base, e2 := filepath.EvalSymlinks(p.root)
	if err != nil || e2 != nil || !strings.HasPrefix(real, base+string(filepath.Separator)) {
		http.NotFound(w, r)
		return
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	types := map[string]string{".js": "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8", ".html": "text/html; charset=utf-8", ".json": "application/json", ".ttf": "font/ttf", ".wav": "audio/wav", ".jpg": "image/jpeg", ".png": "image/png", ".mp4": "video/mp4", ".m4a": "audio/mp4", ".bin": "application/octet-stream", ".txt": "text/plain; charset=utf-8"}
	ext := strings.ToLower(filepath.Ext(real))
	kind, ok := types[ext]
	if !ok {
		http.NotFound(w, r)
		return
	}
	// film data is imported like code, so the page needs no bundler
	if ext == ".json" && r.Header.Get("Sec-Fetch-Dest") == "script" {
		raw, err := os.ReadFile(real)
		if err != nil || !json.Valid(raw) {
			http.Error(w, "Unreadable data", http.StatusUnprocessableEntity)
			return
		}
		w.Header().Set("Content-Type", types[".js"])
		fmt.Fprintf(w, "export default %s;\n", raw)
		return
	}
	if ext == ".html" {
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Content-Security-Policy", "default-src 'self' blob: data:; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; connect-src 'self' blob:; frame-ancestors 'self'; base-uri 'none'; form-action 'none'")
	}
	w.Header().Set("Content-Type", kind)
	http.ServeFile(w, r, real)
}

const paperBridge = `<script>(async()=>{const name=new URLSearchParams(location.search).get('add');if(!name)return;
try{notify('Bringing in '+name+'…');const r=await fetch('/paper/out/'+encodeURIComponent(name));if(!r.ok)throw Error('The video was not found.');
await importFiles([new File([await r.blob()],name,{type:'video/mp4'})]);history.replaceState(null,'','/')}catch(e){fail(e)}})()</script></body>`

func withBridge(page string) string {
	at := strings.LastIndex(page, "</body>")
	if at < 0 {
		return page
	}
	return page[:at] + paperBridge + page[at+len("</body>"):]
}

func paperHandler(host string, p *paperDesk, timeline string) http.Handler {
	studio := studioHandler(host, timeline, studioVoice)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, ours := strings.CutPrefix(r.URL.Path, "/paper/")
		if !ours {
			studio.ServeHTTP(w, r)
			return
		}
		if r.Host != host {
			http.Error(w, "Local Studio only", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		if path == "" {
			path = "app/index.html"
		}
		if act, ok := strings.CutPrefix(path, "api/"); ok {
			p.api(w, r, host, act)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "Not supported", http.StatusMethodNotAllowed)
			return
		}
		p.file(w, r, path)
	})
}

// openPaper starts a separate browser window whose drawing keeps full speed behind other windows.
func openPaper(url string) (*exec.Cmd, error) {
	if runtime.GOOS != "windows" {
		return nil, nil
	}
	store, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
		for _, app := range []string{`Google\Chrome\Application\chrome.exe`, `Microsoft\Edge\Application\msedge.exe`} {
			exe := filepath.Join(os.Getenv(v), app)
			if os.Getenv(v) == "" {
				continue
			}
			if _, err := os.Stat(exe); err != nil {
				continue
			}
			c := exec.Command(exe, "--app="+url, "--user-data-dir="+filepath.Join(store, "OrbitForge", "paper-studio"), "--no-first-run", "--no-default-browser-check", "--disable-sync", "--window-size=1500,900",
				"--disable-background-timer-throttling", "--disable-backgrounding-occluded-windows", "--disable-renderer-backgrounding", "--disable-features=CalculateNativeWinOcclusion", "--autoplay-policy=no-user-gesture-required", "--disable-domain-blocking-for-3d-apis")
			return c, c.Start()
		}
	}
	return nil, exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
}

func paperCLI(args []string) error {
	quiet := len(args) == 1 && args[0] == "-no-open"
	if len(args) > 0 && !quiet {
		return fmt.Errorf("use paper [-no-open]")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	root := filepath.Join(filepath.Dir(exe), "paper")
	if err = unpackPaper(filepath.Dir(exe)); err != nil {
		return err
	}
	for _, d := range []string{"jobs", "results", "out", "inbox"} {
		if err = os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			return err
		}
	}
	host := "127.0.0.1:" + paperPort
	url := "http://" + host + "/paper/"
	listener, err := net.Listen("tcp4", host)
	if err != nil && !quiet {
		if ask, e := http.NewRequest("POST", url+"api/quit", nil); e == nil {
			ask.Header.Set("X-Orbit-Request", "paper")
			ask.Header.Set("Origin", "http://"+host)
			c := http.Client{Timeout: 2 * time.Second}
			if r, e := c.Do(ask); e == nil {
				r.Body.Close()
				for i := 0; i < 20 && err != nil && r.StatusCode == 200; i++ {
					time.Sleep(300 * time.Millisecond)
					listener, err = net.Listen("tcp4", host)
				}
			}
		}
	}
	if err != nil {
		c := http.Client{Timeout: 2 * time.Second}
		if r, e := c.Get(url + "app/index.html"); e == nil {
			r.Body.Close()
			if r.StatusCode == 200 {
				fmt.Println("Paper Studio is already running. Opening its window.")
				_, e = openPaper(url)
				return e
			}
		}
		return err
	}
	defer listener.Close()
	page, err := editorPage(object{})
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "orbit-paper-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	timeline := filepath.Join(tmp, "timeline.html")
	if err = os.WriteFile(timeline, []byte(withBridge(page)), 0o600); err != nil {
		return err
	}
	fmt.Println("Orbit Forge Paper Studio", url)
	fmt.Println("Keep this window open. Close it to stop the studio.")
	desk := &paperDesk{root: root}
	desk.resume()
	// The studio owns one browser with a profile of its own. Only that one is ever closed.
	var mine *exec.Cmd
	var lock sync.Mutex
	show := func() {
		lock.Lock()
		defer lock.Unlock()
		if mine != nil {
			_ = mine.Process.Kill()
			_ = mine.Wait()
			time.Sleep(1500 * time.Millisecond)
		}
		c, e := openPaper(url + "?k=" + desk.newKey())
		if e != nil {
			fmt.Fprintln(os.Stderr, "Open the printed address in Chrome.", e)
			c = nil
		}
		mine = c
	}
	if !quiet {
		desk.fresh = show
		show()
	}
	desk.quit = func() {
		lock.Lock()
		if mine != nil {
			_ = mine.Process.Kill()
		}
		os.RemoveAll(tmp)
		os.Exit(0)
	}
	server := http.Server{Handler: paperHandler(host, desk, timeline), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	return server.Serve(listener)
}
