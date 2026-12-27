package tui

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"shexpand/internal/analyzer"
	"shexpand/internal/parser"
	"shexpand/internal/sourcegroup"
	"shexpand/pkg/model"
)

func TestGroupBrowser(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(key, dir)
	}
	t.Chdir(t.TempDir())
	for name, body := range map[string]string{"app": ". remote; . extra; echo $A $B", "local": "A=ok", "extra": "B=ok"} {
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir("scripts", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename("extra", "scripts/extra"); err != nil {
		t.Fatal(err)
	}
	entry, err := parser.Load(t.Context(), "app", nil)
	if err != nil {
		t.Fatal(err)
	}
	start := func() browser {
		b := browser{ctx: t.Context(), mode: "Variables", width: 95, height: 22}
		b.opts.Level = 4
		b.opts.Inputs.NoHost = true
		b.load = func(ctx context.Context, opts analyzer.Options) (*model.Report, error) {
			return analyzer.Analyze(ctx, opts, entry)
		}
		press(&b, 'r')
		return b
	}
	b := start()
	press(&b, 'p')
	if !strings.Contains(b.View().Content, "No saved groups") {
		t.Fatal(b.View().Content)
	}
	press(&b, 'm')
	dispatch(&b, tea.PasteMsg{Content: "remote=local"})
	press(&b, tea.KeyEnter, 'w', 'a', tea.KeyEnter)
	if !slices.Equal(b.opts.SourceGroups, []string{"a"}) || len(b.opts.SourceMaps) != 0 {
		t.Fatal(b.opts, b.notice)
	}
	press(&b, 'p', 'x', 'i', 's', tea.KeyTab, tea.KeyEnter, 'w', 'b', tea.KeyEnter)
	if !slices.Equal(b.opts.SourceGroups, []string{"b"}) || len(b.opts.SourceDirs) != 0 {
		t.Fatal(b.opts, b.notice)
	}
	b = start()
	if b.r.Variables["A"].IsSet || b.r.Variables["B"].IsSet {
		t.Fatal("groups activated without selection")
	}
	press(&b, 'p', ' ')
	if b.mode != "Group" || !strings.Contains(b.detail, "--source-map remote=") {
		t.Fatal(b.mode, b.detail)
	}
	press(&b, 'p', tea.KeyEnter, 'p', 'j', 'a', 'r')
	if !slices.Equal(b.opts.SourceGroups, []string{"a", "b"}) || !strings.Contains(b.r.Files[0].Expanded, "echo ok ok") {
		t.Fatal(b.notice, b.r.Sources)
	}
	press(&b, 'w', tea.KeyTab, tea.KeyEnter)
	if b.editor.text != "a" || !b.editor.replace {
		t.Fatal(b.editor, b.notice)
	}
	press(&b, tea.KeyEsc)
	a, err := sourcegroup.Resolve(t.Context(), []string{"a"}, sourcegroup.Rules{})
	if err != nil || len(a.Dirs) != 0 {
		t.Fatal(err, a)
	}
	press(&b, 'w', 'a', tea.KeyEnter, tea.KeyEnter)
	a, err = sourcegroup.Resolve(t.Context(), []string{"a"}, sourcegroup.Rules{})
	if err != nil || len(a.Dirs) != 1 || b.editor.kind != "" {
		t.Fatal(err, a, b.notice)
	}
	press(&b, 'p', 'j')
	old := b.r
	if err := sourcegroup.Delete("b"); err != nil {
		t.Fatal(err)
	}
	press(&b, tea.KeyEnter)
	if b.r != old || b.notice == "" || !slices.Equal(b.opts.SourceGroups, []string{"a"}) {
		t.Fatal("failed switch changed state", b.notice)
	}
}
