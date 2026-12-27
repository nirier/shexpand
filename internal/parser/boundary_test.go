package parser

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadRoot(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "project")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(dir, "outside"), filepath.Join(root, "inside")} {
		if err := os.WriteFile(p, []byte("echo hi"), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := LoadRoot(t.Context(), p, root, nil)
		if (err == nil) != (filepath.Dir(p) == root) {
			t.Fatal(err, p)
		}
	}
	if _, err := LoadRoot(t.Context(), root, root, nil); err == nil {
		t.Fatal("accepted directory")
	}
}
