# go-conftext

A standard-library-only Go implementation of the Conftext (`.cft`)
encapsulation format, plus the `cft` command-line front end.

A `.cft` file combines a tight YAML-subset frontmatter block with unindented,
multi-section text blocks. It deserializes into a single unified
`map[string]any`.

## Layout

```
conftext.go          package conftext: the library entry point (stable import path)
cmd/cft/main.go      package main: the cft CLI
pkg/conftext/        package conftext: implementation, tests, and benchmarks
test/                unit.sh, e2e.sh, load.sh and e2e fixtures
```

The root package re-exports `pkg/conftext`, so both
`github.com/frinknet/go-conftext` and
`github.com/frinknet/go-conftext/pkg/conftext` expose the same API.

## Library

```go
import conftext "github.com/frinknet/go-conftext"

doc, err := conftext.ReadFile("article.cft")   // parse from disk
out, err := conftext.Serialize(doc)            // canonical bytes
err := conftext.WriteFile("out.cft", doc)      // atomic temp-file rename
```

- `Parse([]byte) (map[string]any, error)` / `Serialize(map[string]any) ([]byte, error)`
- `ReadFile` / `WriteFile` (atomic temp-file rename)
- `Section` type and `NewSection(text, type...)` constructor
- Frontmatter: unquoted / `"double"` / `'single'` strings, `int64`,
  `float64`, `bool`, `null`/`~`, inline lists, indented block lists, indented
  nested maps, full-line and inline comments. Block scalars (`|`, `>`), anchors
  (`&`), aliases (`*`), and type tags (`!!`) are rejected.
- `-- #name[:type]` section headers at column 0; `type` defaults to `text`.
- A section is exactly `{type, text}` (2 keys). That signature is how writes
  detect a section; a map with extra keys is metadata, not a section, and is
  serialized as frontmatter.
- The unnamed first body hydrates into `doc["text"]` as `{"type","text"}`; an
  explicit `-- #text:<type>` header is preserved on write.
- CommonMark fence awareness (``` / ~~~, matching char and >= length).
- `_order` tracking preserves layout on round-trip.
- Duplicate section headers return a clear error.
- On write, any multi-line (`\n`) string is promoted out of frontmatter into a
  `-- #section` block; long single-line strings stay in frontmatter. `text` is
  an ordinary key: a short `text` string stays in frontmatter, and only the
  unnamed first body (the text before any `-- #` header) hydrates into
  `doc["text"]` as `{"type","text"}`.

## CLI (`cft`)

Build (no host Go toolchain needed — runs in Docker):

```sh
sh test/unit.sh        # gofmt + go vet + go test, in a golang container
go build -o cft ./cmd/cft
```

```
cft [--help] [--version] <command> [args...]

  fmt [<file>...]     canonicalize files in place (or stdin -> stdout)
  check [<file>...]   validate files, print "<file>: ok"
  get <file> <key>    print a top-level key as YAML-subset
  section <file> <name>[:<type>]   print a section's text
```

Exit codes: `0` success, `1` runtime/parse/validation error, `2` usage error.

## Testing

```sh
sh test/unit.sh    # unit tests in a golang container (no host Go)
sh test/e2e.sh     # builds cft in Docker, asserts exact CLI bytes
sh test/load.sh    # bounded concurrent Parse/Serialize load (throughput + latency)
```

Both scripts use the `golang:1.26-alpine` image (override with
`GOLANG_IMAGE=...`). `load.sh` drives the library in-process (no server, no
port); tune with `DURATION`, `WORKERS`, `LOAD_SECTIONS`, and
`LOAD_SCENARIO=fmt|check`.

## Benchmarks

```sh
docker run --rm -v "$PWD":/src -w /src -e GOCACHE=/tmp/gocache \
  -e GOFLAGS=-mod=mod golang:1.26-alpine \
  go test -bench=. -benchmem ./pkg/conftext
```
