// Package analyzer performs static data flow over Bash syntax trees.
package analyzer

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"shexpand/internal/environment"
	"shexpand/internal/parser"
	"shexpand/pkg/model"
)

type Options struct {
	Level                  int
	Inputs                 environment.Inputs
	Root                   string
	AllowSourceOutsideRoot bool
	Flags                  map[string]bool
	SourceMaps, SourceDirs []string
	SourceGroups           []string
}

// Levels defines the first level enabling each option. Glob is opt-in only.
var Levels = map[string]int{
	"expand-env":           1,
	"expand-variables":     2,
	"expand-parameters":    3,
	"expand-arithmetic":    3,
	"expand-braces":        3,
	"expand-tilde":         3,
	"expand-arrays":        3,
	"resolve-source":       4,
	"analyze-control-flow": 5,
	"expand-glob":          6,
}

func (o Options) On(flag string) bool {
	if o.Level == 0 {
		return false
	}
	if v, ok := o.Flags[flag]; ok {
		return v
	}
	return o.Level >= Levels[flag]
}

type edit struct {
	end  int
	text string
}
type engine struct {
	flow
	loader
	Options
	paths       sourcePaths
	ctx         context.Context
	env         environment.Env
	report      *model.Report
	file        *parser.File
	refs        map[string][]model.Location
	changes     map[int]edit
	err         error
	work        int
	globEntries int
	globErr     error
}

func newEngine(ctx context.Context, opts Options) (*engine, error) {
	if opts.On("expand-glob") && opts.Root == "" {
		return nil, fmt.Errorf("--expand-glob requires --root")
	}
	if opts.Level < 0 || opts.Level > 5 {
		return nil, fmt.Errorf("level must be 0..5")
	}
	r := &model.Report{
		Version: "1.0", Confidence: "high",
		Graph: map[string][]string{}, Variables: map[string]model.Variable{},
		Sources: []model.Source{}, Results: []model.Result{}, Unresolved: []model.Result{},
		Diagnostics: []model.Result{}, Assignments: []model.Assignment{},
	}
	a := &engine{flow: flow{funcs: map[string]function{}}, Options: opts, ctx: ctx, report: r, env: environment.Env{}, refs: map[string][]model.Location{}}
	if err := a.paths.configure(ctx, opts); err != nil {
		return nil, err
	}
	if opts.On("expand-env") {
		env, err := opts.Inputs.Load(ctx)
		if err != nil {
			return nil, err
		}
		a.env = env
	}
	return a, nil
}

func Analyze(ctx context.Context, opts Options, files ...*parser.File) (*model.Report, error) {
	a, err := newEngine(ctx, opts)
	if err != nil {
		return nil, err
	}
	r := a.report
	for _, f := range files {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err := a.entry(f); err != nil {
			return nil, err
		}
	}
	for name, locs := range a.refs {
		if _, ok := a.env[name]; !ok {
			a.env[name] = model.Variable{Name: name, Type: "unknown", Origin: model.Missing, Result: model.Result{Status: model.Unknown, Reason: "undefined variable", Location: locs[0]}}
		}
	}
	for name, v := range a.env {
		if v.Origin == model.Host && len(a.refs[name]) == 0 {
			continue
		}
		v.References = a.refs[name]
		v.Confidence = "high"
		if v.Status != model.Resolved {
			v.Confidence = "low"
		}
		r.Variables[name] = v
		r.Graph[name] = v.Dependencies
	}
	return r, ctx.Err()
}

