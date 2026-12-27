// Package sourcegroup stores explicitly selected sets of source path rules.
package sourcegroup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"shexpand/internal/parser"
)

type Rules struct {
	Maps []string `json:"source_maps,omitempty"`
	Dirs []string `json:"source_dirs,omitempty"`
}

var validName = regexp.MustCompile(`^[\pL\pN_][\pL\pN_ .-]*$`)

func directory() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "shexpand", "source-groups"), nil
}

func filename(name string) (string, error) {
	if !validName.MatchString(name) || strings.TrimSpace(name) != name || !filepath.IsLocal(name+".json") {
		return "", fmt.Errorf("invalid source group name %q", name)
	}
	dir, err := directory()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name+".json"), nil
}

func List() ([]string, error) {
	dir, err := directory()
	if err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, file := range files {
		name, ok := strings.CutSuffix(file.Name(), ".json")
		if ok && file.Type().IsRegular() && validName.MatchString(name) && strings.TrimSpace(name) == name {
			names = append(names, name)
		}
	}
	return names, nil
}

// Normalize binds local destinations to the caller's working directory before
// saving. The left-hand sides still refer to paths in the analyzed scripts.
func (r Rules) Normalize() (Rules, error) {
	var out Rules
	indices := map[string]int{}
	for _, rule := range r.Maps {
		from, to, _ := strings.Cut(rule, "=")
		if from == "" || to == "" {
			return Rules{}, fmt.Errorf("invalid --source-map %q: expected FROM=TO", rule)
		}
		dest, err := filepath.Abs(to)
		if err != nil {
			return Rules{}, err
		}
		from = filepath.Clean(from)
		if old, ok := indices[from]; ok {
			out.Maps[old] = ""
		}
		indices[from] = len(out.Maps)
		out.Maps = append(out.Maps, from+"="+dest)
	}
	out.Maps = slices.DeleteFunc(out.Maps, func(s string) bool { return s == "" })
	seen := map[string]bool{}
	for _, dir := range r.Dirs {
		if dir == "" {
			return Rules{}, fmt.Errorf("--source-dir requires a directory")
		}
		path, err := filepath.Abs(dir)
		if err != nil {
			return Rules{}, err
		}
		if !seen[path] {
			out.Dirs = append(out.Dirs, path)
			seen[path] = true
		}
	}
	return out, nil
}

func read(ctx context.Context, name string) (Rules, error) {
	path, err := filename(name)
	if err != nil {
		return Rules{}, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return Rules{}, err
	}
	if !info.Mode().IsRegular() {
		return Rules{}, fmt.Errorf("%s: expected a regular file", path)
	}
	fd, err := parser.OpenRegular(nil, path)
	if err != nil {
		return Rules{}, err
	}
	defer fd.Close()
	data, err := parser.Read(ctx, path, fd)
	if err != nil {
		return Rules{}, err
	}
	var rules Rules
	if err := json.Unmarshal([]byte(data), &rules); err != nil {
		return Rules{}, err
	}
	if len(rules.Maps)+len(rules.Dirs) == 0 {
		return Rules{}, fmt.Errorf("empty source group")
	}
	return rules, nil
}

// Resolve keeps group order. Explicit mappings win ties and explicit search
// directories precede the saved ones.
func Resolve(ctx context.Context, names []string, explicit Rules) (Rules, error) {
	merged := Rules{Dirs: slices.Clone(explicit.Dirs)}
	for _, name := range names {
		rules, err := read(ctx, name)
		if err != nil {
			return Rules{}, fmt.Errorf("source group %q: %w", name, err)
		}
		merged.Maps = append(merged.Maps, rules.Maps...)
		merged.Dirs = append(merged.Dirs, rules.Dirs...)
	}
	merged.Maps = append(merged.Maps, explicit.Maps...)
	return merged.Normalize()
}

func Save(name string, rules Rules, replace bool) error {
	path, err := filename(name)
	if err != nil {
		return err
	}
	rules, err = rules.Normalize()
	if err != nil {
		return err
	}
	if len(rules.Maps)+len(rules.Dirs) == 0 {
		return fmt.Errorf("add a source map or directory before saving")
	}
	data, err := json.MarshalIndent(rules, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if len(data) > parser.MaxSize {
		return fmt.Errorf("source group exceeds %d bytes", parser.MaxSize)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".group-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	// Publish only complete files. Link fails atomically if the name exists.
	if !replace {
		return os.Link(f.Name(), path)
	}
	return os.Rename(f.Name(), path)
}

func Delete(name string) error {
	path, err := filename(name)
	if err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s: expected a regular file", path)
	}
	return os.Remove(path)
}
