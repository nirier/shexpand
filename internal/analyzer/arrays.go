package analyzer

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/syntax"

	"shexpand/internal/environment"
	"shexpand/pkg/model"
)

func cloneEnv(e environment.Env) environment.Env { return maps.Clone(e) }
func (a *engine) array(x *syntax.Assign, v model.Variable, flags string, persist bool) {
	if !a.On("expand-arrays") {
		a.warn(x, model.Skipped, "array expansion disabled")
		return
	}
	v.IsArray = true
	v.IsAssociativeArray = v.IsAssociativeArray || strings.Contains(flags, "A")
	v.Type = "indexed"
	if v.IsAssociativeArray {
		v.Type = "associative"
	}
	v.Elements = maps.Clone(v.Elements)
	if v.Elements == nil || x.Array != nil && !x.Append {
		v.Elements = map[string]string{}
	}
	r := model.Result{Location: a.loc(x), Original: a.file.Raw(x), Status: model.Resolved}
	if v.Status != "" && v.Status != model.Resolved && (x.Array == nil || x.Append) {
		r.Status = model.Unknown
		r.Reason = "previous array state unresolved"
	}
	next := 0
	if x.Array != nil && x.Append {
		for k := range v.Elements {
			i, _ := strconv.Atoi(k)
			next = max(next, i+1)
		}
	}
	add := func(idx syntax.ArithmExpr, w *syntax.Word) {
		key := strconv.Itoa(next)
		if idx != nil {
			t := a.transaction(idx)
			var err error
			if v.IsAssociativeArray {
				word, ok := idx.(*syntax.Word)
				if !ok {
					r.Status = model.Unknown
					r.Reason = "dynamic associative key"
					return
				}
				key, err = expand.Literal(t.config(), word)
			} else {
				next, err = expand.Arithm(t.config(), idx)
				key = strconv.Itoa(next)
			}
			ir := model.Result{Location: a.loc(idx), Original: a.file.Raw(idx), Status: model.Resolved}
			t.finish(&ir, err)
			r.Dependencies = append(r.Dependencies, ir.Dependencies...)
			if ir.Status != model.Resolved || next < 0 || key == "" {
				r.Status = model.Unknown
				r.Reason = "dynamic array index"
				return
			}
		} else if v.IsAssociativeArray {
			r.Status = model.Unknown
			r.Reason = "expected explicit associative key"
			return
		}
		vals := []string{""}
		if w != nil {
			part := a.word(w, x.Array != nil && idx == nil)
			r.Dependencies = append(r.Dependencies, part.Dependencies...)
			if part.Status != model.Resolved {
				r.Status = part.Status
				r.Reason = part.Reason
			}
			vals = []string{part.Value}
			if x.Array != nil && idx == nil {
				vals = part.Fields
			}
		}
		for _, value := range vals {
			if x.Append && x.Array == nil {
				value = v.Elements[key] + value
			}
			v.Elements[key] = value
			next++
			key = strconv.Itoa(next)
		}
	}
	if x.Array != nil {
		for _, el := range x.Array.Elems {
			add(el.Index, el.Value)
		}
	} else if !x.Naked {
		add(x.Index, x.Value)
	}
	r.Dependencies = unique(r.Dependencies)
	if v.IsAssociativeArray {
		for _, k := range slices.Sorted(maps.Keys(v.Elements)) {
			r.Fields = append(r.Fields, v.Elements[k])
		}
	} else {
		r.Fields = native(v).List
	}
	r.Value = strings.Join(r.Fields, " ")
	v.Result = r
	v.IsSet = v.IsSet || !x.Naked
	if r.Status != model.Resolved {
		a.record(r)
	}
	if persist && a.On("expand-variables") {
		a.save(v)
	}
}
