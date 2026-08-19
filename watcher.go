package main

import (
	"io/fs"
	"path/filepath"
	"sort"
	"time"
)

// fileState is the small amount of metadata fwatch compares between scans.
type fileState struct {
	Size int64
	Mod  time.Time
}

// Snapshot maps a path relative to the watched root onto its last known state.
type Snapshot map[string]fileState

// Scan walks root and records every regular file it finds. The .git directory
// is skipped so repository churn does not flood the event stream.
func Scan(root string) (Snapshot, error) {
	snap := Snapshot{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		snap[path] = fileState{Size: info.Size(), Mod: info.ModTime()}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return snap, nil
}

// Event is one change observed between two snapshots.
type Event struct {
	Path string    `json:"path"`
	Op   string    `json:"op"`
	At   time.Time `json:"at"`
}

// Diff compares two snapshots and returns create, modify and delete events
// sorted by path so the output order stays stable between runs.
func Diff(prev, cur Snapshot) []Event {
	now := time.Now()
	events := make([]Event, 0, len(cur))
	for path, state := range cur {
		old, ok := prev[path]
		switch {
		case !ok:
			events = append(events, Event{Path: path, Op: "create", At: now})
		case old.Size != state.Size || !old.Mod.Equal(state.Mod):
			events = append(events, Event{Path: path, Op: "modify", At: now})
		}
	}
	for path := range prev {
		if _, ok := cur[path]; !ok {
			events = append(events, Event{Path: path, Op: "delete", At: now})
		}
	}
	sort.Slice(events, func(i, j int) bool { return events[i].Path < events[j].Path })
	return events
}
