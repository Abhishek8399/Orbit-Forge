package main

import (
	"archive/zip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPaperDesk(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"jobs", "results", "out", "app", "films/one"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put := func(name, text string) {
		p := filepath.Join(root, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-time.Minute)
		_ = os.Chtimes(p, old, old)
	}
	put("films/one/lines.json", `{"a":1}`)
	put("jobs/a.json", `{"do":"sheet","film":"one"}`)
	put("jobs/b.json", `{"do":"shell","film":"one"}`)
	put("jobs/c.json", `{"do":"sheet","film":"../x"}`)
	put("secret.txt", "no")
	host := "127.0.0.1:1"
	p := &paperDesk{root: root, fresh: func() {}}
	h := paperHandler(host, p, filepath.Join(root, "none.html"))
	ask := func(method, path, body string, head map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		for k, v := range head {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	app := map[string]string{"X-Orbit-Request": "paper", "Origin": "http://" + host}
	if w := ask("GET", "/paper/api/next", "", app); w.Code != 200 || !strings.Contains(w.Body.String(), `"id":"a"`) {
		t.Fatal("first job", w.Code, w.Body)
	}
	if j, err := p.next(); err != nil || j != nil {
		t.Fatal("unsafe jobs must not be handed out", string(j), err)
	}
	for _, id := range []string{"b", "c"} {
		if raw, err := os.ReadFile(filepath.Join(root, "results", id, "done.json")); err != nil || !strings.Contains(string(raw), "unknown") {
			t.Fatal(id, err, string(raw))
		}
	}
	for _, bad := range []string{"/paper/secret.txt", "/paper/films/../secret.txt", "/paper/films/%2e%2e/secret.txt", "/paper/jobs/a.json", `/paper/films/..%5csecret.txt`} {
		if w := ask("GET", bad, "", nil); w.Code == 200 {
			t.Fatal("served", bad)
		}
	}
	if w := ask("GET", "/paper/films/one/lines.json", "", map[string]string{"Sec-Fetch-Dest": "script"}); !strings.HasPrefix(w.Body.String(), "export default") {
		t.Fatal("data module", w.Body)
	}
	if w := ask("POST", "/paper/api/done?job=a", "{}", map[string]string{"X-Orbit-Request": "paper", "Origin": "http://evil.example"}); w.Code != http.StatusForbidden {
		t.Fatal("foreign page accepted")
	}
	for _, bad := range []string{"result?job=..&name=x.jpg", "result?job=a&name=..%2Fx", "video?name=x.exe"} {
		if w := ask("POST", "/paper/api/"+bad, "x", app); w.Code == 200 {
			t.Fatal("accepted", bad)
		}
	}
	if w := ask("POST", "/paper/api/fresh?job=a", `{"id":"a","do":"still","film":"one"}`, app); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if w := ask("GET", "/paper/api/next", "", app); !strings.Contains(w.Body.String(), `"retry":true`) {
		t.Fatal("job must be repeated", w.Body)
	}
	key := p.newKey()
	if w := ask("GET", "/paper/api/next", "", app); w.Code != http.StatusGone {
		t.Fatal("old window still gets work")
	}
	put("jobs/d.json", `{"do":"info","film":"one"}`)
	if w := ask("GET", "/paper/api/next?k="+key, "", app); w.Code != 200 {
		t.Fatal("new window gets no work", w.Code)
	}
	for range 2 {
		if w := ask("POST", "/paper/api/video?name=Film.mp4", "movie", app); w.Code != 200 {
			t.Fatal(w.Body)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "out", "Film take 2.mp4")); err != nil {
		t.Fatal("earlier take must be kept")
	}
}

func TestPaperResume(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"jobs", "results/cut", "results/fin", "results/pic"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for f, s := range map[string]string{"jobs/cut.json": `{"do":"video","film":"one"}`, "jobs/fin.json": `{"do":"video","film":"one"}`, "jobs/pic.json": `{"do":"sheet","film":"one"}`, "results/fin/done.json": `{"ok":true}`, "results/cut/part-a-000.bin": "x"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 5; i++ {
		p := &paperDesk{root: root}
		p.resume()
		job, err := p.next()
		if err != nil || (i < 3) != strings.Contains(string(job), `"id":"cut"`) {
			t.Fatal(i, string(job), err)
		}
	}
}

func TestPaperInbox(t *testing.T) {
	root := t.TempDir()
	p := &paperDesk{root: root}
	_ = os.MkdirAll(filepath.Join(root, "inbox"), 0o755)
	pack := func(name, inside string) {
		f, _ := os.Create(filepath.Join(root, "inbox", name))
		z := zip.NewWriter(f)
		w, _ := z.Create(inside)
		_, _ = w.Write([]byte("x"))
		_ = z.Close()
		_ = f.Close()
		old := time.Now().Add(-time.Minute)
		_ = os.Chtimes(f.Name(), old, old)
	}
	pack("a.zip", "films/one/main.js")
	pack("b.zip", "../out.js")
	pack("c.zip", "films/one/run.exe")
	pack("d.zip", "jobs/a.json")
	p.unpackInbox()
	if _, err := os.Stat(filepath.Join(root, "films", "one", "main.js")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"b", "c", "d"} {
		if raw, _ := os.ReadFile(filepath.Join(root, "inbox", bad+".zip.txt")); !strings.HasPrefix(string(raw), "stopped") {
			t.Fatal(bad, string(raw))
		}
	}
	for _, f := range []string{"../out.js", "films/one/run.exe", "jobs/a.json"} {
		if _, err := os.Stat(filepath.Join(root, f)); err == nil {
			t.Fatal("unpacked", f)
		}
	}
}
