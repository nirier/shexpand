package analyzer

import (
	"slices"
	"testing"

	"shexpand/pkg/model"
)

func TestFlow(t *testing.T) {
	for src, want := range map[string]string{
		`V=14; if [[ "$V" == "14" ]]; then X=yes; else X=no; fi`: "yes",
		`V=abc; case "$V" in a*) X=ok;; *) X=bad;; esac`:         "ok",
		`if check; then X=same; else X=same; fi`:                 "same",
		`if false; then X=bad; elif [ 3 -gt 2 ]; then X=ok; fi`:  "ok",
		`for A in x86 arm; do X="$A.bin"; done`:                  "arm.bin",
		`i=0; while ((i<3)); do ((i++)); X=$i; done`:             "3",
		`i=0; until [[ $i -eq 2 ]]; do ((i++)); X=$i; done`:      "2",
		`true && X=yes; false && X=no`:                           "yes",
		`false || X=ok`:                                          "ok",
		`A=global; f(){ local A=local; Y=$A; }; f; X="$A/$Y"`:    "global/local",
		`A=ok; (A=bad); echo | A=bad; X=$A`:                      "ok",
	} {
		r := check(t, src, level(5))
		if v := r.Variables["X"]; v.Value != want || v.Status != model.Resolved {
			t.Errorf("%s got %+v want %s", src, v, want)
		}
	}
}
func TestBranches(t *testing.T) {
	r := check(t, "if check; then X=linux; else X=windows; fi; Y=$X; Z=lib-$X", level(5))
	if v := r.Variables["X"]; v.Status != model.Unknown || !slices.Equal(v.Possible, []string{"linux", "windows"}) || r.Variables["Y"].Status != model.Unknown || r.Variables["Z"].Status != model.Partial {
		t.Error(r.Variables)
	}
	for _, src := range []string{"for i in $M; do X=1; done", "while check; do X=1; done", "check && X=1"} {
		if v := check(t, src, level(5)).Variables["X"]; v.Status != model.Unknown {
			t.Error(src, v)
		}
	}
}
func TestConditionalSource(t *testing.T) {
	dir := t.TempDir()
	p := fixture(t, dir, "main", `if [[ "$P" == linux ]]; then . linux; else . windows; fi`)
	fixture(t, dir, "linux", "X=linux")
	fixture(t, dir, "windows", "X=windows")
	r := analyzeFile(t, p, level(5))
	if len(r.Sources) != 2 || r.Sources[0].Status != model.Unknown || r.Variables["X"].Status != model.Unknown {
		t.Fatal(r.Sources, r.Variables)
	}
	o := level(5)
	o.Inputs.Values = []string{"P=linux"}
	r = analyzeFile(t, p, o)
	if len(r.Sources) != 1 || r.Variables["X"].Value != "linux" {
		t.Fatal(r.Sources, r.Variables)
	}
}
