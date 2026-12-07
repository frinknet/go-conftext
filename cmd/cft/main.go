// Command cft is the command-line front end for the go-conftext library.
// Every operation maps to a single library call; see CLI_SPEC.md.
package main

import (
	"fmt"
	"io"
	"os"

	conftext "github.com/frinknet/go-conftext/pkg/conftext"
)

const version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "--help", "-h":
		usage()
		return 0
	case "--version":
		fmt.Printf("cft %s\n", version)
		return 0
	case "fmt":
		return cmdFmt(args[1:])
	case "check":
		return cmdCheck(args[1:])
	case "get":
		return cmdGet(args[1:])
	case "section":
		return cmdSection(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "cft: unknown command %q\n", args[0])
		return 2
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `cft — Conftext (.cft) tool

usage: cft <command> [args...]

commands:
  fmt [<file>...]          canonicalize files in place (or stdin->stdout)
  check [<file>...]        validate files
  get <file> <key>         print a top-level key as YAML-subset
  section <file> <name>    print a section's text
  --help                   show this help
  --version                show version
`)
}

func readInput(path string) ([]byte, error) {
	if path == "" || path == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(path)
}

func cmdFmt(args []string) int {
	if len(args) == 0 {
		raw, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "cft: %v\n", err)
			return 1
		}
		doc, err := conftext.Parse(raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "cft: %v\n", err)
			return 1
		}
		out, err := conftext.Serialize(doc)
		if err != nil {
			fmt.Fprintf(os.Stderr, "cft: %v\n", err)
			return 1
		}
		os.Stdout.Write(out)
		return 0
	}
	code := 0
	for _, f := range args {
		if f == "-" {
			raw, _ := io.ReadAll(os.Stdin)
			doc, err := conftext.Parse(raw)
			if err != nil {
				fmt.Fprintf(os.Stderr, "cft: %v\n", err)
				code = 1
				continue
			}
			out, _ := conftext.Serialize(doc)
			os.Stdout.Write(out)
			continue
		}
		doc, err := conftext.ReadFile(f)
		if err != nil {
			fmt.Fprintf(os.Stderr, "cft: %v\n", err)
			code = 1
			continue
		}
		if err := conftext.WriteFile(f, doc); err != nil {
			fmt.Fprintf(os.Stderr, "cft: %v\n", err)
			code = 1
		}
	}
	return code
}

func cmdCheck(args []string) int {
	if len(args) == 0 {
		raw, _ := io.ReadAll(os.Stdin)
		if _, err := conftext.Parse(raw); err != nil {
			fmt.Fprintf(os.Stderr, "cft: %v\n", err)
			return 1
		}
		return 0
	}
	code := 0
	for _, f := range args {
		if _, err := conftext.ReadFile(f); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", f, err)
			code = 1
			continue
		}
		fmt.Printf("%s: ok\n", f)
	}
	return code
}

func cmdGet(args []string) int {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "cft: get requires <file> <key>")
		return 2
	}
	doc, err := conftext.ReadFile(args[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "cft: %v\n", err)
		return 1
	}
	v, ok := doc[args[1]]
	if !ok {
		fmt.Fprintf(os.Stderr, "cft: key %q not found\n", args[1])
		return 1
	}
	out, err := conftext.Serialize(map[string]any{args[1]: v})
	if err != nil {
		fmt.Fprintf(os.Stderr, "cft: %v\n", err)
		return 1
	}
	os.Stdout.Write(out)
	return 0
}

func cmdSection(args []string) int {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "cft: section requires <file> <name>")
		return 2
	}
	doc, err := conftext.ReadFile(args[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "cft: %v\n", err)
		return 1
	}
	v, ok := doc[args[1]]
	if !ok {
		fmt.Fprintf(os.Stderr, "cft: section %q not found\n", args[1])
		return 1
	}
	if m, ok := v.(map[string]any); ok {
		if txt, ok := m["text"].(string); ok {
			fmt.Println(txt)
			return 0
		}
	}
	fmt.Fprintf(os.Stderr, "cft: section %q has no text\n", args[1])
	return 1
}
