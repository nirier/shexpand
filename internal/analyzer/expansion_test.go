package analyzer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shexpand/pkg/model"
)

func TestOperators(t *testing.T) {
	for expr, want := range map[string]string{
		"${M:-ok}": "ok", "${M-ok}": "ok", "${M:=ok}": "ok", "${M=ok}": "ok", "${V:+yes}": "yes", "${V+yes}": "yes",
		"${#V}": "6", "${V#*b}": "cabc", "${V##*b}": "c", "${V%c*}": "abcab", "${V%%c*}": "ab", "${V/b/X}": "aXcabc", "${V//b/X}": "aXcaXc", "${V/#a/X}": "Xbcabc", "${V/%c/X}": "abcabX", "${V:1:3}": "bca", "${V^}": "Abcabc", "${V^^}": "ABCABC", "${U,}": "aBC", "${U,,}": "abc", "${!N}": "abcabc", "${!PRE*}": "PRE_A PRE_B", "${!PRE@}": "PRE_A PRE_B",
		"$((1+2*3))": "7", "$((I*10))": "30", "$((I>1?I:4))": "3", "$((I++))": "3", "~/src": "/h/src", "~me": "/h",
	} {
		t.Run(expr, func(t *testing.T) {
			r := check(t, `V=abcabc; U=ABC; N=V; I=3; PRE_A=1; PRE_B=2; HOME=/h; USER=me; X=`+expr, level(3))
			v := r.Variables["X"]
			if v.Value != want || v.Status != model.Resolved {
				t.Errorf("%+v want %s", v, want)
			}
			if expr == "$((I++))" && r.Variables["I"].Value != "4" {
				t.Error("increment")
			}
		})
	}
}
func TestUnknown(t *testing.T) {
	for _, expr := range []string{"$M", "${M:?fail}", "${M?fail}", "$((M+1))", "~unknown", "$?", "$$", "$1", "${!UNDEFINED}", "${A[IDX]}", "${A[4]}"} {
		r := check(t, "A=(x); X="+expr, level(3))
		if r.Variables["X"].Status == model.Resolved {
			t.Errorf("resolved %s", expr)
		}
	}
}
func TestArrays(t *testing.T) {
	r := check(t, `A=(a b c); A[0]=foo; A[1]=bar; A[8]=last; declare -A M; M[key]=value; X=${A[0]}; Y="${A[@]}"; Z=${#A[@]}; V=${M[key]}; S="${A[*]}"`, level(3))
	for k, want := range map[string]string{"X": "foo", "Y": "foo bar c last", "Z": "4", "V": "value", "S": "foo bar c last"} {
		if v := r.Variables[k]; v.Value != want {
			t.Errorf("%s = %+v", k, v)
		}
	}
}
func TestFields(t *testing.T) {
	r := check(t, `V="one two"; echo $V "$V" file{1..3}.cpp {a,b,c} {01..03} {a..c} {1..5..2}`, level(3))
	if !strings.HasSuffix(r.Files[0].Expanded, `echo one two "one two" file1.cpp file2.cpp file3.cpp a b c 01 02 03 a b c 1 3 5`) {
		t.Error(r.Files[0].Expanded)
	}
}
func TestDynamic(t *testing.T) {
	r := check(t, `ROOT=/data; V=14; A=$(echo "$ROOT/$V"); B="$ROOT/${A}"; echo <(pwd) >(cat)`+"; C=`"+"uname"+"`", level(3))
	if v := r.Variables["A"]; v.Status != model.Unresolved || v.Inner != `echo "/data/14"` {
		t.Error(v)
	}
	if v := r.Variables["B"]; v.Status != model.Partial || v.Value != "/data/${A}" {
		t.Error(v)
	}
	if r.Variables["C"].Status != model.Unresolved {
		t.Error("backtick")
	}
}
func TestGlob(t *testing.T) {
	o := level(3)
	o.Root = t.TempDir()
	o.Flags = map[string]bool{"expand-glob": true}
	if err := os.WriteFile(filepath.Join(o.Root, "ok.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	r := check(t, "echo *.txt", o)
	if r.Files[0].Expanded != "echo ok.txt" {
		t.Error(r.Files, r.Results)
	}
}
