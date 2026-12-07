package conftext

import (
	"fmt"
	"strings"
	"testing"
)

func benchDoc(sections int) []byte {
	var b strings.Builder
	b.WriteString("---\ntitle: Bench\ncount: ")
	b.WriteString(fmt.Sprint(sections))
	b.WriteString("\ntags: [alpha, beta, gamma]\n---\n")
	for i := 0; i < sections; i++ {
		fmt.Fprintf(&b, "\n-- #sec%d:text\nline one %d\nline two %d\n", i, i, i)
	}
	return []byte(b.String())
}

func BenchmarkParse(b *testing.B) {
	raw := benchDoc(200)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := Parse(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSerialize(b *testing.B) {
	doc, err := Parse(benchDoc(200))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := Serialize(doc); err != nil {
			b.Fatal(err)
		}
	}
}
