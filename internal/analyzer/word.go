package analyzer

import (
	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/syntax"
	"shexpand/pkg/model"
	"strings"
)

func (a *engine) word(w *syntax.Word, fields bool) model.Result {
	r := model.Result{Location: a.loc(w), Original: a.file.Raw(w), Status: model.Resolved}
	var b strings.Builder
	known := false
	var parts func([]syntax.WordPart, bool)
	parts = func(ps []syntax.WordPart, quoted bool) {
		for _, p := range ps {
			raw := a.file.Raw(p)
			val := raw
			status := model.Resolved
			reason := ""
			switch x := p.(type) {
			case *syntax.Lit, *syntax.SglQuoted:
				one := &syntax.Word{Parts: []syntax.WordPart{p}}
				if quoted {
					val, _ = expand.Document(nil, one)
				} else {
					val, _ = expand.Document(nil, one)
					if _, ok := p.(*syntax.SglQuoted); ok {
						val, _ = expand.Literal(nil, one)
					}
				}
			case *syntax.DblQuoted:
				parts(x.Parts, true)
				continue
			case *syntax.ParamExp:
				name := x.Param.Value
				a.refs[name] = append(a.refs[name], a.loc(p))
				r.Dependencies = append(r.Dependencies, name)
				v := a.env[name]
				if x.Index != nil || x.Exp != nil || x.Length || x.Excl || x.Repl != nil || x.Slice != nil {
					status = model.Skipped
					reason = "advanced expansion disabled"
				} else if !v.IsSet || v.Status != model.Resolved {
					status = model.Unknown
					reason = "dependency " + name + " is unresolved"
				} else {
					val = v.Value
					replacement, _ := syntax.Quote(val, syntax.LangBash)
					if quoted {
						replacement = strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "$", "\\$", "`", "\\`").Replace(val)
					}
					a.changes[int(p.Pos().Offset())] = edit{int(p.End().Offset()), replacement}
				}
			case *syntax.CmdSubst:
				status = model.Unresolved
				reason = "command substitution"
			case *syntax.ProcSubst:
				status = model.Unresolved
				reason = "process substitution"
			default:
				status = model.Skipped
				reason = "unsupported expansion"
			}
			if status != model.Resolved {
				r.Status = status
				r.Reason = reason
			} else if val != "" {
				known = true
			}
			b.WriteString(val)
		}
	}
	parts(w.Parts, false)
	r.Value = b.String()
	r.Dependencies = unique(r.Dependencies)
	if known && r.Status != model.Resolved {
		r.Status = model.Partial
	}
	a.record(r)
	return r
}
