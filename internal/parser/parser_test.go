package parser

import (
	"context"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	src := "# hi\nf() { local a=(x y); echo \"${a[@]}\"; }\n"
	f, e := Parse(t.Context(), "x.sh", strings.NewReader(src))
	if e != nil || f.Text != src || f.AST.Stmts[0].Pos().Line() != 2 {
		t.Fatal(f, e)
	}
	_, e = Parse(t.Context(), "bad.sh", strings.NewReader("if true"))
	if e == nil || !strings.Contains(e.Error(), "bad.sh:1:") {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e = Parse(ctx, "-", strings.NewReader(src)); e == nil {
		t.Fatal("ignored cancellation")
	}
	for _, bad := range []string{strings.Repeat("x", MaxSize+1), strings.Repeat("{ ", 150) + "x; " + strings.Repeat("}; ", 150)} {
		if _, e = Parse(t.Context(), "-", strings.NewReader(bad)); e == nil {
			t.Fatal("ignored limit")
		}
	}
}
