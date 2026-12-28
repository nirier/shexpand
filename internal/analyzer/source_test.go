package analyzer

import (
	"os"
	"path/filepath"
	"slices"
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

func TestAllowSourceOutsideRoot(t *testing.T) {
	dir := t.TempDir()
	p := fixture(t, dir, "app/build", "source ../shared/env; . mapped; . fallback; . ../shared")
	fixture(t, dir, "shared/env", ". nested; . ../app/build; echo ../*.sh")
	fixture(t, dir, "shared/nested", "NESTED=yes")
	mapped := fixture(t, dir, "shared/config", "MAPPED=yes")
	fixture(t, dir, "lib/fallback", "FALLBACK=yes")
	o := level(4)
	o.Root = filepath.Dir(p)
	o.AllowSourceOutsideRoot = true
	o.SourceMaps = []string{"mapped=" + mapped}
	o.SourceDirs = []string{filepath.Join(dir, "lib")}
	o.Flags = map[string]bool{"expand-glob": true}
	r := analyzeFile(t, p, o)
	for _, name := range []string{"NESTED", "MAPPED", "FALLBACK"} {
		if r.Variables[name].Value != "yes" {
			t.Fatal(name, r.Sources)
		}
	}
	if len(r.Sources) != 6 || r.Sources[2].Reason != "source cycle" || !strings.Contains(r.Sources[5].Reason, "expected regular file") {
		t.Fatal(r.Sources)
	}
	if !slices.ContainsFunc(r.Unresolved, func(x model.Result) bool { return x.Reason == "glob outside root" }) {
		t.Fatal(r.Unresolved)
	}
}

func TestSourceOutsideRootSymlink(t *testing.T) {
	dir := t.TempDir()
	p := fixture(t, dir, "app/build", ". link")
	target := fixture(t, dir, "external", "LINK=yes")
	if err := os.Symlink(target, filepath.Join(dir, "app/link")); err != nil {
		t.Skip(err)
	}
	o := level(4)
	if r := analyzeFile(t, p, o); r.Variables["LINK"].IsSet {
		t.Fatal(r.Sources)
	}
	o.AllowSourceOutsideRoot = true
	if r := analyzeFile(t, p, o); r.Variables["LINK"].Value != "yes" {
		t.Fatal(r.Sources)
	}
}

func TestSourceMapPrecedenceAndNested(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	p := fixture(t, root, "app/build.sh", `P=old; source "$P/sdk/common.sh"; . older/local.sh; . old/single.sh`)
	fixture(t, root, "app/old/sdk/common.sh", "WRONG=original")
	fixture(t, root, "app/older/local.sh", "LOCAL=yes")
	fixture(t, root, "first/common.sh", "WRONG=first")
	fixture(t, root, "fallback/sdk/common.sh", "WRONG=short")
	want := fixture(t, root, "config dir/common.sh", "source nested.sh")
	fixture(t, root, "config dir/nested.sh", "NESTED=yes")
	fixture(t, root, "renamed.sh", "EXACT=yes")
	o := level(4)
	o.Root = root
	o.SourceMaps = []string{"old/sdk=first", "old/sdk=config dir", "old=fallback", "old/single.sh=renamed.sh"}
	r := analyzeFile(t, p, o)
	if len(r.Sources) != 4 || r.Sources[0].Path != want || r.Variables["WRONG"].IsSet {
		t.Fatal(r.Sources)
	}
	for _, name := range []string{"NESTED", "LOCAL", "EXACT"} {
		if r.Variables[name].Value != "yes" {
			t.Fatal(name, r.Sources)
		}
	}
	o.Flags = map[string]bool{"resolve-source": false}
	if r := analyzeFile(t, p, o); len(r.Files) != 1 || r.Sources[0].Status != model.Skipped {
		t.Fatal(r.Sources)
	}
}

func TestSourceDirs(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	p := fixture(t, root, "build", `source present
. sub/lib
. missing/flat
. /remote/only
source broken
. $UNKNOWN
. absent
AFTER=yes`)
	fixture(t, root, "present", "LOCAL=ok")
	fixture(t, root, "broken", "if")
	for _, name := range []string{"first/present", "first/lib", "second/sub/lib", "first/broken"} {
		fixture(t, root, name, "WRONG=yes")
	}
	fixture(t, root, "first/sub/lib", "SUB=ok")
	fixture(t, root, "first/flat", "FLAT=ok")
	fixture(t, root, "second/only", "ABS=ok")
	o := level(4)
	o.SourceDirs = []string{"first", "second"}
	r := analyzeFile(t, p, o)
	for _, name := range []string{"LOCAL", "SUB", "FLAT", "ABS"} {
		if r.Variables[name].Value != "ok" {
			t.Fatal(name, r.Sources)
		}
	}
	if r.Variables["WRONG"].IsSet || len(r.Sources) != 7 || r.Sources[4].Status != model.Error || r.Sources[5].Status != model.Unknown || r.Sources[6].Status != model.Error || r.Variables["AFTER"].Value != "yes" {
		t.Fatal(r.Sources)
	}
}

func TestSourceOverrideBoundary(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "project")
	p := fixture(t, root, "build", ". remote/self; . remote/evil; . evil; . link")
	evil := fixture(t, parent, "external/evil", "BAD=true")
	_ = os.Symlink(evil, filepath.Join(root, "link"))
	o := level(4)
	o.SourceMaps = []string{"remote/self=" + p, "remote/evil=" + evil}
	o.SourceDirs = []string{filepath.Dir(evil)}
	r := analyzeFile(t, p, o)
	if len(r.Sources) != 4 || !strings.Contains(r.Sources[0].Reason, "cycle") || r.Variables["BAD"].IsSet {
		t.Fatal(r.Sources)
	}
	for _, s := range r.Sources {
		if s.Status != model.Error {
			t.Fatal(s)
		}
	}
	o.Root = parent
	r = analyzeFile(t, p, o)
	if r.Sources[1].Path != evil || r.Sources[2].Path != evil || !r.Variables["BAD"].IsSet {
		t.Fatal(r.Sources)
	}
}

func TestSourceDirsPerEntryRoot(t *testing.T) {
	t.Chdir(t.TempDir())
	o := level(4)
	o.SourceDirs = []string{"a/lib", "b/lib"}
	var files []*parser.File
	for _, name := range []string{"a", "b"} {
		fixture(t, name, "lib/env", name+"=loaded")
		f, err := parser.Load(t.Context(), fixture(t, name, "entry", ". env"), nil)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	r, err := Analyze(t.Context(), o, files...)
	if err != nil || r.Variables["a"].Value != "loaded" || r.Variables["b"].Value != "loaded" {
		t.Fatal(r, err)
	}
}
