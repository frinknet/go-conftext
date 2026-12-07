# Conftext CLI (`cft`) Specification v1.0

The `cft` command is the command-line front end for the `go-conftext`
library (package `conftext`). It is a thin wrapper: every operation maps to a
single library call, so the CLI never reimplements parsing or serialization.

## Build

    go build -o cft ./cmd/cft

## Global

    cft [--help] [--version] <command> [args...]

- `--help`    print usage and exit 0.
- `--version` print `cft <version>` and exit 0.
- Unknown command: print `cft: unknown command "<cmd>"` to stderr, exit 2.
- All read/parse/serialize errors print `cft: <err>` to stderr, exit 1.

## Commands

### `cft fmt [<file>...]`

Serialize each file and rewrite it in canonical Conftext form.

- No `<file>`: read stdin, write the formatted result to stdout.
- `<file>`: rewrite the file in place via `conftext.WriteFile` (atomic
  temp-file rename). Print nothing on success.
- `-` as a file name: read stdin, write to stdout.
- Exit 0 on success, 1 on the first error (remaining files are still
  processed; exit code reflects that any error occurred).

### `cft check [<file>...]`

Validate each file without writing.

- No `<file>`: read stdin, validate, print nothing on success.
- On success: print `<file>: ok` (or nothing for stdin), exit 0.
- On failure: print `<file>: <err>` to stderr, exit 1. Continue checking
  remaining files; exit 1 if any failed.

### `cft get <file> <key>`

Print the value of a top-level key as canonical YAML-subset.

- Missing key: print `cft: key "<key>" not found` to stderr, exit 1.
- Section values (`{"type","text"}`) print as `type: <t>\ntext: <txt>`.

### `cft section <file> <name>[:<type>]`

Print one section's text (the `text` field of `doc[name]`).

- Missing section: `cft: section "<name>" not found`, exit 1.
- `:type` is accepted for symmetry with `-- #name:type` but does not filter;
  the section name selects the block.

## Section-level metadata (v1)

A section is exactly `{type, text}` (2 keys). That signature is how writes
detect a section; a map with extra keys is metadata, not a section, and is
serialized as frontmatter.

`text` is an ordinary key: the unnamed first body (text before any `-- #`
header) hydrates into `doc["text"]` as `{"type","text"}`, but a `text` key in
frontmatter is not special and follows the same promotion rule as any other
string (short stays, `\n` or >80 chars becomes a `-- #text` section).

## Exit codes

    0  success
    1  runtime / parse / validation error
    2  usage error (unknown command, missing args)