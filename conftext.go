// Package conftext re-exports the Conftext (.cft) library implemented in
// pkg/conftext, so the historical import path
// github.com/frinknet/go-conftext keeps working. New code may import
// pkg/conftext directly; both paths expose the same API.
//
// Standard library only. No Caddy imports, no third-party dependencies.
package conftext

import (
	lib "github.com/frinknet/go-conftext/pkg/conftext"
)

// Section represents a typed or untyped content block in a .cft file.
type Section = lib.Section

// NewSection creates a {"type", "text"} section map for template/dict pipelines.
func NewSection(text string, sectionType ...string) map[string]any {
	return lib.NewSection(text, sectionType...)
}

// ReadFile reads and parses a .cft file from disk.
func ReadFile(path string) (map[string]any, error) {
	return lib.ReadFile(path)
}

// WriteFile serializes a document and atomically writes it to disk via temp-file rename.
func WriteFile(path string, doc map[string]any) error {
	return lib.WriteFile(path, doc)
}

// Parse deserializes Conftext (.cft) bytes into a unified dictionary.
func Parse(raw []byte) (map[string]any, error) {
	return lib.Parse(raw)
}

// Serialize formats a unified dictionary back into clean Conftext (.cft).
func Serialize(doc map[string]any) ([]byte, error) {
	return lib.Serialize(doc)
}
