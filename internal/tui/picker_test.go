package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"shexpand/internal/analyzer"
	"shexpand/internal/parser"
	"shexpand/pkg/model"
)

func TestDirectoryPicker(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Mkdir("lib", 0700); err != nil {
		t.Fatal(err)
	}
	for path, src := range map[string]string{
		"a.sh":      "source lib/配置; echo $KEY",
		"broken.sh": "if true",
		"lib/配置":    "KEY=secret",
		"z.sh":      "echo $KEY",
	} {
		if err := os.WriteFile(path, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	b := browser{ctx: t.Context(), width: 96, height: 24, mode: "Scan", focus: 3, busy: true,
		opts: analyzer.Options{Root: dir, Level: 4},
		picker: filePicker{dir: dir, timeout: time.Second, open: func(ctx context.Context, opts analyzer.Options, path string) (*model.Report, error) {
			f, err := parser.LoadRoot(ctx, path, opts.Root, nil)
			if err != nil {
				return nil, err
			}
			return analyzer.Analyze(ctx, opts, f)
		}},
	}
	b.opts.Inputs.NoHost = true
	dispatch(&b, b.Init()())
	view := ansi.Strip(b.View().Content)
	if b.busy || len(b.picker.paths) != 4 || !strings.Contains(view, "sourced") || strings.Count(view, "\n") != 23 || strings.Contains(view, "secret") {
		t.Fatal(view)
	}
	press(&b, 'j', tea.KeyEnter)
	if b.mode != "Scan" || !strings.Contains(b.notice, "broken.sh") {
		t.Fatal(b.mode, b.notice)
	}
	press(&b, 'g', 'g', tea.KeyEnter, '+')
	if b.mode != "Variables" || b.opts.Level != 5 || b.r.Variables["KEY"].Value != "secret" {
		t.Fatal(b.mode, b.notice, b.opts)
	}
	press(&b, 'f', '/')
	dispatch(&b, tea.PasteMsg{Content: "配置x"})
	if len(b.picker.paths) != 0 {
		t.Fatal(b.picker.paths)
	}
	press(&b, tea.KeyBackspace, tea.KeyEnter, 'r')
	if b.r.Files[0].Path != filepath.Join(dir, "lib", "配置") || b.mode != "Variables" {
		t.Fatal(b.mode, b.notice)
	}
	press(&b, 'f')
	if b.picker.query != "配置" || len(b.picker.rows) != 1 {
		t.Fatal(b.picker)
	}
	press(&b, tea.KeyEsc, 'G', tea.KeyEnter, 'r')
	if b.r.Files[0].Path != filepath.Join(dir, "z.sh") || b.r.Variables["KEY"].IsSet || b.opts.Level != 5 {
		t.Fatal(b.r.Files[0], b.opts)
	}
	if err := os.Remove("z.sh"); err != nil {
		t.Fatal(err)
	}
	press(&b, 'f', 'r', tea.KeyEsc, 'f')
	if len(b.picker.paths) != 3 || b.pos[3] != 0 || b.mode != "Scan" {
		t.Fatal(b.picker.paths, b.pos, b.mode)
	}
}
