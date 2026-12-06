# go-conftext

A standard-library-only Go implementation of the Conftext (`.cft`)
encapsulation format, plus the `cft` command-line front end.

A `.cft` file combines a tight YAML-subset frontmatter block with unindented,
multi-section text blocks. It deserializes into a single unified
`map[string]any`.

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
- CommonMark fence awareness (``` / ~~~, matching char and >= length).
- `_order` tracking preserves layout on round-trip.
- Duplicate section headers return a clear error.
- On write, `main`, any `\n` string, or any string > 80 chars is promoted out
  of frontmatter into a `-- #section` block.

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
```

Both scripts use the `golang:1.26-alpine` image (override with
`GOLANG_IMAGE=...`).
