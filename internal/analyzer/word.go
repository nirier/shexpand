package analyzer

import (
	"fmt"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/shell"
	"mvdan.cc/sh/v3/syntax"

	"shexpand/pkg/model"
)

const maxFields = 1024

var doubleEscape = strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "$", "\\$", "`", "\\`")

func (a *engine) replace(n syntax.Node, text string) {
	start, end := int(n.Pos().Offset()), int(n.End().Offset())
	if start >= end || end > len(a.file.Text) {
		return
	}
	if prev, ok := a.changes[start]; ok && prev.text != text {
		text = a.file.Raw(n)
	}
	a.changes[start] = edit{end, text}
}

func (a *engine) word(w *syntax.Word, fields bool) model.Result {
	r := a.expandWord(w, fields, false)
	a.record(r)
	return r
}

func (a *engine) expandWord(w *syntax.Word, fields, quoted bool) model.Result {
	if a.err != nil || a.ctx.Err() != nil {
		if a.err == nil {
			a.err = a.ctx.Err()
		}
		return model.Result{Status: model.Error, Reason: "analysis stopped"}
	}
	raw := a.file.Raw(w)
	if a.On("expand-parameters") && strings.Contains(raw, "${") {
		w = &syntax.Word{Parts: a.lazyParts(w.Parts)}
	}
	r := model.Result{Location: a.loc(w), Original: raw, Value: raw, Status: model.Resolved}
	t := a.transaction(w)
	t.fields = fields
	dynamic := false

	skip := func(reason string) { r.Status = model.Skipped; r.Reason = reason }
	if fields && !a.On("expand-braces") {
		copy := *w
		if syntax.SplitBraces(&copy) {
			skip("brace expansion disabled")
		}
	}
	if !quoted && !a.On("expand-tilde") && (strings.HasPrefix(raw, "~") || strings.Contains(raw, ":~")) {
		skip("tilde expansion disabled")
	}
	syntax.Walk(w, func(n syntax.Node) bool {
		switch p := n.(type) {
		case *syntax.CmdSubst, *syntax.ProcSubst:
			dynamic = true
			return false
		case *syntax.ArithmExp:
			if !a.On("expand-arithmetic") {
				skip("arithmetic expansion disabled")
			}
		case *syntax.ParamExp:
			name := p.Param.Value
			t.positions[name] = append(t.positions[name], a.loc(p))
			advanced := p.Length || p.Excl || p.Names != 0 || p.Exp != nil || p.Slice != nil || p.Repl != nil
			if advanced && !a.On("expand-parameters") {
				skip("parameter operators disabled")
			}
			if p.Index != nil && !a.On("expand-arrays") {
				skip("array expansion disabled")
			}
			if p.Exp != nil {
				switch p.Exp.Op.String() {
				case ":-", "-", "=", ":=", "+", ":+", "?", ":?":
					t.allow[name] = true
				}
			}
			if p.Names != 0 {
				t.prefixes = append(t.prefixes, name)
				t.allow[name] = true
			}
			if p.Excl && p.Names == 0 && p.Index == nil && strings.Contains(a.env[name].Value, "[") {
				skip("indirect subscript")
			}
			if name == "LINENO" {
				t.deps = append(t.deps, name)
				a.env[name] = model.Variable{Name: name, Type: "string", Origin: model.Builtin, IsSet: true, Result: model.Result{Location: a.loc(p), Status: model.Resolved, Value: fmt.Sprint(p.Pos().Line())}}
			}
		case *syntax.ExtGlob:
			skip("extended glob")
		}
		return true
	})
	if r.Status != model.Resolved {
		return a.partial(w, r, quoted)
	}
	cfg := t.config()
	var err error
	switch {
	case fields:
		size := 0
		for field, e := range expand.FieldsSeq(cfg, w) {
			if e != nil {
				err = e
				break
			}
			size += len(field)
			if len(r.Fields) >= maxFields || size > 1<<20 {
				err = fmt.Errorf("field limit exceeded")
				break
			}
			if a.ctx.Err() != nil {
				err = a.ctx.Err()
				break
			}
			r.Fields = append(r.Fields, field)
		}
		r.Value = strings.Join(r.Fields, " ")
	case quoted:
		r.Value, err = expand.Document(cfg, w)
	default:
		r.Value, err = expand.AssignValue(cfg, w)
	}
	if dynamic && err != nil {
		a.globErr = nil
		r.Value = raw
		r.Fields = nil
		r.Status = model.Unresolved
		r.Reason = "dynamic nested expression"
		return a.partial(w, r, quoted)
	}
	editable := len(t.pending) == 0
	t.finish(&r, err)
	if r.Status != model.Resolved {
		return a.partial(w, r, quoted)
	}
	if t.globSkipped {
		r.Status = model.Skipped
		r.Reason = "pathname expansion disabled"
		if r.Value != raw {
			r.Status = model.Partial
		}
		return r
	}
	if editable && strings.ContainsAny(raw, "$~{*?[") {
		replacement, e := syntax.Quote(r.Value, syntax.LangBash)
		if fields {
			replacement, e = shell.Join(r.Fields...)
		}
		if quoted {
			replacement = doubleEscape.Replace(r.Value)
		} else if len(w.Parts) == 1 {
			if _, ok := w.Parts[0].(*syntax.DblQuoted); ok && (!fields || len(r.Fields) == 1) {
				replacement = "\"" + doubleEscape.Replace(r.Value) + "\""
			}
		}
		if e == nil && (!fields || len(r.Fields) > 0) {
			a.replace(w, replacement)
		}
	}
	return r
}

