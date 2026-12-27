package analyzer

import (
	"fmt"
	"mvdan.cc/sh/v3/syntax"
	"os"
	"path/filepath"
	"shexpand/internal/parser"
	"shexpand/pkg/model"
	"strings"
)

const maxDepth = 24

type loader struct {
	root        *os.Root
	base        string
	active      map[string]bool
	cache       map[string]*parser.File
	bytes       int
	conditional int
}

func (a *engine) entry(f *parser.File) error {
	a.loader = loader{active: map[string]bool{}, cache: map[string]*parser.File{}}
	if a.On("resolve-source") || a.On("expand-glob") {
		path, err := filepath.Abs(f.Name)
		if err != nil {
			return err
		}
		base := filepath.Dir(path)
		if a.Root != "" {
			base, err = filepath.Abs(a.Root)
			if err != nil {
				return err
			}
		}
		a.base = base
		root, err := os.OpenRoot(base)
		if err != nil {
			return err
		}
		defer root.Close()
		a.root = root
		if f.Name != "-" {
			key, err := filepath.Rel(base, path)
			if err != nil || !filepath.IsLocal(key) {
				return fmt.Errorf("%s: entry outside root", f.Name)
			}
			if _, err = root.Stat(key); err != nil {
				return err
			}
			a.active[key] = true
		}
	}
	a.visit(f, true)
	return a.err
}
func (a *engine) source(c *syntax.CallExpr, args []model.Result) {
	edge := model.Source{Location: a.loc(c), Depth: len(a.active), Status: model.Resolved}
	if len(args) > 1 {
		edge.Path = args[1].Value
	}
	fail := func(s model.Status, why string) {
		edge.Status = s
		edge.Reason = why
		a.report.Sources = append(a.report.Sources, edge)
		a.warn(c, s, why)
	}
	if !a.On("resolve-source") {
		fail(model.Skipped, "source disabled")
		return
	}
	if len(args) < 2 || args[1].Status != model.Resolved || len(args[1].Fields) != 1 || edge.Path == "" || strings.ContainsAny(edge.Path, "*?[") {
		fail(model.Unknown, "dynamic source path")
		return
	}
	if edge.Depth >= maxDepth || len(a.report.Sources) >= 256 {
		fail(model.Error, "source depth or count limit")
		return
	}
	dir, err := filepath.Abs(filepath.Dir(a.file.Name))
	if err != nil {
		fail(model.Error, err.Error())
		return
	}
	path := edge.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	key, err := filepath.Rel(a.base, path)
	if err != nil || !filepath.IsLocal(key) {
		fail(model.Error, "source outside root")
		return
	}
	edge.Path = filepath.Join(a.base, key)
	if a.active[key] {
		fail(model.Error, "source cycle")
		return
	}
	f := a.cache[key]
	if f == nil {
		info, err := a.root.Stat(key)
		if err != nil {
			fail(model.Error, err.Error())
			return
		}
		if !info.Mode().IsRegular() {
			fail(model.Error, "source must be a regular file")
			return
		}
		fd, err := a.root.Open(key)
		if err != nil {
			fail(model.Error, err.Error())
			return
		}
		f, err = parser.Parse(a.ctx, edge.Path, fd)
		fd.Close()
		if err != nil {
			fail(model.Error, err.Error())
			return
		}
		a.cache[key] = f
	}
	a.bytes += len(f.Text)
	if a.bytes > 8<<20 {
		fail(model.Error, "source byte budget exceeded")
		return
	}
	if a.conditional > 0 {
		edge.Status = model.Unknown
		edge.Reason = "conditional source"
	}
	a.report.Sources = append(a.report.Sources, edge)
	a.active[key] = true
	a.visit(f, false)
	delete(a.active, key)
}
