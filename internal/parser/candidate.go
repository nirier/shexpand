package parser

import (
	"bufio"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"mvdan.cc/sh/v3/fileutil"
	"mvdan.cc/sh/v3/syntax"
)

// Candidate identifies scripts and plausible source fragments without treating
// every text file that happens to parse as a sequence of commands as shell.
func Candidate(ctx context.Context, root *os.Root, rel, path string, entry fs.DirEntry) (kind string, file *File, err error) {
	info, err := entry.Info()
	if err != nil {
		return "", nil, err
	}
	name := strings.ToLower(entry.Name())
	switch name {
	case ".bashrc", ".bash_profile", ".bash_login", ".bash_logout", ".bash_aliases", ".profile", ".env", ".envrc":
		kind = "fragment"
	default:
		switch filepath.Ext(name) {
		case ".sh", ".bash":
			kind = "script"
		case ".env", ".bashrc", ".shlib":
			kind = "fragment"
		}
	}
	if info.Size() > MaxSize {
		if kind != "" {
			return kind, nil, fmt.Errorf("%s: file exceeds %d bytes", path, MaxSize)
		}
		return "", nil, nil
	}
	fd, err := OpenRegular(root, rel)
	if err != nil {
		return "", nil, err
	}
	defer fd.Close()
	input := bufio.NewReader(fd)
	prefix, _ := input.Peek(2)
	if string(prefix) != "#!" && kind == "" {
		// Examples in documentation and assignments in other languages
		// can be valid Bash. An explicit source can still load these files.
		switch filepath.Ext(name) {
		case ".md", ".rst", ".go", ".py", ".rb", ".pl", ".js", ".ts", ".rs", ".c", ".h",
			".java", ".json", ".yaml", ".yml", ".toml", ".ini", ".xml", ".html":
			return "", nil, nil
		}
	}
	src, err := Read(ctx, path, input)
	if err != nil {
		return "", nil, err
	}
	if strings.ContainsRune(src, 0) {
		return "", nil, nil
	}
	if strings.HasPrefix(src, "#!") {
		line, _, _ := strings.Cut(src, "\n")
		switch interpreter(line) {
		case "bash", "sh", "dash":
			kind = "script"
		default:
			return "", nil, nil
		}
	}
	f, err := parseText(ctx, path, src)
	if err != nil {
		if kind == "" && ctx.Err() == nil {
			return "", nil, nil // unrelated file or unsupported syntax
		}
		return kind, nil, err
	}
	if kind == "" && shellSyntax(f.AST) {
		kind = "fragment"
	}
	if kind == "" {
		return "", nil, nil
	}
	return kind, f, nil
}

func interpreter(line string) string {
	if sh := fileutil.Shebang([]byte(line)); sh != "" {
		return sh
	}
	// Also accept direct interpreter paths such as /usr/local/bin/bash.
	for field := range strings.FieldsSeq(line[2:]) {
		if path.IsAbs(field) {
			return path.Base(field)
		}
		break
	}
	return ""
}

func shellSyntax(tree *syntax.File) bool {
	for n := range syntax.Preorder(tree) {
		switch x := n.(type) {
		case *syntax.FuncDecl, *syntax.DeclClause, *syntax.TestClause,
			*syntax.IfClause, *syntax.CaseClause, *syntax.ForClause, *syntax.WhileClause:
			return true
		case *syntax.CallExpr:
			if len(x.Assigns) > 0 && len(x.Args) == 0 {
				return true
			}
			if len(x.Args) > 1 {
				switch x.Args[0].Lit() {
				case "source", ".", "alias", "unset", "shopt", "echo", "printf", "set", "umask":
					return true
				}
			}
		}
	}
	return false
}
