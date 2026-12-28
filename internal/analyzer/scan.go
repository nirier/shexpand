package analyzer

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"mvdan.cc/sh/v3/syntax"

	"shexpand/internal/parser"
	"shexpand/pkg/model"
)

type ScanFile struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Sourced bool   `json:"sourced"`
}

type Reference struct {
	model.Location
	Path   string       `json:"path"`
	Status model.Status `json:"status"`
	Reason string       `json:"reason,omitempty"`
}

type ScanResult struct {
	Files    []ScanFile  `json:"files"`
	Sources  []Reference `json:"source_dependencies"`
	Warnings []string    `json:"warnings,omitempty"`
}

// Scan treats each candidate as an independent entry. Only the initial
// environment and path rules are shared, never assignments or functions.
func Scan(ctx context.Context, opts Options, dir string) (*ScanResult, error) {
	template, err := newEngine(ctx, opts)
	if err != nil {
		return nil, err
	}
	start, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	template.base, err = filepath.Abs(cmp.Or(opts.Root, start))
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(template.base, start)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("%s: scan directory outside root", dir)
	}
	root, err := os.OpenRoot(template.base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	tree, err := root.OpenRoot(rel)
	if err != nil {
		return nil, err
	}
	defer tree.Close()
	template.root = root

	result := &ScanResult{Files: []ScanFile{}, Sources: []Reference{}}
	files := map[string]ScanFile{}
	seen := map[Reference]bool{}
	// Keep displayed paths relative to the caller when DIR is relative.
	display := func(path string) string {
		if sub, err := filepath.Rel(start, path); err == nil && filepath.IsLocal(sub) {
			return filepath.Join(dir, sub)
		}
		return path
	}
	err = fs.WalkDir(tree.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if name == "." {
				return err
			}
			result.Warnings = append(result.Warnings, err.Error())
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		local := filepath.FromSlash(name)
		path := filepath.Join(start, local)
		kind, f, err := parser.Candidate(ctx, tree, local, path, d)
		if kind != "" {
			files[path] = ScanFile{Path: display(path), Kind: kind, Sourced: files[path].Sourced}
		}
		if err != nil {
			result.Warnings = append(result.Warnings, err.Error())
		}
		if f == nil || !opts.On("resolve-source") {
			return ctx.Err()
		}
		report, err := template.scanSources(f)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("%s: %v", path, err))
		}
		if report == nil {
			return ctx.Err()
		}
		for _, file := range report.Files {
			if file.Entry {
				continue
			}
			if sub, err := filepath.Rel(start, file.Path); err == nil && filepath.IsLocal(sub) {
				files[file.Path] = ScanFile{Path: display(file.Path), Kind: cmp.Or(files[file.Path].Kind, "fragment"), Sourced: true}
			}
		}
		for _, edge := range report.Sources {
			ref := Reference{edge.Location, edge.Path, edge.Status, edge.Reason}
			ref.File = display(ref.File)
			if edge.Operand != "" {
				ref.Path = display(ref.Path)
			}
			if !seen[ref] {
				seen[ref] = true
				result.Sources = append(result.Sources, ref)
			}
		}
		return ctx.Err()
	})
	if err != nil {
		return nil, err
	}
	for _, path := range slices.Sorted(maps.Keys(files)) {
		result.Files = append(result.Files, files[path])
	}
	slices.SortStableFunc(result.Sources, func(a, b Reference) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column))
	})
	return result, ctx.Err()
}

func (base *engine) scanSources(f *parser.File) (*model.Report, error) {
	var calls []*syntax.CallExpr
	for n := range syntax.Preorder(f.AST) {
		if c, ok := n.(*syntax.CallExpr); ok && len(c.Args) > 1 {
			switch c.Args[0].Lit() {
			case ".", "source":
				calls = append(calls, c)
			}
		}
	}
	if len(calls) == 0 {
		return nil, nil
	}
	a := engine{
		ctx: base.ctx, Options: base.Options, paths: base.paths,
		env: cloneEnv(base.env), refs: map[string][]model.Location{}, report: &model.Report{},
		flow: flow{funcs: map[string]function{}},
		loader: loader{
			root: base.root, base: base.base,
			active: map[string]bool{f.Name: true}, cache: map[string]*parser.File{},
		},
	}
	a.visit(f, true)

	// A directory inventory also covers guards and uncalled functions. Probe
	// missed calls in isolation, without assuming the entry's final bindings.
	visited := map[model.Location]bool{}
	a.report.Sources = slices.DeleteFunc(a.report.Sources, func(edge model.Source) bool {
		if edge.Status == model.Skipped {
			return true
		}
		visited[edge.Location] = true
		return false
	})
	a.file, a.changes = f, map[int]edit{}
	a.conditional++
	for _, c := range calls {
		if a.err != nil {
			break
		}
		if !visited[a.loc(c)] {
			a.env = cloneEnv(base.env)
			a.funcs = map[string]function{}
			a.stmt(&syntax.Stmt{Cmd: c})
		}
	}
	return a.report, a.err
}
