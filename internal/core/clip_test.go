package core

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

func TestPrepare(t *testing.T) {
	for _, tc := range []struct {
		s    Sample
		kind string
	}{
		{Sample{Files: []string{"one", "two"}, PNG: []byte("unused"), Text: "#fff"}, "files"},
		{Sample{PNG: []byte("png"), Text: "https://example.com"}, "image"},
		{Sample{Text: "#aaccff"}, "color"}, {Sample{Text: "https://example.com/q?q=1"}, "link"},
		{Sample{Text: "func example() {}"}, "code"}, {Sample{Text: "    build()"}, "code"},
		{Sample{Text: "普通文本"}, "text"}, {Sample{Text: "  \n"}, ""},
		{Sample{Secret: true, Text: "private"}, ""}, {Sample{Text: strings.Repeat("x", MaxBytes+1)}, ""},
		{Sample{Text: strings.Repeat("x", MaxBytes)}, "text"},
	} {
		c, ok := Prepare(tc.s)
		if ok != (tc.kind != "") || c.Kind != tc.kind {
			t.Errorf("want %q, got %q ok=%t", tc.kind, c.Kind, ok)
		}
	}
	a, _ := Prepare(Sample{Text: "  A\r\nB "})
	b, _ := Prepare(Sample{Text: "A\nB"})
	if a.Hash != b.Hash || a.Hash != fmt.Sprintf("%x", sha256.Sum256([]byte("text\nA\nB"))) || a.Content != "  A\r\nB " {
		t.Fatal("hash normalization or content preservation failed")
	}
}
