package conftext

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseNoFrontmatter(t *testing.T) {
	doc, err := Parse([]byte("just text\nsecond line\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	text, ok := doc["text"].(map[string]any)
	if !ok {
		t.Fatalf("text missing: %#v", doc)
	}
	if text["type"] != "text" {
		t.Errorf("text type = %v, want text", text["type"])
	}
	if text["text"] != "just text\nsecond line" {
		t.Errorf("text body = %q", text["text"])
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
	if _, ok := doc["text"]; ok {
		t.Errorf("text should be omitted when empty with frontmatter: %#v", doc)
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
	main := doc["text"].(map[string]any)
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

func TestSerializeIdempotent(t *testing.T) {
	// Serialize must be byte-stable: a second round-trip through Parse+Serialize
	// reproduces the exact same bytes. This guards the section-ordering rewrite.
	src := "---\ntitle: T\ncount: 3\ntags: [a, b]\n---\nmain body\n\n-- #z\nlast\n\n-- #a:note\nalpha\n\n-- #m\nmiddle\n"
	doc, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	out1, err := Serialize(doc)
	if err != nil {
		t.Fatalf("Serialize: %v", err)
	}
	doc2, err := Parse(out1)
	if err != nil {
		t.Fatalf("re-Parse: %v", err)
	}
	out2, err := Serialize(doc2)
	if err != nil {
		t.Fatalf("re-Serialize: %v", err)
	}
	if !bytes.Equal(out1, out2) {
		t.Errorf("serialize not idempotent:\n first=%q\nsecond=%q", out1, out2)
	}
}

func TestSerializePromotion(t *testing.T) {
	doc := map[string]any{
		"title": "short",
		"body":  "this is the main body",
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
	// "body" is not special: a short string stays in frontmatter.
	if !strings.Contains(s, "body: this is the main body") {
		t.Errorf("short body should stay in frontmatter:\n%s", s)
	}
	// A long single-line string stays in frontmatter; only multi-line strings
	// are promoted to sections.
	if !strings.Contains(s, "long: "+strings.Repeat("x", 81)) {
		t.Errorf("long single-line string should stay in frontmatter:\n%s", s)
	}
	for _, promoted := range []string{"-- #multi"} {
		if !strings.Contains(s, promoted) {
			t.Errorf("expected %q promoted to section:\n%s", promoted, s)
		}
	}
	if strings.Contains(s, "-- #long") {
		t.Errorf("long single-line string should not be promoted to a section:\n%s", s)
	}
}

func TestTextIsOrdinaryKey(t *testing.T) {
	// "text" is no longer special: a short text string stays in frontmatter,
	// and only the unnamed first body hydrates into "text".
	doc := map[string]any{"text": "short body"}
	out, err := Serialize(doc)
	if err != nil {
		t.Fatalf("Serialize: %v", err)
	}
	if !strings.Contains(string(out), "text: short body") {
		t.Errorf("short text should stay in frontmatter:\n%s", out)
	}
}

func TestReservedKeyCollision(t *testing.T) {
	// A "text" section body overrides a frontmatter text of the same name.
	doc, err := Parse([]byte("---\ntext: from-yaml\n---\nfrom-body\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	main := doc["text"].(map[string]any)
	if main["text"] != "from-body" {
		t.Errorf("text = %#v, want body to win", main)
	}
}

func TestReadWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/sub/x.cft"
	doc := map[string]any{"title": "T", "body": "body"}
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
	if got["body"] != "body" {
		t.Errorf("body = %v", got["body"])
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

func TestSectionSignature(t *testing.T) {
	// A map with "type" and "text" string keys is a section (the signature).
	doc := map[string]any{
		"title": "T",
		"a":     map[string]any{"type": "mermaid", "text": "graph LR\n  X --> Y"},
		"b":     map[string]any{"type": "text", "text": "plain"},
	}
	out, err := Serialize(doc)
	if err != nil {
		t.Fatalf("Serialize: %v", err)
	}
	s := string(out)
	for _, want := range []string{"-- #a:mermaid", "-- #b"} {
		if !strings.Contains(s, want) {
			t.Errorf("expected %q in output:\n%s", want, s)
		}
	}
	doc2, err := Parse(out)
	if err != nil {
		t.Fatalf("re-Parse: %v", err)
	}
	a := doc2["a"].(map[string]any)
	if a["type"] != "mermaid" || a["text"] != "graph LR\n  X --> Y" {
		t.Errorf("a = %#v", a)
	}
}

func TestTypedTextBodyRoundTrip(t *testing.T) {
	src := "---\ntitle: T\n---\n-- #text:mermaid\ngraph LR\n  X --> Y\n"
	doc, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	body, ok := doc["text"].(map[string]any)
	if !ok {
		t.Fatalf("text missing: %#v", doc)
	}
	if body["type"] != "mermaid" || body["text"] != "graph LR\n  X --> Y" {
		t.Errorf("text = %#v", body)
	}
	out, err := Serialize(doc)
	if err != nil {
		t.Fatalf("Serialize: %v", err)
	}
	if !strings.Contains(string(out), "-- #text:mermaid") {
		t.Errorf("typed text header should survive write:\n%s", out)
	}
	doc2, err := Parse(out)
	if err != nil {
		t.Fatalf("re-Parse: %v", err)
	}
	if !reflect.DeepEqual(doc, doc2) {
		t.Errorf("round-trip mismatch:\n first=%#v\nsecond=%#v\nout=%s", doc, doc2, out)
	}
}

func TestThreeKeyMapIsMetadata(t *testing.T) {
	// A map with extra keys beyond {type,text} is metadata, not a section.
	doc := map[string]any{
		"title": "T",
		"meta1": map[string]any{"type": "text", "text": "x", "extra": "y"},
	}
	out, err := Serialize(doc)
	if err != nil {
		t.Fatalf("Serialize: %v", err)
	}
	s := string(out)
	if strings.Contains(s, "-- #meta1") {
		t.Errorf("3-key map should not be a section:\n%s", s)
	}
	if !strings.Contains(s, "meta1:") {
		t.Errorf("3-key map should serialize as frontmatter:\n%s", s)
	}
}

func TestParseEmpty(t *testing.T) {
	doc, err := Parse([]byte(""))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(doc) != 0 {
		t.Errorf("empty input should yield empty doc: %#v", doc)
	}
}

func TestFrontmatterTextKeyNoBody(t *testing.T) {
	// A frontmatter text: key with no body: empty body is omitted, text: stays.
	doc, err := Parse([]byte("---\ntext: from-yaml\n---\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if doc["text"] != "from-yaml" {
		t.Errorf("text = %#v, want frontmatter value", doc["text"])
	}
}

func TestWriteFileCleansTempOnRenameFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.cft")
	// Make the target path a directory so os.Rename fails.
	if err := os.Mkdir(path, 0755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	err := WriteFile(path, map[string]any{"title": "T"})
	if err == nil {
		t.Fatal("expected WriteFile to fail when target is a directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".cft-") {
			t.Errorf("temp file %q not cleaned up", e.Name())
		}
	}
}

func TestWriteFileCleansTempOnHookFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.cft")
	writeFileHooks.afterTempCreate = func(string) error {
		return errors.New("forced")
	}
	defer func() { writeFileHooks.afterTempCreate = nil }()
	err := WriteFile(path, map[string]any{"title": "T"})
	if err == nil {
		t.Fatal("expected WriteFile to fail via hook")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".cft-") {
			t.Errorf("temp file %q not cleaned up", e.Name())
		}
	}
}
