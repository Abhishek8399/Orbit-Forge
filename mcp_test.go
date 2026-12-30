package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestDesktopConnector(t *testing.T) {
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","method":"initialize","id":1,"params":{"protocolVersion":"2025-11-25"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","method":"resources/read","id":"a","params":{"uri":"ui://orbit-forge/cut-room.html"}}`,
		`{"jsonrpc":"2.0","method":"resources/read","id":3,"params":{"uri":"file:///etc/passwd"}}`,
		`{"jsonrpc":"2.0","method":"tools/list","id":4}`,
		`{"jsonrpc":"2.0","method":"other","id":5}`,
	}, "\n")
	var out bytes.Buffer
	required(t, serveEditor(strings.NewReader(in), &out, nil))
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatal("expected one response per request")
	}
	for i, line := range lines {
		var r object
		required(t, json.Unmarshal([]byte(line), &r))
		if r["jsonrpc"] != "2.0" || ((i == 2 || i == 4) != (r["error"] != nil)) {
			t.Fatal("invalid response", i)
		}
	}
	if !strings.Contains(lines[1], appType) || !strings.Contains(lines[1], "Orbit3D") || !strings.Contains(lines[3], editorURI) {
		t.Fatal("editor API not linked")
	}
}
func TestLocalEditorIsolation(t *testing.T) {
	s := &localShow{demo: []byte("local")}
	view, e := s.call("open_editor", nil)
	required(t, e)
	id := view["session"]
	if _, e := s.call("orbit_media", object{"session": "different", "offset": 0.}); e == nil {
		t.Fatal("foreign session read")
	}
	if _, e := s.call("orbit_media", object{"session": id, "offset": -1.}); e == nil {
		t.Fatal("invalid offset")
	}
	if _, e := s.call("orbit_edit", object{"session": id, "op": "shell"}); e == nil {
		t.Fatal("unrecognized operation")
	}
	_, e = s.call("orbit_edit", object{"session": id, "op": "select", "value": 1.})
	required(t, e)
	changes, e := s.call("orbit_pull", object{"session": id, "after": 0.})
	required(t, e)
	if len(changes["commands"].([]editCommand)) != 1 {
		t.Fatal(changes)
	}
	_, e = s.call("open_editor", nil)
	required(t, e)
	if _, e = s.call("orbit_pull", object{"session": id, "after": 0.}); e == nil {
		t.Fatal("expired session")
	}
	good, e := cutFiles.ReadFile("films/home.json")
	required(t, e)
	required(t, safePreview(good))
	for _, o := range []string{`{"shape":"obj","file":"take.obj"}`, `{"shape":"group","children":[{"shape":"obj"}]}`, `{"shape":"sphere","array":{"count":2048}}`} {
		p := fmt.Sprintf(`{"version":2,"width":640,"height":360,"fps":24,"detail":12,"shots":[{"id":"bad","objects":[%s]}]}`, o)
		if safePreview([]byte(p)) == nil {
			t.Fatal("unsafe preview accepted")
		}
	}
	page, e := editorPage(object{"name": "</script><script>injection()</script>"})
	required(t, e)
	if strings.Contains(page, "<script>injection()") || strings.Contains(page, "/* ORBIT_SCRIPT */") {
		t.Fatal("unsafe template expansion")
	}
}
