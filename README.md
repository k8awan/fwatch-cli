# fwatch-cli

fwatch walks a directory tree on a timer and prints debounced create, modify
and delete events. It is a small Go exercise: standard library only, no cgo,
and the whole watcher is a polling loop you can read in one sitting.

## Quick start

```
git clone https://github.com/k8awan/fwatch-cli
cd fwatch-cli
go run . src/ --debounce 200ms
```

A short session against a source directory:

```
$ go run . src/ --debounce 200ms
watching src/ every 100ms (quiet window 200ms)
modify src/main.go
create src/notes.txt
delete src/notes.txt
```

## Flags

| Flag | Default | What it does |
| --- | --- | --- |
| `--debounce` | `200ms` | Quiet window per path before an event is released. `0` emits immediately. |
| `--interval` | `100ms` | Pause between directory scans. Lower values catch faster edits. |
| `--http` | empty | POST each released batch as a JSON array to this URL. |
| `--once` | `false` | Print the current file count and exit instead of watching. |

The directory to watch is the only positional argument.

## Output format

Each released event is one line: the operation, padded to six characters,
followed by the path as reported by the scan.

```
create src/a.txt
modify src/a.txt
delete src/a.txt
```

With `--http` the same batch is sent as JSON:

```
[{"path":"src/a.txt","op":"create","at":"2024-05-02T10:11:12Z"}]
```

A create that is followed by a delete inside the quiet window collapses to
nothing, and a create followed by a modify stays a create.

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Interrupted with Ctrl-C, or `--once` finished. |
| `1` | Bad flags, scan failure, or a failed HTTP post. |

## Tests

```
go test ./...
```

The tests build temporary trees, so they do not touch your working copy.

## Caveats

Polling misses changes that start and finish between two scans, and `.git` is
skipped on purpose. Nothing here follows symlinks into other trees.
