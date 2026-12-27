// Package parser retains source bytes alongside the Bash AST.
package parser

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

const MaxSize = 1 << 20

type File struct {
	Name, Text string
	AST        *syntax.File
}

func (f *File) Raw(n syntax.Node) string {
	i, j := n.Pos().Offset(), n.End().Offset()
	if i > j || int(j) > len(f.Text) {
		return ""
	}
	return f.Text[i:j]
}

type reader struct {
	ctx context.Context
	r   io.Reader
}

func (r reader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func Read(ctx context.Context, name string, r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(reader{ctx, r}, MaxSize+1))
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	if len(data) > MaxSize {
		return "", fmt.Errorf("%s: file exceeds %d bytes", name, MaxSize)
	}
	return string(data), nil
}

func Load(ctx context.Context, name string, stdin io.Reader) (*File, error) {
	if name == "-" {
		return Parse(ctx, name, stdin)
	}
	info, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: expected regular file", name)
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(ctx, name, f)
}

func Parse(ctx context.Context, name string, r io.Reader) (*File, error) {
	src, err := Read(ctx, name, r)
	if err != nil {
		return nil, err
	}
	if strings.ContainsRune(src, 0) {
		return nil, fmt.Errorf("%s: NUL byte", name)
	}
	p := syntax.NewParser(syntax.Variant(syntax.LangBash), syntax.KeepComments(true))
	tree, err := p.Parse(reader{ctx, strings.NewReader(src)}, name)
	if err != nil {
		return nil, err
	}
	depth, count := 0, 0
	syntax.Walk(tree, func(n syntax.Node) bool {
		if n == nil {
			depth--
			return true
		}
		if err != nil {
			return false
		}
		count++
		depth++
		if depth > 128 || count > 100000 {
			err = fmt.Errorf("%s:%s: AST limit exceeded", name, n.Pos())
			return false
		}
		err = ctx.Err()
		return err == nil
	})
	if err != nil {
		return nil, err
	}
	return &File{name, src, tree}, nil
}

// LoadRoot confines explicitly rooted entry files before any bytes are read.
func LoadRoot(ctx context.Context, name, dir string, stdin io.Reader) (*File, error) {
	if dir == "" || name == "-" {
		return Load(ctx, name, stdin)
	}
	base, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	path, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(base, path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("%s: entry outside root", name)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Stat(rel)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: expected regular file", name)
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(ctx, name, f)
}
