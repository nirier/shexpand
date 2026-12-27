package analyzer

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/shell"
	"mvdan.cc/sh/v3/syntax"

	"shexpand/internal/environment"
	"shexpand/internal/parser"
	"shexpand/pkg/model"
)

type truth int

const (
	maybe truth = 0
	yes   truth = 1
	no    truth = -1
)

func decide(ok bool) truth {
	if ok {
		return yes
	}
	return no
}

type function struct {
	file *parser.File
	body *syntax.Stmt
}
type flow struct {
	funcs                  map[string]function
	depth, steps, branches int
}

func (a *engine) stmt(s *syntax.Stmt) truth {
	if a.err != nil {
		return maybe
	}
	a.steps++
	if a.steps > 20000 || a.depth > 64 {
		a.err = fmt.Errorf("static analysis step or recursion limit")
		return maybe
	}
	if a.ctx.Err() != nil {
		a.err = a.ctx.Err()
		return maybe
	}
	a.depth++
	defer func() { a.depth-- }()
	if s.Background {
		a.isolate(func() { a.statement(s) })
		return maybe
	}
	for _, redirect := range s.Redirs {
		if redirect.Hdoc != nil && len(redirect.Hdoc.Parts) > 0 {
			// Keep the delimiter and body untouched in emitted Bash.
			old := a.changes
			a.changes = map[int]edit{}
			r := a.expandWord(redirect.Hdoc, false, true)
			a.record(r)
			a.changes = old
		} else if redirect.Word != nil {
			a.word(redirect.Word, false)
		}
	}
	result := a.statement(s)
	if len(s.Redirs) > 0 {
		return maybe
	}
	if s.Negated {
		return -result
	}
	return result
}
func (a *engine) isolate(fn func()) {
	old, funcs := a.env, a.funcs
	a.env = cloneEnv(old)
	a.funcs = maps.Clone(funcs)
	fn()
	a.env, a.funcs = old, funcs
}

func (a *engine) control(s *syntax.Stmt) truth {
	enabled := a.On("analyze-control-flow")
	switch c := s.Cmd.(type) {
	case nil:
		return maybe
	case *syntax.Block:
		return a.stmts(c.Stmts)
	case *syntax.Subshell:
		a.isolate(func() { a.stmts(c.Stmts) })
	case *syntax.FuncDecl:
		if enabled && c.Name != nil {
			a.funcs[c.Name.Value] = function{a.file, c.Body}
		} else {
			a.warn(c, model.Skipped, "function body deferred")
		}
	case *syntax.BinaryCmd:
		op := c.Op.String()
		if op == "|" || op == "|&" {
			a.isolate(func() { a.stmt(c.X) })
			a.isolate(func() { a.stmt(c.Y) })
			return maybe
		}
		left := a.stmt(c.X)
		if !enabled {
			a.skipFlow(c.Y)
			return maybe
		}
		if left == maybe {
			a.fork(c, []func(){func() { a.stmt(c.Y) }, func() {}})
			return maybe
		}
		if (left == yes) == (op == "&&") {
			return a.stmt(c.Y)
		}
		return left
	default:
		if !enabled {
			a.skipFlow(s)
			return maybe
		}
		switch x := s.Cmd.(type) {
		case *syntax.IfClause:
			a.ifClause(x)
		case *syntax.CaseClause:
			a.caseClause(x)
		case *syntax.ForClause:
			a.forClause(x)
		case *syntax.WhileClause:
			a.whileClause(x)
		case *syntax.TestClause:
			return a.test(x.X)
		case *syntax.ArithmCmd:
			if a.On("expand-arithmetic") {
				return a.arithmetic(x.X)
			}
			a.warn(x, model.Skipped, "arithmetic disabled")
		default:
			a.warn(s, model.Skipped, fmt.Sprintf("unsupported %T", s.Cmd))
		}
	}
	return maybe
}
func (a *engine) skipFlow(n syntax.Node) {
	a.warn(n, model.Skipped, "control flow disabled")
	syntax.Walk(n, func(node syntax.Node) bool {
		switch x := node.(type) {
		case *syntax.FuncDecl, *syntax.CmdSubst, *syntax.ProcSubst:
			return false
		case *syntax.Assign:
			if x.Name != nil && a.On("expand-variables") {
				v := a.env[x.Name.Value]
				v.Name = x.Name.Value
				v.Result = model.Result{Location: a.loc(x), Original: a.file.Raw(x), Status: model.Unknown, Reason: "control flow disabled"}
				a.save(v)
			}
		case *syntax.CallExpr:
			if len(x.Args) > 1 && (x.Args[0].Lit() == "source" || x.Args[0].Lit() == ".") {
				a.report.Sources = append(a.report.Sources, model.Source{Location: a.loc(x), Path: a.file.Raw(x.Args[1]), Depth: a.sourceDepth + 1, Status: model.Skipped, Reason: "control flow disabled"})
			}
		}
		return true
	})
}

