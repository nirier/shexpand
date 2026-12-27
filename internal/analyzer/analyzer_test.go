package analyzer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shexpand/internal/environment"
	"shexpand/internal/parser"
	"shexpand/pkg/model"
)

func check(t *testing.T, src string, opts Options) *model.Report {
	t.Helper()
	f, err := parser.Parse(t.Context(), "-", strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Analyze(t.Context(), opts, f)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func level(n int) Options { return Options{Level: n, Inputs: environment.Inputs{NoHost: true}} }
func TestEnv(t *testing.T) {
	t.Setenv("T_VAR", "host")
	t.Setenv("OTHER", "hidden")
	p := filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(p, []byte("A=first\nB='one two'"), 0600); err != nil {
		t.Fatal(err)
	}
	opts := Options{Level: 1, Inputs: environment.Inputs{Prefix: "T_", Files: []string{p}, Values: []string{"A=last"}}}
	r := check(t, `C=$A; echo "$T_VAR/$B/$C/$OTHER"`, opts)
	if got := r.Files[0].Expanded; got != `C=last; echo "host/one two/$C/$OTHER"` {
		t.Fatal(got)
	}
	opts.Inputs.NoHost = true
	if check(t, "echo $T_VAR", opts).Variables["T_VAR"].IsSet {
		t.Fatal("host leak")
	}
}
func TestVariables(t *testing.T) {
	r := check(t, `A=1; export A=2; A+=3; declare B="$A"; readonly C=$B; C=bad; D="$B/$MISS"`, level(2))
	v := r.Variables
	if v["C"].Value != "23" || !v["C"].IsReadonly || len(v["A"].History) != 3 || !v["A"].IsExported || v["D"].Status != model.Partial || v["D"].Value != "23/$MISS" {
		t.Fatal(v)
	}
}
