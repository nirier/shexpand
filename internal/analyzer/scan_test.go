package analyzer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"shexpand/internal/parser"
	"shexpand/pkg/model"
)

func TestScanClassification(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for name, text := range map[string]string{
		".bashrc":          "# local aliases",
		".env":             "KEY=value",
		"app":              "#!/usr/bin/env -S bash -e\nrun",
		"bin/task":         "#!/usr/local/bin/bash\nstart",
		"etc/profile.conf": "export ROOT=/opt",
		"lib/functions":    "greet() { echo hi; }",
		"lib/vars":         "KEY=val",
		"plain.sh":         "run",
		"test.bash":        "",
		"other.ext":        "#!/bin/sh\ntrue",
		"README":           "ordinary text that parses as shell",
		"doc.md":           "# Demo\nsource plain.sh",
		".git/hooks/check": "#!/bin/sh\ntrue",
		"settings.toml":    "[config]\nX=1",
		"python":           "#!/usr/bin/python\nX=1",
		"test.py":          "import sys\nX=1",
		"binary.sh":        "X=1\x00",
	} {
		fixture(t, dir, name, text)
	}
	result, err := Scan(t.Context(), level(4), ".")
	if err != nil {
		t.Fatal(err)
	}
	var want []ScanFile
	for _, name := range []string{".bashrc", ".env", "app", "bin/task", "etc/profile.conf", "lib/functions", "lib/vars", "other.ext", "plain.sh", "test.bash"} {
		kind := "fragment"
		switch name {
		case "app", "bin/task", "other.ext", "plain.sh", "test.bash":
			kind = "script"
		}
		want = append(want, ScanFile{Path: filepath.FromSlash(name), Kind: kind})
	}
	if !slices.Equal(result.Files, want) || len(result.Sources)+len(result.Warnings) != 0 {
		t.Fatalf("got %+v, want %+v", result, want)
	}
}

func TestScanReferences(t *testing.T) {
	dir := t.TempDir()
	main := fixture(t, dir, "bin/run", `DIR=../lib
source "$DIR/env data"
. /remote/nested
load() { . ../lib/lazy; }
if test -f conf; then source ../lib/guard; fi
. $(touch marker)
. missing
# source nope
echo "source nope"
`)
	t.Chdir(dir)
	cfg := fixture(t, dir, "lib/env data", ". nested")
	nested := fixture(t, dir, "lib/nested", "# a comment only")
	lazy := fixture(t, dir, "lib/lazy", "run")
	guard := fixture(t, dir, "lib/guard", "run")
	other := fixture(t, dir, "bin/z.sh", `. "$DIR/nested"`)
	o := level(4)
	o.SourceMaps = []string{"/remote=lib"}
	result, err := Scan(t.Context(), o, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Files) != 6 || len(result.Sources) != 8 || len(result.Warnings) != 0 {
		t.Fatalf("%+v", result)
	}
	for _, path := range []string{cfg, nested, lazy, guard} {
		if !slices.Contains(result.Files, ScanFile{Path: path, Kind: "fragment", Sourced: true}) {
			t.Fatalf("not sourced %s: %+v", path, result.Files)
		}
	}
	for _, test := range []struct {
		file   string
		line   uint
		status model.Status
	}{
		{main, 2, model.Resolved}, {main, 3, model.Resolved}, {cfg, 1, model.Resolved},
		{main, 4, model.Unknown}, {main, 5, model.Unknown}, {main, 6, model.Unknown},
		{main, 7, model.Error}, {other, 1, model.Unknown},
	} {
		if !slices.ContainsFunc(result.Sources, func(ref Reference) bool {
			return ref.File == test.file && ref.Line == test.line && ref.Status == test.status
		}) {
			t.Fatalf("missing %+v: %+v", test, result.Sources)
		}
	}
	if _, err := os.Stat("marker"); !os.IsNotExist(err) {
		t.Fatal("executed command")
	}
}

func TestScanBoundaryAndLimits(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "app")
	fixture(t, dir, "outside", "X=1")
	fixture(t, root, "entry.sh", ". ../outside; . entry.sh")
	fixture(t, root, "broken.sh", "if true")
	fixture(t, root, "big.sh", strings.Repeat("x", parser.MaxSize+1))
	fixture(t, root, "ok.sh", "echo yes")
	result, err := Scan(t.Context(), level(4), root)
	if err != nil || len(result.Files) != 4 || len(result.Warnings) != 2 || len(result.Sources) != 2 ||
		result.Sources[0].Reason != "source outside root" || result.Sources[1].Reason != "source cycle" {
		t.Fatal(result, err)
	}
	o := level(4)
	o.Root = dir
	result, err = Scan(t.Context(), o, root)
	if err != nil || len(result.Files) != 4 || result.Sources[0].Status != model.Resolved {
		t.Fatal(result, err)
	}
	o.Root, o.AllowSourceOutsideRoot = root, true
	if _, err := Scan(t.Context(), o, dir); err == nil {
		t.Fatal("walked outside explicit root")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Scan(ctx, o, root); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestScanSymlinks(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "app")
	fixture(t, root, "app.sh", ". linked")
	outside := fixture(t, dir, "outside/env.sh", "echo secret")
	for name, target := range map[string]string{"linked": outside, "loop": root, "external": filepath.Dir(outside)} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Skip(err)
		}
	}
	result, err := Scan(t.Context(), level(4), root)
	if err != nil || len(result.Files) != 1 || len(result.Sources) != 1 || result.Sources[0].Status != model.Error {
		t.Fatal(result, err)
	}
}
