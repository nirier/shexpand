package analyzer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shexpand/internal/parser"
	"shexpand/pkg/model"
)

func TestNeverExecute(t *testing.T) {
	data, e := os.ReadFile("../../testdata/malicious/never.sh")
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	src := strings.ReplaceAll(string(data), "/tmp/", "./")
	// All sentinel paths point into a fresh working directory.
	t.Chdir(dir)
	p := fixture(t, dir, "evil.sh", src)
	main := fixture(t, dir, "main.sh", "source evil.sh")
	for i := range 6 {
		o := level(i)
		o.Root = dir
		analyzeFile(t, p, o)
		analyzeFile(t, main, o)
	}
	files, e := os.ReadDir(dir)
	if e != nil || len(files) != 2 {
		t.Fatal(files, e)
	}
}
func TestLimits(t *testing.T) {
	root := t.TempDir()
	for i := range maxDepth + 2 {
		fixture(t, root, fmt.Sprint(i), fmt.Sprintf("source %d", i+1))
	}
	r := analyzeFile(t, filepath.Join(root, "0"), level(4))
	if last := r.Sources[len(r.Sources)-1]; !strings.Contains(last.Reason, "depth") {
		t.Fatal(last)
	}
	r = check(t, "echo {1..9999999999}", level(3))
	if len(r.Unresolved) == 0 {
		t.Fatal("unbounded brace")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	f, e := parser.Parse(t.Context(), "-", strings.NewReader("echo x"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Analyze(ctx, level(5), f); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
func TestMultiFile(t *testing.T) {
	dir := t.TempDir()
	var files []*parser.File
	for i, s := range []string{"A=abc", "B=$A"} {
		f, e := parser.Load(t.Context(), fixture(t, dir, fmt.Sprint(i), s), nil)
		if e != nil {
			t.Fatal(e)
		}
		files = append(files, f)
	}
	r, e := Analyze(t.Context(), level(4), files...)
	if e != nil || r.Variables["B"].Value != "abc" || r.Variables["A"].References[0].File != files[1].Name {
		t.Fatal(e, r)
	}
}
func TestCorpus(t *testing.T) {
	paths, err := filepath.Glob("../../testdata/*/*.sh")
	if err != nil || len(paths) < 7 {
		t.Fatal("missing test corpus", err)
	}
	for _, p := range paths {
		r := analyzeFile(t, p, level(5))
		if len(r.Files) == 0 {
			t.Error(p)
		}
	}
	r := check(t, "echo $LINENO; echo $?; eval '$CODE'; source $UNKNOWN", level(5))
	if r.Variables["LINENO"].Origin != model.Builtin || len(r.Unresolved) < 3 {
		t.Fatal(r)
	}
}
func FuzzAnalysis(f *testing.F) {
	for _, src := range []string{`X=${M:-${N:-ok}}`, `X=$((1+2*3))`, `X=$(echo $(echo "$M"))`, `A=(1 2); X=${A[i++]}`, `echo "$V" '$x'`, `declare -A M; M[$key]=v`, `source a`, `case $x in *) X=ok;; esac`, `cat <<EOF
$A
EOF`} {
		f.Add(src)
	}
	root := f.TempDir()
	if err := os.WriteFile(filepath.Join(root, "entry"), nil, 0600); err != nil {
		f.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a"), []byte("source b"), 0600); err != nil {
		f.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b"), []byte("source a"), 0600); err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 4096 {
			t.Skip()
		}
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()
		path := filepath.Join(root, "entry")
		file, err := parser.Parse(ctx, path, strings.NewReader(src))
		if err != nil {
			return
		}
		opts := level(5)
		opts.Root = root
		_, _ = Analyze(ctx, opts, file)
	})
}
func BenchmarkAnalyze(b *testing.B) {
	src := strings.Repeat("A=foo; B=${A^^}; echo \"$B\" file{1..3}\n", 100)
	f, err := parser.Parse(b.Context(), "-", strings.NewReader(src))
	if err != nil {
		b.Fatal(err)
	}
	opts := level(3)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Analyze(b.Context(), opts, f); err != nil {
			b.Fatal(err)
		}
	}
}

func TestGlobEntryLimit(t *testing.T) {
	dir := t.TempDir()
	for i := range maxFields + 1 {
		fixture(t, dir, fmt.Sprint(i), "")
	}
	o := level(3)
	o.Root = dir
	o.Flags = map[string]bool{"expand-glob": true}
	r := check(t, "echo *", o)
	if len(r.Unresolved) == 0 || !strings.Contains(r.Unresolved[0].Reason, "limit") {
		t.Fatal(r.Unresolved)
	}
}
