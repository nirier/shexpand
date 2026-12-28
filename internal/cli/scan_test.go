package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"shexpand/internal/analyzer"
)

func TestScanCommand(t *testing.T) {
	t.Chdir(t.TempDir())
	for name, body := range map[string]string{"main.sh": ". data", "data": "# only a comment", "bad.sh": "if true", "notes": "not a script"} {
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) (string, string, error) {
		c := New()
		var out, diag bytes.Buffer
		c.SetOut(&out)
		c.SetErr(&diag)
		c.SetArgs(append([]string{"scan", "--no-host-env"}, args...))
		err := c.ExecuteContext(t.Context())
		return out.String(), diag.String(), err
	}
	out, diag, err := run(".", "--format", "plain")
	if err != nil || out != "bad.sh\ndata\nmain.sh\n" || !strings.Contains(diag, "bad.sh") {
		t.Fatal(err, out, diag)
	}
	out, diag, err = run(".")
	if err != nil || !strings.Contains(out, "main.sh:1:1 -> data  [RESOLVED]") || !strings.Contains(out, "data  [fragment, sourced]") {
		t.Fatal(err, out, diag)
	}
	out, diag, err = run(".", "--format=json")
	var result analyzer.ScanResult
	if err != nil || diag != "" || json.Unmarshal([]byte(out), &result) != nil || len(result.Files) != 3 || len(result.Warnings) != 1 || len(result.Sources) != 1 {
		t.Fatal(err, out, diag)
	}
	out, diag, err = run(".", "--format=plain", "--resolve-source=false")
	if err != nil || out != "bad.sh\nmain.sh\n" {
		t.Fatal(err, out, diag)
	}
	for _, args := range [][]string{{}, {"main.sh"}, {".", "."}, {".", "--format=bash"}, {".", "--timeout=0"}, {".", "--expand-glob"}, {".", "--source-map=bad"}} {
		if _, _, err := run(args...); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}
