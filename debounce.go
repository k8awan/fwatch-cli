package main

import (
	"sort"
	"time"
)

// Debouncer holds events until their path has been quiet for the whole window.
type Debouncer struct {
	window  time.Duration
	pending map[string]Event
}

// NewDebouncer returns a debouncer that releases events after window of quiet.
func NewDebouncer(window time.Duration) *Debouncer {
	return &Debouncer{window: window, pending: map[string]Event{}}
}

// Add records an event for its path. A create followed by a delete collapses
// to nothing because the file never really appeared, and a create followed by
// a modify stays a create so callers see the first meaningful operation.
func (d *Debouncer) Add(ev Event) {
	if held, ok := d.pending[ev.Path]; ok {
		switch {
		case held.Op == "create" && ev.Op == "delete":
			delete(d.pending, ev.Path)
			return
		case held.Op == "create" && ev.Op == "modify":
			return
		}
	}
	d.pending[ev.Path] = ev
}

// Flush releases every event whose quiet window has elapsed at now.
func (d *Debouncer) Flush(now time.Time) []Event {
	ready := make([]Event, 0, len(d.pending))
	for path, ev := range d.pending {
		if now.Sub(ev.At) < d.window {
			continue
		}
		ready = append(ready, ev)
		delete(d.pending, path)
	}
	sort.Slice(ready, func(i, j int) bool { return ready[i].Path < ready[j].Path })
	return ready
}

// Pending reports how many paths are still waiting for their quiet window.
func (d *Debouncer) Pending() int { return len(d.pending) }