// fork joins all alternatives, including the unchanged state for a missing else.
func (a *engine) fork(n syntax.Node, paths []func()) {
	a.branches += len(paths)
	if a.branches > 256 {
		a.err = fmt.Errorf("branch analysis limit")
		return
	}
	base, funcs := a.env, a.funcs
	variants := []environment.Env{}
	keys := map[string]bool{}
	a.conditional++
	for _, fn := range paths {
		a.env = cloneEnv(base)
		a.funcs = maps.Clone(funcs)
		fn()
		if a.err != nil {
			break
		}
		variants = append(variants, a.env)
		for k, v := range a.env {
			if len(v.History) != len(base[k].History) {
				keys[k] = true
			}
		}
	}
	a.conditional--
	a.env, a.funcs = base, funcs
	if a.err != nil {
		return
	}
	a.warn(n, model.Unknown, "dynamic condition")
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		first := variants[0][key]
		merged := first
		merged.Name = key
		merged.History = slices.Clone(base[key].History)
		same := true
		var choices, deps []string
		for _, env := range variants {
			v := env[key]
			if v.Status != model.Resolved || v.Value != first.Value || v.IsSet != first.IsSet || !maps.Equal(v.Elements, first.Elements) || v.Type != first.Type || v.IsReadonly != first.IsReadonly || v.IsExported != first.IsExported {
				same = false
			}
			if v.Status == model.Resolved && v.IsSet {
				choices = append(choices, v.Value)
			} else {
				choices = append(choices, v.Possible...)
			}
			deps = append(deps, v.Dependencies...)
			if count := len(base[key].History); len(v.History) > count {
				merged.History = append(merged.History, v.History[count:]...)
			}
		}
		if !same {
			merged.Result = model.Result{Location: a.loc(n), Original: key, Status: model.Unknown, Reason: "dynamic condition", Possible: unique(choices)}
			if merged.Type == "" {
				merged.Type = "unknown"
			}
			merged.IsSet = false
			merged.Elements = nil
			merged.Origin = model.Script
		}
		merged.Dependencies = unique(deps)
		a.env[key] = merged
	}
}
func (a *engine) ifClause(c *syntax.IfClause) {
	if c == nil {
		return
	}
	if len(c.Cond) == 0 {
		a.stmts(c.Then)
		return
	}
	then := func() { a.stmts(c.Then) }
	other := func() { a.ifClause(c.Else) }
	switch a.stmts(c.Cond) {
	case yes:
		then()
	case no:
		other()
	default:
		a.fork(c, []func(){then, other})
	}
}
func (a *engine) match(w *syntax.Word, value string) truth {
	t := a.transaction(w)
	p, err := expand.Pattern(t.config(), w)
	r := model.Result{Location: a.loc(w), Original: a.file.Raw(w), Status: model.Resolved, Value: p}
	t.finish(&r, err)
	a.record(r)
	if r.Status != model.Resolved {
		return maybe
	}
	ok, err := shell.Match(p, value)
	if err != nil {
		return maybe
	}
	return decide(ok)
}
func (a *engine) caseClause(c *syntax.CaseClause) {
	v := a.word(c.Word, false)
	var paths []func()
	complete := false
	for _, item := range c.Items {
		if item.Op.String() == ";&" || item.Op.String() == ";;&" {
			a.skipFlow(c)
			return
		}
		hit := no
		for _, p := range item.Patterns {
			m := maybe
			if p.Lit() == "*" {
				m = yes
			} else if v.Status == model.Resolved {
				m = a.match(p, v.Value)
			}
			if m != no {
				hit = m
			}
			if m == yes {
				break
			}
		}
		if hit != no {
			paths = append(paths, func() { a.stmts(item.Stmts) })
		}
		if hit == yes {
			complete = true
			break
		}
	}
	if !complete {
		paths = append(paths, func() {})
	}
	if len(paths) == 1 {
		paths[0]()
	} else {
		a.fork(c, paths)
	}
}
func (a *engine) forClause(c *syntax.ForClause) {
	loop, ok := c.Loop.(*syntax.WordIter)
	if !ok || c.Select || !a.On("expand-variables") {
		a.skipFlow(c)
		return
	}
	var values []string
	known := loop.InPos.IsValid()
	for _, w := range loop.Items {
		r := a.word(w, true)
		if r.Status != model.Resolved || !a.On("expand-glob") && strings.ContainsAny(w.Lit(), "*?[") {
			known = false
			break
		}
		values = append(values, r.Fields...)
		if len(values) > 256 {
			known = false
			break
		}
	}
	body := func(value string, status model.Status) {
		v := a.env[loop.Name.Value]
		v.Name = loop.Name.Value
		v.Type = "string"
		v.IsSet = true
		v.Result = model.Result{Location: a.loc(loop), Value: value, Status: status, Original: a.file.Raw(loop)}
		if status == model.Unknown {
			v.Reason = "dynamic iteration"
		}
		a.save(v)
		a.stmts(c.Do)
	}
	if !known {
		a.fork(c, []func(){func() {}, func() { body("", model.Unknown) }})
		return
	}
	for _, value := range values {
		body(value, model.Resolved)
		if a.err != nil {
			return
		}
	}
}
func (a *engine) whileClause(c *syntax.WhileClause) {
	for i := range 65 {
		v := a.stmts(c.Cond)
		if c.Until {
			v = -v
		}
		if v == no {
			return
		}
		if v == maybe || i == 64 {
			a.fork(c, []func(){func() {}, func() { a.stmts(c.Do) }})
			return
		}
		a.stmts(c.Do)
		if a.err != nil {
			return
		}
	}
}
func (a *engine) arithmetic(expr syntax.ArithmExpr) truth {
	t := a.transaction(expr)
	value, err := expand.Arithm(t.config(), expr)
	r := model.Result{Location: a.loc(expr), Original: a.file.Raw(expr), Value: strconv.Itoa(value), Status: model.Resolved}
	t.finish(&r, err)
	a.record(r)
	if r.Status != model.Resolved {
		return maybe
	}
	return decide(value != 0)
}
func (a *engine) test(expr syntax.TestExpr) truth {
	switch x := expr.(type) {
	case *syntax.ParenTest:
		return a.test(x.X)
	case *syntax.Word:
		r := a.word(x, false)
		if r.Status == model.Resolved {
			return decide(r.Value != "")
		}
	case *syntax.UnaryTest:
		switch x.Op.String() {
		case "!":
			return -a.test(x.X)
		case "-n":
			return a.test(x.X)
		case "-z":
			return -a.test(x.X)
		}
	case *syntax.BinaryTest:
		op := x.Op.String()
		if op == "&&" || op == "||" {
			lhs := a.test(x.X)
			if op == "&&" && lhs == no || op == "||" && lhs == yes || lhs == maybe {
				return lhs
			}
			return a.test(x.Y)
		}
		l, ok := x.X.(*syntax.Word)
		if !ok {
			return maybe
		}
		right, ok := x.Y.(*syntax.Word)
		if !ok {
			return maybe
		}
		lhs := a.word(l, false)
		if lhs.Status != model.Resolved {
			return maybe
		}
		if op == "==" || op == "=" || op == "!=" {
			v := a.match(right, lhs.Value)
			if op == "!=" {
				return -v
			}
			return v
		}
		rhs := a.word(right, false)
		if rhs.Status == model.Resolved {
			return compare(lhs.Value, op, rhs.Value)
		}
	}
	return maybe
}
func compare(l, op, r string) truth {
	switch op {
	case "=", "==":
		return decide(l == r)
	case "!=":
		return decide(l != r)
	}
	x, err := strconv.Atoi(l)
	if err != nil {
		return maybe
	}
	y, err := strconv.Atoi(r)
	if err != nil {
		return maybe
	}
	switch op {
	case "-eq":
		return decide(x == y)
	case "-ne":
		return decide(x != y)
	case "-lt":
		return decide(x < y)
	case "-le":
		return decide(x <= y)
	case "-gt":
		return decide(x > y)
	case "-ge":
		return decide(x >= y)
	}
	return maybe
}
func (a *engine) call(c *syntax.CallExpr, args []model.Result) truth {
	if len(args) == 0 {
		if len(c.Assigns) > 0 {
			for _, x := range c.Assigns {
				if v := a.env[x.Name.Value]; v.Status != model.Resolved || v.Location != a.loc(x) {
					return maybe
				}
			}
			return yes
		}
		return maybe
	}
	name := c.Args[0].Lit()
	switch name {
	case "source", ".":
		a.source(c, args)
	case "eval", "trap":
		a.warn(c, model.Unresolved, "dynamic code disabled")
	case "":
		if args[0].Status != model.Resolved || len(args[0].Fields) != 1 {
			a.warn(c, model.Unknown, "dynamic command name")
		} else {
			a.warn(c, model.Skipped, "computed command not dispatched")
		}
	case "unset", "read":
		if a.On("expand-variables") {
			for _, arg := range c.Args[1:] {
				k := arg.Lit()
				if !syntax.ValidName(k) {
					a.warn(arg, model.Unknown, "dynamic binding")
					continue
				}
				v := a.env[k]
				v.Name = k
				v.Type = "string"
				v.IsSet = false
				v.Elements = nil
				v.IsArray = false
				v.IsAssociativeArray = false
				v.Result = model.Result{Location: a.loc(arg), Original: a.file.Raw(c), Status: model.Resolved}
				if name == "read" {
					v.Status = model.Unknown
					v.Reason = "runtime input"
					a.record(v.Result)
				}
				a.save(v)
			}
		}
	}
	if !a.On("analyze-control-flow") {
		return maybe
	}
	if f, ok := a.funcs[name]; ok {
		old, changes := a.file, a.changes
		a.file, a.changes = f.file, map[int]edit{}
		a.functionBody(f, args)
		if old == f.file {
			for i, e := range a.changes {
				if prev, ok := changes[i]; ok && prev.text != e.text {
					e.text = old.Text[i:e.end]
				}
				changes[i] = e
			}
		}
		a.file, a.changes = old, changes
		return maybe
	}
	switch name {
	case "true", ":":
		return yes
	case "false":
		return no
	case "[", "test":
		args = args[1:]
		if name == "[" && len(args) > 0 && args[len(args)-1].Value == "]" {
			args = args[:len(args)-1]
		}
		for _, r := range args {
			if r.Status != model.Resolved || len(r.Fields) != 1 {
				return maybe
			}
		}
		if len(args) == 3 {
			return compare(args[0].Value, args[1].Value, args[2].Value)
		}
		if len(args) == 2 {
			switch args[0].Value {
			case "-z":
				return decide(args[1].Value == "")
			case "-n":
				return decide(args[1].Value != "")
			}
		}
	}
	return maybe
}
func (a *engine) functionBody(f function, args []model.Result) {
	old := a.env
	a.env = cloneEnv(old)
	for k := range a.env {
		if _, err := strconv.Atoi(k); err == nil {
			delete(a.env, k)
		}
	}
	for i, arg := range args[1:] {
		name := strconv.Itoa(i + 1)
		a.env[name] = model.Variable{Name: name, Origin: model.Builtin, IsLocal: true, IsSet: true, Type: "string", Result: arg}
	}
	a.stmt(f.body)
	for k, v := range a.env {
		if !v.IsLocal {
			old[k] = v
		}
	}
	a.env = old
}
