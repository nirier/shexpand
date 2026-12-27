package analyzer

import (
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/syntax"

	"shexpand/pkg/model"
)

// A transaction never exposes a live array or commits a speculative write.
type transaction struct {
	prefixes           []string
	positions          map[string][]model.Location
	a                  *engine
	loc                model.Location
	deps               []string
	pending            map[string]expand.Variable
	missing            string
	allow              map[string]bool
	fields             bool
	firstIFS, firstPWD bool
	globSkipped        bool
}

func (a *engine) transaction(n syntax.Node) *transaction {
	return &transaction{a: a, positions: map[string][]model.Location{}, loc: a.loc(n), allow: map[string]bool{}, pending: map[string]expand.Variable{}}
}
func (t *transaction) config() *expand.Config {
	cfg := &expand.Config{Env: t, NoUnset: true}
	if t.a.On("expand-glob") {
		cfg.ReadDir2 = t.a.readDir
	} else if t.fields {
		// Let the upstream field splitter distinguish quoted wildcards. This
		// callback only records that pathname expansion would be needed.
		cfg.ReadDir2 = func(string) ([]fs.DirEntry, error) { t.globSkipped = true; return nil, nil }
	}
	return cfg
}
func (t *transaction) Get(name string) expand.Variable {
	// expand probes IFS on creation and PWD before splitting fields.
	if name == "PWD" && t.fields && !t.firstPWD {
		t.firstPWD = true
		return expand.Variable{Kind: expand.String, Set: true, Str: "."}
	}
	implicit := name == "IFS" && !t.firstIFS
	if implicit {
		t.firstIFS = true
	}
	if user, ok := strings.CutPrefix(name, "HOME "); ok {
		if u := t.a.env["USER"]; u.IsSet && u.Status == model.Resolved && u.Value == user {
			home := t.Get("HOME")
			if home.Set {
				return home
			}
		}
		t.missing = "home for " + user
		// A set placeholder prevents the upstream fallback to os/user.Lookup.
		return expand.Variable{Set: true, Kind: expand.String}
	}
	if slices.Contains(t.prefixes, name) && !t.a.env[name].IsSet {
		return expand.Variable{Set: true, Kind: expand.String}
	}
	if !implicit && !slices.Contains(t.deps, name) {
		t.deps = append(t.deps, name)
	}
	if v, ok := t.pending[name]; ok {
		return v
	}
	v, ok := t.a.env[name]
	if !implicit && (ok && v.Status != model.Resolved || !v.IsSet && !t.allow[name]) {
		t.missing = name
	}
	return native(v)
}
func native(v model.Variable) expand.Variable {
	x := expand.Variable{Kind: expand.String, Set: v.IsSet, Str: v.Value, ReadOnly: v.IsReadonly, Local: v.IsLocal, Exported: v.IsExported}
	if v.IsAssociativeArray {
		x.Kind = expand.Associative
		x.Map = maps.Clone(v.Elements)
	} else if v.IsArray {
		x.Kind = expand.Indexed
		for k := range v.Elements {
			i, _ := strconv.Atoi(k)
			x.Indexes = append(x.Indexes, i)
		}
		slices.Sort(x.Indexes)
		for _, i := range x.Indexes {
			x.List = append(x.List, v.Elements[strconv.Itoa(i)])
		}
	}
	return x
}
func (t *transaction) Each(yield func(string, expand.Variable) bool) {
	for _, k := range slices.Sorted(maps.Keys(t.a.env)) {
		v := t.a.env[k]
		for _, prefix := range t.prefixes {
			if strings.HasPrefix(k, prefix) {
				t.deps = append(t.deps, k)
			}
		}
		if v.IsSet && !yield(k, native(v)) {
			break
		}
	}
}
func (t *transaction) Set(name string, v expand.Variable) error {
	if !t.a.On("expand-variables") || !syntax.ValidName(name) || t.a.env[name].IsReadonly || v.Kind != expand.String {
		return fmt.Errorf("unsupported write to %s", name)
	}
	t.pending[name] = v
	return nil
}
func (t *transaction) finish(r *model.Result, err error) {
	r.Dependencies = unique(t.deps)
	for _, name := range r.Dependencies {
		refs := t.a.refs[name]
		positions := t.positions[name]
		if len(positions) == 0 {
			positions = []model.Location{t.loc}
		}
		for _, pos := range positions {
			if len(refs) == 0 || refs[len(refs)-1] != pos {
				refs = append(refs, pos)
			}
		}
		t.a.refs[name] = refs
	}
	if t.a.globErr != nil {
		err = t.a.globErr
		t.a.globErr = nil
	}
	if t.missing != "" {
		r.Status = model.Unknown
		r.Reason = "dependency " + t.missing + " is unresolved"
	} else if err != nil {
		r.Status = model.Error
		r.Reason = err.Error()
	}
	if r.Status != model.Resolved {
		r.Value = r.Original
		r.Fields = nil
		return
	}
	for _, name := range slices.Sorted(maps.Keys(t.pending)) {
		v := t.a.env[name]
		v.Name = name
		v.Type = "string"
		v.IsSet = true
		v.Result = model.Result{Location: t.loc, Value: t.pending[name].Str, Original: r.Original, Status: model.Resolved, Dependencies: r.Dependencies}
		t.a.save(v)
	}
}
