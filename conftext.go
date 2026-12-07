// Package conftext implements the Conftext (.cft) encapsulation format: a
// human-readable, plain-text container that combines a tight YAML-subset
// frontmatter block with unindented, multi-section text blocks. A .cft file
// deserializes directly into a single unified map[string]any.
//
// Standard library only. No Caddy imports, no third-party dependencies.
package conftext

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Section represents a typed or untyped content block in a .cft file.
type Section struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// NewSection creates a {"type", "text"} section map for template/dict pipelines.
func NewSection(text string, sectionType ...string) map[string]any {
	t := "text"
	if len(sectionType) > 0 && strings.TrimSpace(sectionType[0]) != "" {
		t = strings.TrimSpace(sectionType[0])
	}
	return map[string]any{
		"type": t,
		"text": text,
	}
}

// ReadFile reads and parses a .cft file from disk.
func ReadFile(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(raw)
}

// WriteFile serializes a document and atomically writes it to disk via temp-file rename.
func WriteFile(path string, doc map[string]any) error {
	out, err := Serialize(doc)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".cft-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if writeFileHooks.afterTempCreate != nil {
		if err := writeFileHooks.afterTempCreate(dir); err != nil {
			os.Remove(tmpName)
			return err
		}
	}
	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

// writeFileHooks exposes internal failure points for tests. Production code
// never sets these; tests that need to exercise the error paths assign them.
var writeFileHooks struct {
	afterTempCreate func(dir string) error
}

// Parse deserializes Conftext (.cft) bytes into a unified dictionary.
func Parse(raw []byte) (map[string]any, error) {
	doc := make(map[string]any)
	text := string(raw)
	if strings.Contains(text, "\r\n") {
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}

	// 1. Extract optional --- YAML-subset frontmatter
	if strings.HasPrefix(text, "---\n") {
		if end := strings.Index(text[4:], "\n---"); end != -1 {
			afterClose := 4 + end + 4
			if afterClose == len(text) || text[afterClose] == '\n' {
				fm := text[4 : 4+end]
				meta, err := parseTinyYAML(fm)
				if err != nil {
					return nil, err
				}
				for k, v := range meta {
					doc[k] = v
				}
				text = strings.TrimPrefix(text[afterClose:], "\n")
			}
		}
	}

	// 2. Scan lines with CommonMark fence awareness for -- #name[:type]
	curName, curType := "", "text"
	bodyStart := 0
	var order []string
	var fenceChar byte
	var fenceLen int
	var seen map[string]bool
	var dupErr error

	// flush closes the current section. Its body is the verbatim slice of text
	// between bodyStart and bodyEnd, so no per-line buffer or join is needed.
	flush := func(bodyEnd int) {
		body := strings.TrimSpace(text[bodyStart:bodyEnd])
		if curName == "" && body == "" {
			return
		}
		name := curName
		if name == "" {
			name = "text"
		}
		doc[name] = map[string]any{
			"type": curType,
			"text": body,
		}
		if curName != "" {
			order = append(order, curName)
		}
	}

	for pos := 0; pos <= len(text); {
		lineStart := pos
		var line string
		if idx := strings.IndexByte(text[pos:], '\n'); idx >= 0 {
			line = text[pos : pos+idx]
			pos += idx + 1
		} else {
			line = text[pos:]
			pos = len(text) + 1
		}
		if ch, count := fenceOf(line); count > 0 {
			if fenceChar == 0 {
				fenceChar, fenceLen = ch, count
			} else if ch == fenceChar && count >= fenceLen && strings.TrimSpace(strings.TrimLeft(line, " \t"+string(ch))) == "" {
				fenceChar, fenceLen = 0, 0
			}
			continue
		}

		if fenceChar == 0 && strings.HasPrefix(line, "-- #") {
			flush(lineStart)
			bodyStart = pos
			header := strings.TrimSpace(strings.TrimPrefix(line, "-- #"))
			if idx := strings.IndexByte(header, ':'); idx != -1 {
				curName = strings.TrimSpace(header[:idx])
				curType = strings.TrimSpace(header[idx+1:])
				if curType == "" {
					curType = "text"
				}
			} else {
				curName = header
				curType = "text"
			}
			if curName != "" && curName != "text" {
				if seen == nil {
					seen = make(map[string]bool)
				}
				if seen[curName] {
					dupErr = fmt.Errorf("conftext: duplicate section %q", curName)
				}
				seen[curName] = true
			}
			continue
		}
	}
	flush(len(text))

	if dupErr != nil {
		return nil, dupErr
	}
	if len(order) > 0 {
		doc["_order"] = order
	}
	return doc, nil
}

