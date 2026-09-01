package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "fwatch:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("fwatch", flag.ContinueOnError)
	debounce := fs.Duration("debounce", 200*time.Millisecond, "quiet window before a change is emitted")
	interval := fs.Duration("interval", 100*time.Millisecond, "pause between directory scans")
	endpoint := fs.String("http", "", "URL that receives each batch as a JSON POST")
	once := fs.Bool("once", false, "print the initial file count and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: fwatch <dir> [flags]")
	}
	if *debounce < 0 || *interval <= 0 {
		return fmt.Errorf("debounce must be >= 0 and interval must be > 0")
	}
	root := fs.Arg(0)

	prev, err := Scan(root)
	if err != nil {
		return err
	}
	if *once {
		fmt.Printf("%d files under %s\n", len(prev), root)
		return nil
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fmt.Printf("watching %s every %s (quiet window %s)\n", root, *interval, *debounce)
	deb := NewDebouncer(*debounce)
	client := &http.Client{Timeout: 5 * time.Second}
	ticker := time.NewTicker(*interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			cur, err := Scan(root)
			if err != nil {
				return err
			}
			for _, ev := range Diff(prev, cur) {
				deb.Add(ev)
			}
			prev = cur
			ready := deb.Flush(time.Now())
			if len(ready) == 0 {
				continue
			}
			if err := emit(ready, *endpoint, client); err != nil {
				return err
			}
		}
	}
}

// emit prints one line per event and, when endpoint is set, posts the batch.
func emit(events []Event, endpoint string, client *http.Client) error {
	for _, ev := range events {
		fmt.Printf("%-6s %s\n", ev.Op, ev.Path)
	}
	if endpoint == "" {
		return nil
	}
	body, err := json.Marshal(events)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("event post returned %s", resp.Status)
	}
	return nil
}
