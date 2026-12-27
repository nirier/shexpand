package analyzer

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// expand treats some directory errors as "no match". Retain security and
// resource failures separately so a blocked glob can never look resolved.
func (a *engine) readDir(name string) (entries []fs.DirEntry, err error) {
	defer func() {
		if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			a.globErr = err
		}
	}()
	if a.ctx.Err() != nil {
		return nil, a.ctx.Err()
	}
	if !filepath.IsLocal(name) {
		return nil, fmt.Errorf("glob outside root")
	}
	info, err := a.root.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, syscall.ENOTDIR
	}
	dir, err := a.root.Open(name)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err = dir.ReadDir(maxFields + 1)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	a.globEntries += len(entries)
	if len(entries) > maxFields || a.globEntries > 16384 {
		return nil, fmt.Errorf("glob directory limit exceeded")
	}
	slices.SortFunc(entries, func(x, y fs.DirEntry) int { return strings.Compare(x.Name(), y.Name()) })
	return entries, err
}
