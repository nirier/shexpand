package parser

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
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

func TestStdinTimeout(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := Load(ctx, "-", r); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("blocked on stdin")
	}
}