// Serialize formats a unified dictionary back into clean Conftext (.cft).
func Serialize(doc map[string]any) ([]byte, error) {
	// Sections are held in a contiguous slice with a name->index map for O(1)
	// membership, instead of a map[string]Section plus a separate seen set. The
	// index is set to -1 once a section is written, which both dedupes _order and
	// marks what the extras pass must skip.
	meta := make(map[string]any)
	secIdx := make(map[string]int)
	var secs []Section

	var savedOrder []string
	if rawOrder, ok := doc["_order"].([]string); ok {
		savedOrder = rawOrder
	}

	addSec := func(k string, s Section) {
		secIdx[k] = len(secs)
		secs = append(secs, s)
	}

	for k, v := range doc {
		if k == "_order" {
			continue
		}
		if sec, ok := v.(Section); ok {
			t := sec.Type
			if t == "" {
				t = "text"
			}
			addSec(k, Section{Type: t, Text: sec.Text})
			continue
		}
		if m, ok := v.(map[string]any); ok {
			txt, hasText := m["text"].(string)
			secType, hasType := m["type"].(string)
			// Signature: a section is exactly {type, text}. Extra keys mean it is
			// metadata, not a section, so it falls through to frontmatter.
			if hasText && hasType && len(m) == 2 {
				if secType == "" {
					secType = "text"
				}
				addSec(k, Section{Type: secType, Text: txt})
				continue
			}
		}
		// Keep frontmatter tight: only multi-line strings become sections.
		// "text" is not special: a short text string stays in frontmatter, and only
		// the unnamed first body hydrates into "text" (written back as a bare block).
		if s, ok := v.(string); ok && strings.Contains(s, "\n") {
			addSec(k, Section{Type: "text", Text: s})
			continue
		}
		meta[k] = v
	}

	var out bytes.Buffer
	if len(meta) > 0 {
		out.WriteString("---\n")
		out.Write(serializeTinyYAML(meta, 0))
		out.WriteString("---\n")
	}

	writeSec := func(k string, sec Section) {
		out.WriteString("\n-- #")
		out.WriteString(k)
		if sec.Type != "" && sec.Type != "text" {
			out.WriteByte(':')
			out.WriteString(sec.Type)
		}
		out.WriteByte('\n')
		out.WriteString(sec.Text)
		out.WriteByte('\n')
	}

	// The unnamed first body hydrates into "text". Write it back as a bare block
	// when untyped, so a plain body round-trips without gaining a "-- #text" header.
	if ti, ok := secIdx["text"]; ok {
		m := secs[ti]
		if m.Type == "" || m.Type == "text" {
			out.WriteString(m.Text)
			out.WriteByte('\n')
		} else {
			out.WriteString("\n-- #text:")
			out.WriteString(m.Type)
			out.WriteByte('\n')
			out.WriteString(m.Text)
			out.WriteByte('\n')
		}
		secIdx["text"] = -1
	}

	for _, k := range savedOrder {
		if i, ok := secIdx[k]; ok && i >= 0 {
			writeSec(k, secs[i])
			secIdx[k] = -1
		}
	}
	var extraKeys []string
	for k, i := range secIdx {
		if i >= 0 {
			extraKeys = append(extraKeys, k)
		}
	}
	sort.Strings(extraKeys)
	for _, k := range extraKeys {
		writeSec(k, secs[secIdx[k]])
	}

	return out.Bytes(), nil
}

// fenceOf is a fast gate around detectFence: the vast majority of lines in a
// body are prose that never starts with a fence char, so skip the TrimLeft and
// scan entirely for them.
func fenceOf(line string) (char byte, count int) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) {
		return 0, 0
	}
	if c := line[i]; c != '`' && c != '~' {
		return 0, 0
	}
	return detectFence(line)
}

func detectFence(line string) (char byte, count int) {
	trimmed := strings.TrimLeft(line, " \t")
	if len(trimmed) < 3 {
		return 0, 0
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0
	}
	for count < len(trimmed) && trimmed[count] == ch {
		count++
	}
	if count < 3 {
		return 0, 0
	}
	if ch == '`' && strings.IndexByte(trimmed[count:], '`') != -1 {
		return 0, 0
	}
	return ch, count
}

func parseScalar(s string) any {
	s = strings.TrimSpace(s)
	if s == "" || s == "null" || s == "~" {
		return nil
	}
	if s == "true" {
		return true
	}
	if s == "false" {
		return false
	}
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	if len(s) >= 2 && s[0] == '[' && s[len(s)-1] == ']' {
		inner := strings.TrimSpace(s[1 : len(s)-1])
		if inner == "" {
			return []any{}
		}
		parts := splitInlineList(inner)
		arr := make([]any, 0, len(parts))
		for _, p := range parts {
			arr = append(arr, parseScalar(p))
		}
		return arr
	}
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		return i
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f
	}
	return s
}