func (a *engine) visit(f *parser.File, entry bool) {
	old, changes := a.file, a.changes
	a.file, a.changes = f, map[int]edit{}
	out := &model.File{Depth: a.sourceDepth, Path: f.Name, Original: f.Text, Expanded: f.Text, Entry: entry}
	a.report.Files = append(a.report.Files, out)
	if a.Level > 0 {
		a.stmts(f.AST.Stmts)
		out.Expanded = a.render(0, len(f.Text))
	}
	a.file, a.changes = old, changes
}
func (a *engine) render(start, end int) string {
	var b strings.Builder
	for _, i := range slices.Sorted(maps.Keys(a.changes)) {
		e := a.changes[i]
		if i < start || e.end > end {
			continue
		}
		b.WriteString(a.file.Text[start:i])
		b.WriteString(e.text)
		start = e.end
	}
	return b.String() + a.file.Text[start:end]
}
func (a *engine) loc(n syntax.Node) model.Location {
	return model.Location{File: a.file.Name, Line: n.Pos().Line(), Column: n.Pos().Col()}
}
func (a *engine) record(r model.Result) {
	if a.err != nil {
		return
	}
	a.work += len(r.Value) + len(r.Original) + len(r.Inner) + len(r.Dependencies)*16 + 128
	if a.work > 16<<20 || len(a.report.Results) >= 100000 {
		a.err = fmt.Errorf("analysis result budget exceeded")
		return
	}
	a.report.Results = append(a.report.Results, r)
	if r.Status != model.Resolved {
		a.report.Unresolved = append(a.report.Unresolved, r)
		if r.Status != model.Skipped {
			a.report.Confidence = "partial"
		}
	}
}
func (a *engine) warn(n syntax.Node, status model.Status, reason string) {
	r := model.Result{Location: a.loc(n), Original: a.file.Raw(n), Status: status, Reason: reason}
	a.report.Diagnostics = append(a.report.Diagnostics, r)
	a.record(r)
}
func (a *engine) stmts(ss []*syntax.Stmt) truth {
	result := maybe
	for _, s := range ss {
		result = a.stmt(s)
		if a.err != nil {
			break
		}
	}
	return result
}
func (a *engine) statement(s *syntax.Stmt) truth {
	switch c := s.Cmd.(type) {
	case *syntax.CallExpr:
		for _, x := range c.Assigns {
			a.assign(x, "", "", len(c.Args) == 0)
		}
		var args []model.Result
		for i, w := range c.Args {
			if a.err != nil {
				return maybe
			}
			arg := a.word(w, true)
			// Replacing a command name can introduce a reserved word or an assignment.
			if i == 0 && w.Lit() == "" {
				if arg.Status == model.Resolved && len(arg.Fields) == 1 && arg.Value != "" && !strings.ContainsAny(arg.Value, "'\n") {
					// A quoted name stays a command even when it spells "if" or "A=B".
					i := int(w.Pos().Offset())
					if prev, ok := a.changes[i]; ok && prev.text != a.file.Raw(w) {
						a.changes[i] = edit{int(w.End().Offset()), "'" + arg.Value + "'"}
					}
				} else {
					a.replace(w, a.file.Raw(w))
				}
			}
			args = append(args, arg)
		}
		return a.call(c, args)
	case *syntax.DeclClause:
		flags := ""
		for _, x := range c.Args {
			if x.Name == nil {
				if x.Value != nil && strings.HasPrefix(x.Value.Lit(), "-") {
					flags += x.Value.Lit()
				} else {
					a.warn(x, model.Unknown, "dynamic declaration")
				}
				continue
			}
			a.assign(x, c.Variant.Value, flags, true)
		}
	default:
		return a.control(s)
	}
	return maybe
}
func (a *engine) save(v model.Variable) {
	if a.err != nil {
		return
	}
	if old := a.env[v.Name]; old.IsReadonly {
		r := model.Result{Location: v.Location, Original: v.Original, Status: model.Error, Reason: "readonly variable " + v.Name}
		a.report.Diagnostics = append(a.report.Diagnostics, r)
		a.record(r)
		return
	}
	a.work += len(v.Value) + len(v.Original) + len(v.Elements)*32 + 128
	if len(v.Value) > 1<<20 || a.work > 16<<20 {
		a.err = fmt.Errorf("assignment budget exceeded")
		return
	}
	v.Origin = model.Script
	v.History = append(slices.Clone(v.History), len(a.report.Assignments))
	a.report.Assignments = append(a.report.Assignments, model.Assignment{Name: v.Name, Result: v.Result})
	a.env[v.Name] = v
}
func (a *engine) assign(x *syntax.Assign, kind, flags string, persist bool) {
	name := x.Name.Value
	v := a.env[name]
	v.Name = name
	if v.Type == "" {
		v.Type = "string"
	}
	v.IsExported = v.IsExported || kind == "export" || strings.Contains(flags, "x")
	v.IsReadonly = v.IsReadonly || kind == "readonly" || strings.Contains(flags, "r")
	v.IsLocal = v.IsLocal || kind == "local"
	if x.Array != nil || x.Index != nil || v.IsArray || strings.ContainsAny(flags, "aA") {
		a.array(x, v, flags, persist)
		return
	}
	r := model.Result{Status: model.Resolved}
	if x.Value != nil {
		r = a.word(x.Value, false)
	}
	if !persist || !a.On("expand-variables") {
		return
	}

	if kind == "declare" && strings.ContainsAny(flags, "inlu") {
		r.Status = model.Unknown
		r.Reason = "unsupported declaration attributes"
		a.warn(x, r.Status, r.Reason)
	}
	if x.Naked {
		r = v.Result
		if r.Status == "" {
			r.Status = model.Resolved
		}
	} else {
		if x.Append {
			r.Value = v.Value + r.Value
			r.Dependencies = unique(append(r.Dependencies, v.Dependencies...))
			if v.Status != "" && v.Status != model.Resolved {
				r.Status = model.Partial
				r.Reason = "previous value unresolved"
			}
		}
		v.IsSet = true
	}
	if curr := a.env[name]; len(curr.History) > len(v.History) {
		v.History = curr.History
	}
	r.Location = a.loc(x)
	v.Result = r
	a.save(v)
}
func unique(s []string) []string { slices.Sort(s); return slices.Compact(s) }