// Recover independent fragments when one part of a word is opaque.
func (a *engine) partial(w *syntax.Word, r model.Result, quoted bool) model.Result {
	var b strings.Builder
	known := false
	multi := len(w.Parts) > 1
	for _, p := range w.Parts {
		if a.err != nil {
			return r
		}
		raw := a.file.Raw(p)
		sub := model.Result{Original: raw, Value: raw, Location: a.loc(p), Status: model.Resolved}
		switch x := p.(type) {
		case *syntax.DblQuoted:
			if len(x.Parts) == 0 {
				continue
			}
			sub = a.expandWord(&syntax.Word{Parts: x.Parts}, false, true)
		case *syntax.CmdSubst:
			sub.Status = model.Unresolved
			sub.Reason = "command substitution"
			sub.Inner, sub.Dependencies = a.inner(x.Stmts)
		case *syntax.ProcSubst:
			sub.Status = model.Unresolved
			sub.Reason = "process substitution"
			sub.Inner, sub.Dependencies = a.inner(x.Stmts)
		default:
			if !multi {
				if r.Reason == "dynamic nested expression" {
					syntax.Walk(p, func(node syntax.Node) bool {
						switch x := node.(type) {
						case *syntax.CmdSubst, *syntax.ProcSubst:
							inner := a.expandWord(&syntax.Word{Parts: []syntax.WordPart{x.(syntax.WordPart)}}, false, false)
							a.record(inner)
							r.Inner = inner.Inner
							r.Reason = inner.Reason
							r.Dependencies = append(r.Dependencies, inner.Dependencies...)
							return false
						case *syntax.ParamExp:
							name := x.Param.Value
							r.Dependencies = append(r.Dependencies, name)
							a.refs[name] = append(a.refs[name], a.loc(x))
						}
						return true
					})
					r.Dependencies = unique(r.Dependencies)
				}
				if r.Reason == "" {
					r.Status = model.Unresolved
					r.Reason = "dynamic nested expression"
				}
				return r
			}
			sub = a.expandWord(&syntax.Word{Parts: []syntax.WordPart{p}}, false, quoted)
		}
		if multi {
			a.record(sub)
		}
		if sub.Status != model.Resolved {
			r.Status = sub.Status
			r.Reason = sub.Reason
			r.Inner = sub.Inner
		} else if sub.Value != "" {
			known = true
		}
		if b.Len()+len(sub.Value) > 1<<20 {
			a.err = fmt.Errorf("partial word limit")
			return r
		}
		b.WriteString(sub.Value)
		r.Dependencies = append(r.Dependencies, sub.Dependencies...)
	}
	if known && r.Status != model.Resolved {
		r.Status = model.Partial
	}
	r.Value = b.String()
	r.Dependencies = unique(r.Dependencies)
	return r
}

// Only inspect argument words. Never dispatch commands, source or functions here.
func (a *engine) inner(ss []*syntax.Stmt) (string, []string) {
	if len(ss) == 0 {
		return "", nil
	}
	old, edits := a.env, a.changes
	a.env = cloneEnv(old)
	a.changes = map[int]edit{}
	defer func() { a.env, a.changes = old, edits }()
	var deps []string
	for _, s := range ss {
		syntax.Walk(s, func(n syntax.Node) bool {
			if w, ok := n.(*syntax.Word); ok {
				r := a.word(w, true)
				deps = append(deps, r.Dependencies...)
				return false
			}
			return true
		})
	}
	start, end := int(ss[0].Pos().Offset()), int(ss[len(ss)-1].End().Offset())
	if start > end || end > len(a.file.Text) {
		return "", unique(deps)
	}
	return a.render(start, end), unique(deps)
}

// AssignValue evaluates operator arguments eagerly in mvdan/sh v3.15.
// Omit dead alternatives in a private copy. Never mutate a cached AST.
func (a *engine) lazyParts(parts []syntax.WordPart) []syntax.WordPart {
	out := slices.Clone(parts)
	for i, part := range parts {
		switch p := part.(type) {
		case *syntax.DblQuoted:
			q := *p
			q.Parts = a.lazyParts(p.Parts)
			out[i] = &q
		case *syntax.ParamExp:
			if p.Exp == nil || p.Exp.Word == nil || p.Index != nil || p.Excl {
				continue
			}
			v, ok := a.env[p.Param.Value]
			if ok && (v.Status != model.Resolved || v.IsArray) {
				continue
			}
			op := p.Exp.Op.String()
			set := v.IsSet && (!strings.HasPrefix(op, ":") || v.Value != "")
			ignore := false
			switch strings.TrimPrefix(op, ":") {
			case "-", "=", "?":
				ignore = set
			case "+":
				ignore = !set
			default:
				continue
			}
			q, e := *p, *p.Exp
			if ignore {
				e.Word = nil
			} else {
				arg := *e.Word
				arg.Parts = a.lazyParts(arg.Parts)
				e.Word = &arg
			}
			q.Exp = &e
			out[i] = &q
		}
	}
	return out
}