func splitInlineList(inner string) []string {
	var parts []string
	var cur strings.Builder
	var quote byte
	for i := 0; i < len(inner); i++ {
		ch := inner[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			cur.WriteByte(ch)
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
			cur.WriteByte(ch)
			continue
		}
		if ch == ',' {
			parts = append(parts, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	parts = append(parts, cur.String())
	return parts
}

func parseTinyYAML(fm string) (map[string]any, error) {
	lines := strings.Split(fm, "\n")
	idx := 0

	var parseMap func(baseIndent int) (map[string]any, error)
	var parseList func(baseIndent int) ([]any, error)

	indentOf := func(line string) int {
		return len(line) - len(strings.TrimLeft(line, " "))
	}

	parseList = func(baseIndent int) ([]any, error) {
		var list []any
		for idx < len(lines) {
			raw := lines[idx]
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				idx++
				continue
			}
			ind := indentOf(raw)
			if ind < baseIndent || !strings.HasPrefix(trimmed, "- ") {
				break
			}
			valStr := strings.TrimSpace(trimmed[2:])
			idx++
			list = append(list, parseScalar(valStr))
		}
		return list, nil
	}

	parseMap = func(baseIndent int) (map[string]any, error) {
		m := make(map[string]any)
		for idx < len(lines) {
			raw := lines[idx]
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				idx++
				continue
			}
			ind := indentOf(raw)
			if ind < baseIndent {
				break
			}
			colon := strings.IndexByte(trimmed, ':')
			if colon == -1 {
				return nil, fmt.Errorf("conftext: expected 'key: value' on frontmatter line %d", idx+1)
			}
			key := strings.TrimSpace(trimmed[:colon])
			valStr := strings.TrimSpace(trimmed[colon+1:])
			idx++

			if valStr != "" {
				if valStr[0] != '"' && valStr[0] != '\'' {
					if hash := strings.Index(valStr, " #"); hash != -1 {
						valStr = strings.TrimSpace(valStr[:hash])
					}
				}
				m[key] = parseScalar(valStr)
			} else {
				for idx < len(lines) && (strings.TrimSpace(lines[idx]) == "" || strings.HasPrefix(strings.TrimSpace(lines[idx]), "#")) {
					idx++
				}
				if idx < len(lines) {
					nextInd := indentOf(lines[idx])
					nextTrim := strings.TrimSpace(lines[idx])
					if nextInd > ind && strings.HasPrefix(nextTrim, "- ") {
						subList, err := parseList(nextInd)
						if err != nil {
							return nil, err
						}
						m[key] = subList
					} else if nextInd > ind {
						subMap, err := parseMap(nextInd)
						if err != nil {
							return nil, err
						}
						m[key] = subMap
					} else {
						m[key] = nil
					}
				}
			}
		}
		return m, nil
	}

	return parseMap(0)
}

func formatScalar(v any) string {
	switch val := v.(type) {
	case nil:
		return "null"
	case bool:
		if val {
			return "true"
		}
		return "false"
	case int:
		return strconv.FormatInt(int64(val), 10)
	case int64:
		return strconv.FormatInt(val, 10)
	case float64:
		return strconv.FormatFloat(val, 'g', -1, 64)
	case string:
		if val == "" || strings.ContainsAny(val, ":#[]{},\"'") || val == "true" || val == "false" || val == "null" {
			return strconv.Quote(val)
		}
		return val
	default:
		return strconv.Quote(fmt.Sprintf("%v", val))
	}
}

func serializeTinyYAML(m map[string]any, indent int) []byte {
	var buf bytes.Buffer
	writeTinyYAML(&buf, m, indent)
	return buf.Bytes()
}

func writeTinyYAML(buf *bytes.Buffer, m map[string]any, indent int) {
	pad := strings.Repeat("  ", indent)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := m[k]
		switch typed := v.(type) {
		case map[string]any:
			buf.WriteString(pad)
			buf.WriteString(k)
			buf.WriteString(":\n")
			writeTinyYAML(buf, typed, indent+1)
		case []any:
			items := make([]string, 0, len(typed))
			for _, item := range typed {
				items = append(items, formatScalar(item))
			}
			buf.WriteString(pad)
			buf.WriteString(k)
			buf.WriteString(": [")
			buf.WriteString(strings.Join(items, ", "))
			buf.WriteString("]\n")
		case []string:
			items := make([]string, 0, len(typed))
			for _, item := range typed {
				items = append(items, formatScalar(item))
			}
			buf.WriteString(pad)
			buf.WriteString(k)
			buf.WriteString(": [")
			buf.WriteString(strings.Join(items, ", "))
			buf.WriteString("]\n")
		default:
			buf.WriteString(pad)
			buf.WriteString(k)
			buf.WriteString(": ")
			buf.WriteString(formatScalar(v))
			buf.WriteByte('\n')
		}
	}
}
