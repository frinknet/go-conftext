package conftext

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseNoFrontmatter(t *testing.T) {
	doc, err := Parse([]byte("just text\nsecond line\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	main, ok := doc["main"].(map[string]any)
	if !ok {
		t.Fatalf("main missing: %#v", doc)
	}
	if main["type"] != "text" {
		t.Errorf("main type = %v, want text", main["type"])
	}
	if main["text"] != "just text\nsecond line" {
		t.Errorf("main text = %q", main["text"])
	}
}

func TestParseFrontmatterOnly(t *testing.T) {
	doc, err := Parse([]byte("---\ntitle: Hi\ncount: 3\n---\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if doc["title"] != "Hi" {
		t.Errorf("title = %v", doc["title"])
	}
	if doc["count"] != int64(3) {
		t.Errorf("count = %#v, want int64(3)", doc["count"])
	}
	if _, ok := doc["main"]; ok {
		t.Errorf("main should be omitted when empty with frontmatter: %#v", doc)
	}
}

func TestParseFrontmatterTypes(t *testing.T) {
	fm := "---\n" +
		"s: unquoted\n" +
		"dq: \"double\"\n" +
		"sq: 'single'\n" +
		"i: 42\n" +
		"f: 3.14\n" +
		"b: true\n" +
		"n: null\n" +
		"tilde: ~\n" +
		"list: [a, \"b, c\", 3]\n" +
		"block:\n  - x\n  - y\n" +
		"nested:\n  k: v\n  deeper:\n    z: 1\n" +
		"# full line comment\n" +
		"withcomment: val # inline\n" +
		"---\n"
	doc, err := Parse([]byte(fm))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checks := map[string]any{
		"s": "unquoted", "dq": "double", "sq": "single",
		"i": int64(42), "f": 3.14, "b": true, "n": nil,
		"tilde": nil, "withcomment": "val",
	}
	for k, want := range checks {
		if got := doc[k]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %#v, want %#v", k, got, want)
		}
	}
	list, ok := doc["list"].([]any)
	if !ok || len(list) != 3 || list[0] != "a" || list[1] != "b, c" || list[2] != int64(3) {
		t.Errorf("list = %#v", doc["list"])
	}
	block, ok := doc["block"].([]any)
	if !ok || len(block) != 2 || block[0] != "x" || block[1] != "y" {
		t.Errorf("block = %#v", doc["block"])
	}
	nested, ok := doc["nested"].(map[string]any)
	if !ok || nested["k"] != "v" {
		t.Errorf("nested = %#v", doc["nested"])
	}
}

func TestParseSections(t *testing.T) {
	src := "---\ntitle: T\n---\nmain body\n\n-- #a:mermaid\ngraph LR\n  X --> Y\n\n-- #b\nplain section\n"
	doc, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	a := doc["a"].(map[string]any)
	if a["type"] != "mermaid" || a["text"] != "graph LR\n  X --> Y" {
		t.Errorf("a = %#v", a)
	}
	b := doc["b"].(map[string]any)
	if b["type"] != "text" || b["text"] != "plain section" {
		t.Errorf("b = %#v", b)
	}
	order, ok := doc["_order"].([]string)
	if !ok || !reflect.DeepEqual(order, []string{"a", "b"}) {
		t.Errorf("_order = %#v", doc["_order"])
	}
}

func TestParseNestedFences(t *testing.T) {
	src := "````markdown\n```\n-- #fake\n```\n````\n-- #real\nbody\n"
	doc, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	main := doc["main"].(map[string]any)
	if !strings.Contains(main["text"].(string), "-- #fake") {
		t.Errorf("fence content not preserved: %q", main["text"])
	}
	if _, ok := doc["fake"]; ok {
		t.Errorf("fake section should not exist inside fence")
	}
	real := doc["real"].(map[string]any)
	if real["text"] != "body" {
		t.Errorf("real = %#v", real)
	}
}

func TestRoundTripPreservesLayout(t *testing.T) {
	src := "---\ntitle: T\n---\nmain body\n\n-- #a\nalpha\n\n-- #b:note\nbeta\n"
	doc, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	out, err := Serialize(doc)
	if err != nil {
		t.Fatalf("Serialize: %v", err)
	}
	// Re-parse and compare the document structure.
	doc2, err := Parse(out)
	if err != nil {
		t.Fatalf("re-Parse: %v", err)
	}
	if !reflect.DeepEqual(doc, doc2) {
		t.Errorf("round-trip mismatch:\n first=%#v\nsecond=%#v\nout=%s", doc, doc2, out)
	}
	// Order of sections in output must be a then b.
	ia := strings.Index(string(out), "-- #a")
	ib := strings.Index(string(out), "-- #b")
	if ia == -1 || ib == -1 || ia > ib {
		t.Errorf("section order not preserved:\n%s", out)
	}
}

func TestSerializePromotion(t *testing.T) {
	doc := map[string]any{
		"title": "short",
		"main":  "this is the main body",
		"long":  strings.Repeat("x", 81),
		"multi": "line1\nline2",
	}
	out, err := Serialize(doc)
	if err != nil {
		t.Fatalf("Serialize: %v", err)
	}
	s := string(out)
	if !strings.Contains(s, "title: short") {
		t.Errorf("short title should stay in frontmatter:\n%s", s)
	}
	// main is promoted out of frontmatter (written as the bare main block,
	// not a "-- #main" header, when untyped).
	if strings.Contains(s, "main:") {
		t.Errorf("main should not stay in frontmatter:\n%s", s)
	}
	if !strings.Contains(s, "this is the main body") {
		t.Errorf("main body missing:\n%s", s)
	}
	for _, promoted := range []string{"-- #long", "-- #multi"} {
		if !strings.Contains(s, promoted) {
			t.Errorf("expected %q promoted to section:\n%s", promoted, s)
		}
	}
}

func TestReservedKeyCollision(t *testing.T) {
	// Section body overrides frontmatter main.
	doc, err := Parse([]byte("---\nmain: from-yaml\n---\nfrom-body\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	main := doc["main"].(map[string]any)
	if main["text"] != "from-body" {
		t.Errorf("main = %#v, want body to win", main)
	}
}

func TestReadWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/sub/x.cft"
	doc := map[string]any{"title": "T", "main": "body"}
	if err := WriteFile(path, doc); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	got, err := ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if got["title"] != "T" {
		t.Errorf("title = %v", got["title"])
	}
}

func TestNewSection(t *testing.T) {
	m := NewSection("hello")
	if m["type"] != "text" || m["text"] != "hello" {
		t.Errorf("NewSection = %#v", m)
	}
	m2 := NewSection("x", "mermaid")
	if m2["type"] != "mermaid" {
		t.Errorf("NewSection typed = %#v", m2)
	}
}

func TestParseDuplicateSection(t *testing.T) {
	_, err := Parse([]byte("---\ntitle: T\n---\nbody\n\n-- #dup\none\n\n-- #dup\ntwo\n"))
	if err == nil {
		t.Fatal("expected duplicate section error, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate section") {
		t.Errorf("err = %v, want duplicate section", err)
	}
}
