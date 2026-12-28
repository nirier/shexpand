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
		// A pipe may block without producing any bytes. Leave ownership of
		// stdin with the caller and let the CLI return on cancellation.
		type parsed struct {
			file *File
			err  error
		}
		done := make(chan parsed, 1)
		go func() { f, err := Parse(ctx, name, stdin); done <- parsed{f, err} }()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case p := <-done:
			return p.file, p.err
		}
	}
	f, err := OpenRegular(nil, name)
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
	return parseText(ctx, name, src)
}

func parseText(ctx context.Context, name, src string) (*File, error) {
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
	f, err := OpenRegular(root, rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(ctx, name, f)
}

// OpenRegular checks the file type both before and after opening. On Unix,
// O_NONBLOCK avoids a hang if a FIFO races the initial type check.
func OpenRegular(root *os.Root, name string) (*os.File, error) {
	stat, open := os.Stat, os.OpenFile
	if root != nil {
		stat, open = root.Stat, root.OpenFile
	}
	info, err := stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: expected regular file", name)
	}
	fd, err := open(name, os.O_RDONLY|nonblock, 0)
	if err != nil {
		return nil, err
	}
	info, err = fd.Stat()
	if err != nil || !info.Mode().IsRegular() {
		fd.Close()
		return nil, fmt.Errorf("%s: expected open regular file", name)
	}
	return fd, nil
}
