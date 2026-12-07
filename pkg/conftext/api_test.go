package conftext_test

import (
	"testing"

	conftext "github.com/frinknet/go-conftext"
	lib "github.com/frinknet/go-conftext/pkg/conftext"
)

// TestStableImportPath pins the public surface: the root package must keep
// re-exporting the library API so existing importers do not break.
func TestStableImportPath(t *testing.T) {
	raw := []byte("---\ntitle: T\n---\nhello\n")

	doc, err := conftext.Parse(raw)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	viaRoot, err := conftext.Serialize(doc)
	if err != nil {
		t.Fatalf("Serialize: %v", err)
	}

	doc2, err := lib.Parse(raw)
	if err != nil {
		t.Fatalf("pkg Parse: %v", err)
	}
	viaPkg, err := lib.Serialize(doc2)
	if err != nil {
		t.Fatalf("pkg Serialize: %v", err)
	}

	if string(viaRoot) != string(viaPkg) {
		t.Fatalf("root and pkg disagree:\nroot=%q\npkg =%q", viaRoot, viaPkg)
	}
	if doc["title"] != "T" {
		t.Fatalf("title = %#v, want \"T\"", doc["title"])
	}
}

// TestSectionAlias ensures the Section type stays usable through the root path.
func TestSectionAlias(t *testing.T) {
	var s conftext.Section = lib.Section{Type: "text", Text: "body"}
	if s.Text != "body" || s.Type != "text" {
		t.Fatalf("Section alias broken: %#v", s)
	}
	if got := conftext.NewSection("body"); got["text"] != "body" {
		t.Fatalf("NewSection via root = %#v", got)
	}
}
