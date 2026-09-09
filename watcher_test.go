package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestScanSkipsGitMetadata(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "a.txt"), "one")
	mustWrite(t, filepath.Join(root, ".git", "config"), "ignored")

	snap, err := Scan(root)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(snap) != 1 {
		t.Fatalf("want 1 tracked file, got %d", len(snap))
	}
}

func TestDiffReportsCreateModifyDelete(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "keep.txt"), "one")
	mustWrite(t, filepath.Join(root, "gone.txt"), "bye")

	before, err := Scan(root)
	if err != nil {
		t.Fatalf("first scan: %v", err)
	}
	mustWrite(t, filepath.Join(root, "keep.txt"), "one and two")
	mustWrite(t, filepath.Join(root, "new.txt"), "fresh")
	if err := os.Remove(filepath.Join(root, "gone.txt")); err != nil {
		t.Fatalf("remove: %v", err)
	}
	after, err := Scan(root)
	if err != nil {
		t.Fatalf("second scan: %v", err)
	}

	got := map[string]string{}
	for _, ev := range Diff(before, after) {
		got[filepath.Base(ev.Path)] = ev.Op
	}
	want := map[string]string{"keep.txt": "modify", "new.txt": "create", "gone.txt": "delete"}
	for name, op := range want {
		if got[name] != op {
			t.Errorf("%s: want %s, got %q", name, op, got[name])
		}
	}
}

func TestDebouncerCollapsesCreateThenDelete(t *testing.T) {
	now := time.Now()
	deb := NewDebouncer(100 * time.Millisecond)
	deb.Add(Event{Path: "tmp.txt", Op: "create", At: now})
	deb.Add(Event{Path: "tmp.txt", Op: "delete", At: now})

	if deb.Pending() != 0 {
		t.Fatalf("want empty pending set, got %d", deb.Pending())
	}
	if ready := deb.Flush(now.Add(time.Second)); len(ready) != 0 {
		t.Fatalf("want no events, got %d", len(ready))
	}
}

func TestDebouncerWaitsForQuietWindow(t *testing.T) {
	now := time.Now()
	deb := NewDebouncer(100 * time.Millisecond)
	deb.Add(Event{Path: "a.txt", Op: "modify", At: now})

	if ready := deb.Flush(now.Add(50 * time.Millisecond)); len(ready) != 0 {
		t.Fatalf("event released too early: %d", len(ready))
	}
	ready := deb.Flush(now.Add(150 * time.Millisecond))
	if len(ready) != 1 || ready[0].Path != "a.txt" {
		t.Fatalf("want one event for a.txt, got %+v", ready)
	}
}

func TestEmitPostsJSONBatch(t *testing.T) {
	var received []Event
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("want POST, got %s", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	events := []Event{{Path: "src/main.go", Op: "modify", At: time.Now()}}
	if err := emit(events, server.URL, server.Client()); err != nil {
		t.Fatalf("emit: %v", err)
	}
	if len(received) != 1 || received[0].Op != "modify" {
		t.Fatalf("unexpected payload: %+v", received)
	}
}
