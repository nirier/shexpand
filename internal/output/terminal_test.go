package output

import (
	"strings"
	"testing"
)

func TestEscape(t *testing.T) {
	var b strings.Builder
	src := "A\n\x1b]52;evil\x07"
	n, e := (terminalWriter{&b}).Write([]byte(src))
	if e != nil || n != len(src) || b.String() != "A\n\\x1b]52;evil\\x07" {
		t.Fatal(n, e, b.String())
	}
}
