// Package output renders reports without re-evaluating expressions.
package output

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"shexpand/internal/parser"
	"shexpand/pkg/model"
)

type Options struct {
	Format                string
	History, Dependencies bool
}

func Position(l model.Location) string { return fmt.Sprintf("%s:%d:%d", l.File, l.Line, l.Column) }
func Summary(r model.Result) string {
	if r.Status == model.Resolved {
		return r.Value
	}
	why := r.Reason
	if r.Inner != "" {
		why += "; inner expression: " + r.Inner
	}
	tag := fmt.Sprintf("<%s: %s>", r.Status, why)
	if r.Status == model.Partial {
		return r.Value + " " + tag
	}
	return tag
}
func Variable(r *model.Report, v model.Variable, opts Options) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  [%s · %s]\n  Value: %s\n  Status: %s\n  Defined in: %s\n", v.Name, v.Type, v.Origin, Summary(v.Result), v.Status, Position(v.Location))
	if v.Status != model.Resolved && v.Original != "" {
		fmt.Fprintf(&b, "  Original: %s\n", v.Original)
	}
	if len(v.Possible) > 0 {
		fmt.Fprintf(&b, "  Possible values: %s\n", strings.Join(v.Possible, ", "))
	}
	if opts.Dependencies {
		fmt.Fprintf(&b, "  Depends on: %s\n", strings.Join(v.Dependencies, ", "))
	}
	for _, l := range v.References {
		fmt.Fprintf(&b, "  Referenced in: %s\n", Position(l))
	}
	if opts.History {
		for _, id := range v.History {
			x := r.Assignments[id]
			fmt.Fprintf(&b, "  History: %s  %s=%s\n", Position(x.Location), x.Name, Summary(x.Result))
		}
	}
	return b.String()
}
func Source(edge model.Source) string {
	return fmt.Sprintf("%s%s  [%s] %s  from %s", strings.Repeat("  ", edge.Depth), edge.Path, edge.Status, edge.Reason, Position(edge.Location))
}
func Diff(f *model.File) string {
	if f.Original == f.Expanded {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "--- %s\n+++ %s (expanded)\n", f.Path, f.Path)
	before, after := strings.Split(f.Original, "\n"), strings.Split(f.Expanded, "\n")
	for i := range max(len(before), len(after)) {
		if i < len(before) && i < len(after) && before[i] == after[i] {
			continue
		}
		fmt.Fprintf(&b, "@@ line %d @@\n", i+1)
		if i < len(before) {
			fmt.Fprintf(&b, "- %s\n", before[i])
		}
		if i < len(after) {
			fmt.Fprintf(&b, "+ %s\n", after[i])
		}
	}
	return b.String()
}
func Write(ctx context.Context, out, diag io.Writer, r *model.Report, cmd string, o Options) error {
	if o.Format == "json" {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(r)
	}
	var b strings.Builder
	switch cmd {
	case "vars":
		for _, name := range slices.Sorted(maps.Keys(r.Variables)) {
			b.WriteString(Variable(r, r.Variables[name], o))
		}
	case "sources":
		for _, edge := range r.Sources {
			fmt.Fprintln(&b, Source(edge))
		}
	default:
		for _, f := range r.Files {
			if o.Format == "diff" {
				b.WriteString(Diff(f))
				continue
			}
			if !f.Entry {
				continue
			}
			if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
				b.WriteByte('\n')
			}
			b.WriteString(f.Expanded)
		}
		if o.Format == "bash" {
			if !strings.HasSuffix(b.String(), "\n") {
				b.WriteByte('\n')
			}
			b.WriteString("# shexpand: statically expanded\n")
			for _, edge := range r.Sources {
				fmt.Fprintf(&b, "# source: %q [%s]\n", edge.Path, edge.Status)
			}
			for _, x := range r.Unresolved {
				fmt.Fprintf(&b, "# %q %s %q\n", Position(x.Location), x.Status, x.Reason)
			}
			if _, err := parser.Parse(ctx, "<output>", strings.NewReader(b.String())); err != nil {
				return fmt.Errorf("cannot emit valid Bash: %w", err)
			}
		}
		if o.Format == "terminal" || o.Format == "plain" || o.Format == "diff" {
			for _, x := range r.Unresolved {
				if _, err := fmt.Fprintf(diag, "%s  %s  %q\n", Position(x.Location), Summary(x), x.Original); err != nil {
					return err
				}
			}
		}
	}
	_, err := io.WriteString(out, b.String())
	return err
}
