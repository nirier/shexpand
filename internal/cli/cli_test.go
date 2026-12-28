package cli

import (
	"bytes"
	"os"
	"path/filepath"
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

func TestAllowSourceOutsideRoot(t *testing.T) {
	root := t.TempDir()
	external := filepath.Join(t.TempDir(), "env.sh")
	if err := os.WriteFile(external, []byte("VALUE=external"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	script := "source '" + filepath.ToSlash(external) + "'; echo $VALUE"
	if got := invoke(t, script, "sources", "--level", "5"); !strings.Contains(got, "source outside root") {
		t.Fatal(got)
	}
	if got := invoke(t, script, "expand", "--allow-source-outside-root"); !strings.Contains(got, "echo external") {
		t.Fatal(got)
	}
	c := New()
	c.SetErr(&bytes.Buffer{})
	c.SetArgs([]string{"--root", root, "--allow-source-outside-root", external})
	if err := c.ExecuteContext(t.Context()); err == nil || !strings.Contains(err.Error(), "entry outside root") {
		t.Fatal(err)
	}
}

func TestSourceOptions(t *testing.T) {
	t.Chdir(t.TempDir())
	for name, content := range map[string]string{"a.sh": "A=one", "b.sh": "B=two", "c.sh": "C=three"} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	got := invoke(t, ". /foreign/config.sh; . other.sh; . /missing/c.sh; echo $A $B $C",
		"expand", "--source-map", "/foreign/config.sh=a.sh", "--source-map", "other.sh=b.sh",
		"--source-dir", "empty", "--source-dir", ".", "--format", "plain")
	if !strings.Contains(got, "echo one two three") {
		t.Fatal(got)
	}
	for _, arg := range []string{"--source-map=bad", "--source-map==to", "--source-map=from=", "--source-dir="} {
		c := New()
		c.SetIn(strings.NewReader(". foo"))
		c.SetErr(&bytes.Buffer{})
		c.SetArgs([]string{"sources", arg, "-"})
		if err := c.ExecuteContext(t.Context()); err == nil || !strings.Contains(err.Error(), "--source-") {
			t.Fatalf("%s: %v", arg, err)
		}
	}
}
