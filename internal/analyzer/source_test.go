package analyzer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shexpand/internal/parser"
	"shexpand/pkg/model"
)

func fixture(t *testing.T, dir, name, text string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}
func analyzeFile(t *testing.T, p string, o Options) *model.Report {
	t.Helper()
	f, e := parser.Load(t.Context(), p, nil)
	if e != nil {
		t.Fatal(e)
	}
	r, e := Analyze(t.Context(), o, f)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestSource(t *testing.T) {
	dir := t.TempDir()
	p := fixture(t, dir, "build.sh", `D=config; source "$D/common.sh"; TARGET="gcc${V}"; OUTPUT="$ROOT/$TARGET"; V=15; . config/again.sh`)
	fixture(t, dir, "config/common.sh", "ROOT=/data/simu; . gcc.sh; . again.sh")
	fixture(t, dir, "config/gcc.sh", "V=14")
	fixture(t, dir, "config/again.sh", "LAST=$V")
	r := analyzeFile(t, p, level(4))
	if len(r.Sources) != 4 || r.Variables["OUTPUT"].Value != "/data/simu/gcc14" || r.Variables["LAST"].Value != "15" || len(r.Variables["LAST"].History) != 2 {
		t.Fatal(r.Sources, r.Variables)
	}
	if r := analyzeFile(t, p, level(3)); r.Variables["OUTPUT"].Status == model.Resolved {
		t.Fatal("level leak")
	}
}
func TestSourceSafety(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "project")
	p := fixture(t, root, "build", "source build; source missing; . ../evil; . $PATHNAME; . link; . $(pwd)")
	evil := fixture(t, dir, "evil", "BAD=yes")
	_ = os.Symlink(evil, filepath.Join(root, "link"))
	r := analyzeFile(t, p, level(4))
	if len(r.Sources) != 6 || r.Variables["BAD"].IsSet {
		t.Fatal(r.Sources)
	}
	for _, s := range r.Sources {
		if s.Status == model.Resolved {
			t.Error(s)
		}
	}
	if !strings.Contains(r.Sources[0].Reason, "cycle") {
		t.Fatal(r.Sources)
	}
}
