package analyzer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"shexpand/internal/parser"
	"shexpand/internal/sourcegroup"
)

type sourceMap struct{ from, to string }

type sourcePaths struct {
	maps []sourceMap
	dirs []string
}

func (o Options) SourceRules(ctx context.Context) (sourcegroup.Rules, error) {
	return sourcegroup.Resolve(ctx, o.SourceGroups, sourcegroup.Rules{Maps: o.SourceMaps, Dirs: o.SourceDirs})
}

func (p *sourcePaths) configure(ctx context.Context, o Options) error {
	rules, err := o.SourceRules(ctx)
	if err != nil {
		return err
	}
	for _, rule := range rules.Maps {
		from, to, _ := strings.Cut(rule, "=")
		p.maps = append(p.maps, sourceMap{from, to})
	}
	p.dirs = rules.Dirs
	return nil
}

func (p sourcePaths) primary(name, dir string) string {
	path := name
	if !filepath.IsAbs(name) {
		path = filepath.Join(dir, name)
	}
	// Match whole path components. Later rules replace equally specific ones.
	best, result := -1, path
	for _, rule := range p.maps {
		if len(rule.from) < best {
			continue
		}
		target := name
		if filepath.IsAbs(rule.from) {
			target = path
		}
		suffix, err := filepath.Rel(rule.from, target)
		if err == nil && filepath.IsLocal(suffix) {
			best, result = len(rule.from), filepath.Join(rule.to, suffix)
		}
	}
	return result
}

var errOutsideRoot = errors.New("source outside root")

func (a *engine) findSource(name, dir string) (string, *parser.File, error) {
	name = filepath.Clean(name)
	path := a.paths.primary(name, dir)
	f, err := a.loadSource(path)
	// Never probe an external original path. Only try local alternatives for
	// absent or out-of-scope paths, not syntax, permission or cycle errors.
	if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errOutsideRoot) {
		return path, f, err
	}
	base := filepath.Base(name)
	if !filepath.IsLocal(base) || base == "." {
		return path, nil, err
	}
	names := []string{base}
	if filepath.IsLocal(name) && name != base {
		names = []string{name, base}
	}
	for _, fallback := range a.paths.dirs {
		if a.ctx.Err() != nil {
			return path, nil, a.ctx.Err()
		}
		// With several entries, a directory may belong to a different root.
		if key, e := filepath.Rel(a.base, fallback); e != nil || !filepath.IsLocal(key) {
			continue
		}
		for _, rel := range names {
			candidate := filepath.Join(fallback, rel)
			if candidate == path {
				continue
			}
			file, e := a.loadSource(candidate)
			if !errors.Is(e, os.ErrNotExist) {
				return candidate, file, e
			}
		}
	}
	return path, nil, err
}

func (a *engine) loadSource(path string) (*parser.File, error) {
	key, err := filepath.Rel(a.base, path)
	if err != nil || !filepath.IsLocal(key) {
		return nil, errOutsideRoot
	}
	if a.active[path] {
		return nil, fmt.Errorf("source cycle")
	}
	if f := a.cache[key]; f != nil {
		return f, nil
	}
	fd, err := parser.OpenRegular(a.root, key)
	if err != nil {
		return nil, err
	}
	defer fd.Close()
	f, err := parser.Parse(a.ctx, path, fd)
	if err != nil {
		return nil, err
	}
	a.cache[key] = f
	return f, nil
}
