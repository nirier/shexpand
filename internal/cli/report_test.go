package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"shexpand/internal/parser"
	"shexpand/pkg/model"
)

func invoke(t *testing.T, src string, args ...string) string {
	t.Helper()
	c := New()
	var out bytes.Buffer
	c.SetOut(&out)
	c.SetErr(&bytes.Buffer{})
	c.SetIn(strings.NewReader(src))
	c.SetArgs(append(args, "--no-host-env", "-"))
	if e := c.ExecuteContext(t.Context()); e != nil {
		t.Fatal(e)
	}
	return out.String()
}
func TestReport(t *testing.T) {
	src := "A=one\nA=two\nB=$A\nC=$(pwd)\n"
	data := invoke(t, src, "analyze", "--format", "json")
	var r model.Report
	if e := json.Unmarshal([]byte(data), &r); e != nil || r.Version != "1.0" || r.Graph["B"][0] != "A" || len(r.Variables["A"].References) != 1 || len(r.Unresolved) == 0 {
		t.Fatal(data, e)
	}
	for _, tc := range []struct{ args, want string }{{"vars --history", "A=one"}, {"vars --dependencies", "Depends on: A"}, {"--format diff", "+ B=two"}, {"expand --format bash", "UNRESOLVED"}, {"--format plain", "B=two"}} {
		if out := invoke(t, src, strings.Fields(tc.args)...); !strings.Contains(out, tc.want) {
			t.Error(out)
		}
	}
	if out := invoke(t, ". $MISS", "sources"); !strings.Contains(out, "UNKNOWN") {
		t.Fatal(out)
	}
}
func TestBash(t *testing.T) {
	src := "V='a $b ; \"q\"'\nA=\"$V\"\ncat <<EOF\n$V\nEOF\necho $(id)\n"
	out := invoke(t, src, "--format", "bash")
	if _, e := parser.Parse(t.Context(), "out", strings.NewReader(out)); e != nil || !strings.Contains(out, "$(id)") {
		t.Fatal(e, out)
	}
}

func TestNoHostLeak(t *testing.T) {
	t.Setenv("UNUSED_PRIVATE", "private-not-referenced")
	c := New()
	var out bytes.Buffer
	c.SetIn(strings.NewReader("echo ok"))
	c.SetOut(&out)
	c.SetArgs([]string{"--format", "json", "-"})
	if err := c.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "private-not-referenced") {
		t.Fatal("environment leak")
	}
}
