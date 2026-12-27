package environment

import (
	"os"
	"path/filepath"
	"testing"

	"shexpand/pkg/model"
)

func TestInputs(t *testing.T) {
	t.Setenv("BUILD_X", "host")
	t.Setenv("UNRELATED", "secret")
	path := filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(path, []byte("# config\nexport BUILD_X='file'\nY=$(unknown)\n"), 0600); err != nil {
		t.Fatal(err)
	}
	in := Inputs{Prefix: "BUILD_", Files: []string{path}, Values: []string{"BUILD_X=override"}}
	e, err := in.Load(t.Context())
	if err != nil || e["BUILD_X"].Value != "override" || e["Y"].Value != "$(unknown)" || e["Y"].Origin != model.User || e["UNRELATED"].IsSet {
		t.Fatal(err, e)
	}
	if _, err := (Inputs{NoHost: true, Values: []string{"bad-key=1"}}).Load(t.Context()); err == nil {
		t.Fatal("invalid name")
	}
}
