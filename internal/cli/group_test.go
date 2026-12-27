package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGroupCLI(t *testing.T) {
	config := t.TempDir()
	for _, key := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(key, config)
	}
	root := t.TempDir()
	t.Chdir(root)
	run := func(wantError bool, args ...string) string {
		t.Helper()
		c := New()
		var out bytes.Buffer
		c.SetOut(&out)
		c.SetErr(&out)
		c.SetArgs(args)
		if err := c.ExecuteContext(t.Context()); (err != nil) != wantError {
			t.Fatalf("%v: %v, %s", args, err, out.String())
		}
		return out.String()
	}
	for _, name := range []string{"base", "project", "custom"} {
		if err := os.Mkdir(name, 0700); err != nil {
			t.Fatal(err)
		}
		for file, body := range map[string]string{"one": "A=" + name, "two": "B=" + name} {
			if err := os.WriteFile(filepath.Join(name, file), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, name := range []string{"base", "project"} {
		run(false, "group", "save", name, "--source-map", "remote="+name, "--source-dir", name)
	}
	if got := run(false, "group", "list"); got != "base\nproject\n" {
		t.Fatal(got)
	}
	if got := run(false, "group", "show", "base"); !strings.Contains(got, "remote=") {
		t.Fatal(got)
	}
	run(true, "group", "save", "base", "--source-dir", ".")
	run(true, "group", "save", "empty")
	t.Chdir(t.TempDir())
	const script = ". remote/one; . two; echo $A $B"
	args := []string{"expand", "--root", root, "--source-group", "base", "--source-group", "project"}
	if got := invoke(t, script, args...); !strings.Contains(got, "echo project base") {
		t.Fatal(got)
	}
	if got := invoke(t, script, append(args, "--source-map", "remote="+filepath.Join(root, "custom"), "--source-dir", filepath.Join(root, "custom"))...); !strings.Contains(got, "echo custom custom") {
		t.Fatal(got)
	}
	if got := invoke(t, script, "sources", "--source-group", "base"); strings.Contains(got, "[RESOLVED]") {
		t.Fatal("group bypassed the entry root", got)
	}
	run(false, "group", "save", "project", "--source-group", "base", "--force")
	run(false, "group", "delete", "base")
	run(true, "group", "show", "base")
	if got := invoke(t, script, "expand", "--root", root, "--source-group", "project"); !strings.Contains(got, "echo base base") {
		t.Fatal(got)
	}
}
