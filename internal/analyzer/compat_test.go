package analyzer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shexpand/pkg/model"
)

func TestPartialAndDefaults(t *testing.T) {
	r := check(t, `A=ok; X=${A:-$(bad)}; Y=${M:-$(echo "$A")}; Z="${A}/${Y}"; W=${Y:-false}`, level(4))
	if r.Variables["X"].Value != "ok" || r.Variables["Y"].Inner != `echo "ok"` || r.Variables["Z"].Value != "ok/${Y}" || r.Variables["W"].Status == model.Resolved {
		t.Fatal(r.Variables)
	}
	r = check(t, `A=x; B="$A/$A"`, level(3))
	refs := r.Variables["A"].References
	if len(refs) != 2 || refs[0].Column != 9 || refs[1].Column != 12 {
		t.Fatal(refs)
	}
}
func TestGranularity(t *testing.T) {
	for name, src := range map[string]string{"expand-parameters": "echo ${V:-value}", "expand-tilde": "echo ~/file", "expand-arithmetic": "echo $((1+2))", "expand-braces": "echo {a,b}", "expand-arrays": "echo ${A[0]}"} {
		opts := level(4)
		opts.Flags = map[string]bool{name: false}
		r := check(t, src, opts)
		if r.Files[0].Expanded != src || len(r.Unresolved) == 0 {
			t.Errorf("%s: %+v", name, r)
		}
	}
}
func TestGlobBoundary(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "root")
	fixture(t, dir, "a.txt", "")
	fixture(t, base, "outside.txt", "")
	opts := level(4)
	opts.Flags = map[string]bool{"expand-glob": true}
	opts.Root = dir
	for _, src := range []string{"echo ../*.txt", "echo /*.txt"} {
		r := check(t, src, opts)
		if len(r.Unresolved) == 0 || strings.Contains(r.Files[0].Expanded, "outside") {
			t.Error(r.Results)
		}
	}
	if err := os.Symlink(base, filepath.Join(dir, "escape")); err == nil {
		r := check(t, "echo escape/*.txt", opts)
		if strings.Contains(r.Files[0].Expanded, "outside.txt") || len(r.Unresolved) == 0 {
			t.Error(r.Results)
		}
	}
}
func TestSourcedFunction(t *testing.T) {
	dir := t.TempDir()
	fixture(t, dir, "util", `set_target() { local V="$1"; TARGET="gcc$V"; }`)
	path := fixture(t, dir, "main", `V=outer; . util; set_target 14; X=$V`)
	r := analyzeFile(t, path, level(5))
	if r.Variables["TARGET"].Value != "gcc14" || r.Variables["X"].Value != "outer" {
		t.Error(r.Variables)
	}
}
func TestHeredoc(t *testing.T) {
	r := check(t, "A=world\ncat <<EOF\nhello $A\nEOF\n", level(4))
	for _, x := range r.Results {
		if x.Value == "hello world\n" {
			return
		}
	}
	t.Fatal(r.Results)
}

func TestRuntimeInputs(t *testing.T) {
	r := check(t, `A=old; V=old; unset A; B=${A:-new}; read V; Y=$V; echo "*.txt" *.txt`, level(4))
	if r.Variables["B"].Value != "new" || r.Variables["Y"].Status != model.Unknown {
		t.Fatal(r.Variables)
	}
	args := r.Results[len(r.Results)-2:]
	if args[0].Status != model.Resolved || args[1].Status != model.Skipped {
		t.Fatal(args)
	}
}
