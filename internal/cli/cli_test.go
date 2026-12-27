package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRaw(t *testing.T) {
	for _, args := range [][]string{{"--level", "0", "-"}, {"expand", "-", "--level", "0"}} {
		c := New()
		var out bytes.Buffer
		src := "# hi\na=$X  # done\n"
		c.SetIn(strings.NewReader(src))
		c.SetOut(&out)
		c.SetArgs(args)
		if err := c.ExecuteContext(t.Context()); err != nil || out.String() != src {
			t.Fatal(err, out.String())
		}
	}
}
