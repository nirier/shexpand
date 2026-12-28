package tui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"shexpand/internal/analyzer"
	"shexpand/internal/parser"
	"shexpand/pkg/model"
)

func dispatch(b *browser, msg tea.Msg) tea.Cmd {
	m, cmd := b.Update(msg)
	*b = m.(browser)
	return cmd
}

func press(b *browser, keys ...rune) {
	for _, key := range keys {
		msg := tea.KeyPressMsg{Code: key}
		if key >= ' ' && key < 127 {
			msg.Text = string(key)
		}
		if cmd := dispatch(b, msg); cmd != nil {
			dispatch(b, cmd())
		}
	}
}

func TestSourcePromptRefresh(t *testing.T) {
	t.Chdir(t.TempDir())
	for name, text := range map[string]string{
		"app":            ". /remote/sdk/env.sh; source other.sh; echo $A $B",
		"cfg dir/env.sh": "A=one", "lib/other.sh": "B=two",
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	f, err := parser.Load(t.Context(), "app", nil)
	if err != nil {
		t.Fatal(err)
	}
	b := browser{ctx: t.Context(), width: 80, height: 20, mode: "Variables"}
	b.opts.Level, b.opts.Inputs.NoHost = 4, true
	b.opts.SourceDirs = []string{"empty"}
	b.load = func(ctx context.Context, opts analyzer.Options) (*model.Report, error) {
		return analyzer.Analyze(ctx, opts, f)
	}
	b.r, err = b.load(b.ctx, b.opts)
	if err != nil {
		t.Fatal(err)
	}
	press(&b, 's', 'm', '/', 'r', tea.KeyTab)
	if !strings.Contains(ansi.Strip(b.View().Content), "--source-map /remote/sdk") {
		t.Fatal(b.editor)
	}
	press(&b, tea.KeyTab)
	if b.editor.text != "/remote/sdk/env.sh" {
		t.Fatal(b.editor)
	}
	press(&b, tea.KeyTab, '=', 'c', tea.KeyTab, tea.KeyEnter)
	if b.mode != "Sources" || b.r.Sources[0].Status != model.Resolved || b.r.Sources[1].Status != model.Error {
		t.Fatal(b.notice, b.r.Sources)
	}
	press(&b, 'i', 'l', tea.KeyTab, tea.KeyEnter, 'r', '+')
	if b.opts.Level != 5 || !strings.Contains(b.r.Files[0].Expanded, "echo one two") || len(b.opts.SourceMaps) != 1 || len(b.opts.SourceDirs) != 2 {
		t.Fatal(b.notice, b.r.Sources, b.opts)
	}
	press(&b, '?', 'G')
	if text := ansi.Strip(b.View().Content); !strings.Contains(text, "--source-dir lib") || !strings.Contains(text, "--source-map /remote/sdk=cfg dir") {
		t.Fatal(text)
	}
}

func TestSourcePromptIsolation(t *testing.T) {
	t.Chdir(t.TempDir())
	b := navigationBrowser()
	b.opts.Root = "."
	b.opts.Level = 4
	old := b.r
	press(&b, 'i', 'j', 'G', 'g', 'g')
	if b.pos != [4]int{} || b.editor.text != "jGgg" {
		t.Fatal(b.editor, b.pos)
	}
	dispatch(&b, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if b.editor.text != "" {
		t.Fatal(b.editor)
	}
	late := dispatch(&b, tea.KeyPressMsg{Code: tea.KeyTab})
	press(&b, tea.KeyEsc, 'm')
	dispatch(&b, late())
	dispatch(&b, tea.PasteMsg{Content: "/remote=../outside"})
	press(&b, tea.KeyEnter)
	if !strings.Contains(b.notice, "outside root") || b.editor.text != "/remote=../outside" || b.r != old || len(b.opts.SourceMaps) != 0 {
		t.Fatal(b.notice, b.editor)
	}
	press(&b, tea.KeyEsc, 'm', 'a', tea.KeyEnter)
	if !strings.Contains(b.notice, "FROM=TO") {
		t.Fatal(b.notice)
	}
	press(&b, tea.KeyEsc)
	if b.editor.kind != "" || b.busy || b.notice != "" {
		t.Fatal(b.editor)
	}
}

func TestSourcePromptOutsideRoot(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, dir := range []string{"app", "shared"} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile("shared/env.sh", []byte("X=ok"), 0600); err != nil {
		t.Fatal(err)
	}
	b := navigationBrowser()
	b.opts.Root = "app"
	b.opts.AllowSourceOutsideRoot = true
	b.editor = sourceEditor{kind: "source-dir", text: "sh"}
	press(&b, tea.KeyTab)
	if filepath.ToSlash(b.editor.text) != "shared/" || b.validateSource() != nil {
		t.Fatal(b.editor, b.notice)
	}
	b.editor = sourceEditor{kind: "source-map", text: "remote=shared/e"}
	press(&b, tea.KeyTab)
	if b.editor.text != "remote=shared/env.sh" || b.validateSource() != nil {
		t.Fatal(b.editor, b.notice)
	}
	b.editor = sourceEditor{kind: "source-dir", text: "shared/env.sh"}
	if err := b.validateSource(); err == nil {
		t.Fatal("accepted a regular file as a search directory")
	}
}

func TestLocalMatches(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("project/config", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("project/common.sh", nil, 0600); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink("..", "project/link")
	for _, tc := range []struct {
		input string
		dirs  bool
		want  []string
	}{
		{"pr", true, []string{"project/"}},
		{"project/c", true, []string{"project/config/"}},
		{"project/comm", false, []string{"project/common.sh"}},
		{"project/link/", false, nil},
		{"../outside/", true, nil},
	} {
		got := localMatches("project", tc.input, tc.dirs)
		for i := range got {
			got[i] = filepath.ToSlash(got[i])
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q: %v", tc.input, got)
		}
	}
}
