package sourcegroup

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func setup(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, key := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(key, dir)
	}
	t.Chdir(t.TempDir())
}

func TestGroupLifecycle(t *testing.T) {
	setup(t)
	const name = "开发 SDK"
	if names, err := List(); err != nil || len(names) != 0 {
		t.Fatal(names, err)
	}
	rules := Rules{Maps: []string{"sdk=old", "sdk=local dir"}, Dirs: []string{"lib", "./lib"}}
	if err := Save(name, rules, false); err != nil {
		t.Fatal(err)
	}
	path, _ := filename(name)
	info, err := os.Stat(path)
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		t.Fatal(info, err)
	}
	if err := Save(name, Rules{Dirs: []string{"other"}}, false); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	want, _ := filepath.Abs("local dir")
	lib, _ := filepath.Abs("lib")
	t.Chdir(t.TempDir())
	got, err := Resolve(t.Context(), []string{name}, Rules{})
	if err != nil || !slices.Equal(got.Maps, []string{"sdk=" + want}) || !slices.Equal(got.Dirs, []string{lib}) {
		t.Fatal(got, err)
	}
	if err := Save(name, Rules{Dirs: []string{"new"}}, true); err != nil {
		t.Fatal(err)
	}
	got, err = Resolve(t.Context(), []string{name}, Rules{})
	if err != nil || len(got.Maps) != 0 || len(got.Dirs) != 1 || filepath.Base(got.Dirs[0]) != "new" {
		t.Fatal(got, err)
	}
	if err := Delete(name); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(t.Context(), []string{name}, Rules{}); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestGroupValidation(t *testing.T) {
	setup(t)
	for _, name := range []string{"", "../escape", "a/b", ".", "..", "a\\b", "a\n", "-x", " "} {
		if Save(name, Rules{Dirs: []string{"."}}, false) == nil || Delete(name) == nil {
			t.Fatal(name)
		}
	}
	for _, r := range []Rules{{}, {Maps: []string{"x="}}, {Dirs: []string{""}}} {
		if err := Save("test", r, false); err == nil {
			t.Fatal(r)
		}
	}
	if err := Save("test", Rules{Dirs: []string{"."}}, false); err != nil {
		t.Fatal(err)
	}
	path, _ := filename("test")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(t.Context(), []string{"test"}, Rules{}); err == nil {
		t.Fatal("malformed file accepted")
	}
	if _, err := Resolve(t.Context(), nil, Rules{}); err != nil {
		t.Fatal("unselected groups must be ignored", err)
	}
}
