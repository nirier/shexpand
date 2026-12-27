package analyzer

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func (a *engine) readDir(name string) ([]fs.DirEntry, error) {
	if a.ctx.Err() != nil {
		return nil, a.ctx.Err()
	}
	if !filepath.IsLocal(name) {
		return nil, fmt.Errorf("glob outside root")
	}
	root, err := os.OpenRoot(a.Root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(maxFields + 1)
	if len(entries) > maxFields {
		return nil, fmt.Errorf("glob directory limit exceeded")
	}
	slices.SortFunc(entries, func(x, y fs.DirEntry) int { return strings.Compare(x.Name(), y.Name()) })
	return entries, err
}
