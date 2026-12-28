package tui

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"shexpand/pkg/model"
)

type sourceEditor struct {
	kind, text string
	matches    []string
	index      int
	pending    *string
	replace    bool
}

type completions struct {
	request *string
	matches []string
	notice  string
}

func (e sourceEditor) prompt(width int) string {
	label := " --" + e.kind + " "
	if e.kind == "save-group" {
		label = " Save group "
	}
	if e.text == "" {
		if e.kind == "save-group" {
			return label + "▏ NAME"
		}
		if e.kind == "source-map" {
			return label + "▏ FROM=TO"
		}
		return label + "▏ DIR"
	}
	text := clean(e.text)
	if skip := ansi.StringWidth(text) + len(label) + 2 - width; skip > 0 {
		text = ansi.TruncateLeft(text, skip, "…")
	}
	return label + text + "▏"
}

func (e *sourceEditor) insert(text string) {
	e.replace = false
	e.text += text
	e.matches, e.pending, e.index = nil, nil, 0
}

func (e *sourceEditor) next() {
	if len(e.matches) == 0 {
		return
	}
	e.text = e.matches[e.index]
	if len(e.matches) == 1 {
		e.matches = nil
	} else {
		e.index = (e.index + 1) % len(e.matches)
	}
}

func (b browser) editSource(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if b.busy {
		return b, nil
	}
	e := &b.editor
	b.notice = ""
	switch key.String() {
	case "esc":
		b.editor = sourceEditor{}
	case "backspace":
		_, n := utf8.DecodeLastRuneInString(e.text)
		*e = sourceEditor{kind: e.kind, text: e.text[:len(e.text)-n]}
	case "ctrl+u":
		*e = sourceEditor{kind: e.kind}
	case "right":
		e.insert("")
	case "tab":
		e.replace = false
		if len(e.matches) > 0 {
			e.next()
		} else if e.pending == nil {
			e.pending = new(e.text)
			return b, b.completeSource
		}
	case "enter":
		e.pending = nil
		if e.kind == "save-group" {
			return b.saveGroup()
		}
		opts := b.opts
		if e.kind == "source-map" {
			opts.SourceMaps = append(slices.Clip(opts.SourceMaps), e.text)
		} else {
			opts.SourceDirs = append(slices.Clip(opts.SourceDirs), e.text)
		}
		return b.reload(opts)
	default:
		if key.Text != "" {
			e.insert(key.Text)
		}
	}
	return b, nil
}

// A completion request belongs to a particular edit. Ignore late results after
// typing, cancelling or opening a new prompt, even with the same text.
func (b browser) completeSource() tea.Msg {
	e := b.editor
	result := completions{request: e.pending}
	if e.kind == "save-group" {
		return completeGroups(e.text, result)
	}
	input, prefix := e.text, ""
	if e.kind == "source-map" {
		from, to, ok := strings.Cut(input, "=")
		if !ok {
			result.matches = b.sourcePrefixes(from)
			if len(result.matches) == 0 {
				result.notice = "No matching source · type FROM=TO"
			}
			return result
		}
		prefix, input = from+"=", to
	}
	roots := b.sourceRoots()
	if b.opts.AllowSourceOutsideRoot {
		dir, _ := filepath.Split(input)
		roots = []string{dir}
	}
	for _, base := range roots {
		for _, path := range localMatches(base, input, e.kind == "source-dir") {
			result.matches = append(result.matches, prefix+path)
		}
	}
	slices.Sort(result.matches)
	result.matches = slices.Compact(result.matches)
	if len(result.matches) == 0 {
		result.notice = "No matching path"
		if !b.opts.AllowSourceOutsideRoot {
			result.notice += " inside root"
		}
	}
	return result
}

func (b browser) sourcePrefixes(input string) []string {
	var matches []string
	seen := map[string]bool{}
	add := func(edge model.Source) {
		path := cmp.Or(edge.Operand, edge.Path)
		if path == "" || strings.Contains(path, "=") || clean(path) != path {
			return
		}
		for _, s := range []string{filepath.Dir(path), path} {
			if s != "." && !seen[s] && strings.HasPrefix(s, input) {
				seen[s] = true
				matches = append(matches, s)
			}
		}
	}
	if b.mode == "Sources" && b.pos[3] < len(b.r.Sources) {
		add(b.r.Sources[b.pos[3]])
	}
	for _, edge := range b.r.Sources {
		if edge.Status == model.Error {
			add(edge)
		}
	}
	for _, edge := range b.r.Sources {
		if edge.Status == model.Resolved || edge.Operand != "" {
			add(edge)
		}
	}
	return matches
}

func (b browser) sourceRoots() []string {
	if b.opts.Root != "" {
		return []string{b.opts.Root}
	}
	var roots []string
	for _, f := range b.r.Files {
		if dir := filepath.Dir(f.Path); f.Entry && !slices.Contains(roots, dir) {
			roots = append(roots, dir)
		}
	}
	return roots
}

func localMatches(base, input string, dirsOnly bool) []string {
	base, err := filepath.Abs(base)
	if err != nil {
		return nil
	}
	dir, partial := filepath.Split(input)
	parent, err := filepath.Abs(dir)
	if err != nil {
		return nil
	}
	key, err := filepath.Rel(base, parent)
	if err != nil || !filepath.IsLocal(key) {
		// The working directory may be above the entry. Offer the known
		// root directly, without listing any of its ancestors.
		if rel, err := filepath.Rel(parent, base); err == nil && filepath.IsLocal(rel) && strings.HasPrefix(rel, partial) {
			return []string{dir + rel + string(filepath.Separator)}
		}
		if input == "" {
			return []string{base + string(filepath.Separator)}
		}
		return nil
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil
	}
	defer root.Close()
	info, err := root.Stat(key)
	if err != nil || !info.IsDir() {
		return nil
	}
	fd, err := root.Open(key)
	if err != nil {
		return nil
	}
	defer fd.Close()
	entries, _ := fd.ReadDir(1024)
	var matches []string
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, partial) || clean(name) != name {
			continue
		}
		if entry.IsDir() {
			name += string(filepath.Separator)
		} else if dirsOnly || !entry.Type().IsRegular() {
			continue
		}
		matches = append(matches, dir+name)
	}
	return matches
}

func (b browser) validateSource() error {
	e := b.editor
	dest := e.text
	if e.kind == "source-map" {
		from, to, _ := strings.Cut(e.text, "=")
		if from == "" || to == "" {
			return fmt.Errorf("expected FROM=TO")
		}
		dest = to
	} else if dest == "" {
		return fmt.Errorf("enter a directory")
	}
	path, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	info, err := b.statSourceTarget(path)
	if err != nil {
		return err
	}
	if info.IsDir() || e.kind == "source-map" && info.Mode().IsRegular() {
		return nil
	}
	return fmt.Errorf("invalid --%s target type", e.kind)
}

func (b browser) statSourceTarget(path string) (os.FileInfo, error) {
	if b.opts.AllowSourceOutsideRoot {
		return os.Stat(path)
	}
	for _, base := range b.sourceRoots() {
		base, err := filepath.Abs(base)
		if err != nil {
			return nil, err
		}
		key, err := filepath.Rel(base, path)
		if err != nil || !filepath.IsLocal(key) {
			continue
		}
		root, err := os.OpenRoot(base)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		return root.Stat(key)
	}
	return nil, fmt.Errorf("destination outside root · restart with --root DIR or --allow-source-outside-root")
}
