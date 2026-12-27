package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"shexpand/internal/analyzer"
	"shexpand/pkg/model"
)

func TestBrowser(t *testing.T) {
	r := &model.Report{Files: []*model.File{{Path: "a", Entry: true, Original: "x=$A", Expanded: "x=ok"}, {Path: "b"}}, Variables: map[string]model.Variable{"A": {Name: "A"}}, Results: []model.Result{{Original: "$A", Value: "ok", Location: model.Location{File: "a", Line: 1}}}}
	b := browser{ctx: t.Context(), width: 110, height: 28, mode: "Variables", r: r, opts: analyzer.Options{Level: 4}, load: func(context.Context, analyzer.Options) (*model.Report, error) { return r, nil }}
	key := func(k rune) tea.Cmd {
		m, cmd := b.Update(tea.KeyPressMsg{Code: k})
		b = m.(browser)
		return cmd
	}
	text := ansi.Strip(b.View().Content)
	for _, s := range []string{"Files", "Original", "Expanded", "Variables", "x=ok"} {
		if !strings.Contains(text, s) {
			t.Fatal(text)
		}
	}
	if strings.Count(text, "\n") != 27 {
		t.Fatal(text)
	}
	key('j')
	if b.pos[0] != 1 {
		t.Fatal("file selection")
	}
	key('k')
	key(tea.KeyEnter)
	key(tea.KeyEnter)
	if !strings.Contains(b.detail, "$A") {
		t.Fatal(b.detail)
	}
	key('v')
	key(tea.KeyEnter)
	if b.mode != "Definition" {
		t.Fatal(b)
	}
	key('/')
	m, _ := b.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	b = m.(browser)
	if len(b.rows(3)) != 2 {
		t.Fatal(b.rows(3))
	}
	key(tea.KeyEnter)
	key('d')
	if b.mode != "Diff" {
		t.Fatal(b)
	}
	cmd := key('+')
	m, _ = b.Update(cmd())
	if m.(browser).opts.Level != 5 {
		t.Fatal("level")
	}
	if clean("\x1b]52;xyz\a") != " ]52;xyz " {
		t.Fatal("terminal escape")
	}
}
