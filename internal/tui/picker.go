package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"shexpand/internal/analyzer"
	"shexpand/pkg/model"
)

type openFile func(context.Context, analyzer.Options, string) (*model.Report, error)

type filePicker struct {
	dir, query  string
	timeout     time.Duration
	open        openFile
	files       []analyzer.ScanFile
	paths, rows []string
	cursor      int
	filtering   bool
}

type scanned struct {
	result *analyzer.ScanResult
	err    error
}

type opened struct {
	r    *model.Report
	load refresh
	err  error
}

func RunDirectory(ctx context.Context, opts analyzer.Options, dir string, timeout time.Duration, open openFile) error {
	return runBrowser(browser{
		ctx: ctx, opts: opts, mode: "Scan", focus: 3, busy: true, notice: "Scanning…",
		picker: filePicker{dir: dir, timeout: timeout, open: open},
	})
}

func (b browser) scanDirectory() tea.Msg {
	ctx, cancel := context.WithTimeout(b.ctx, b.picker.timeout)
	defer cancel()
	result, err := analyzer.Scan(ctx, b.opts, b.picker.dir)
	return scanned{result, err}
}

func (b *browser) filterFiles(query string) {
	p := &b.picker
	p.query, p.paths, p.rows = query, nil, nil
	b.pos[3], b.nav = 0, navigation{}
	query = strings.ToLower(query)
	for _, f := range p.files {
		name, err := filepath.Rel(p.dir, f.Path)
		if err != nil {
			name = f.Path
		}
		if !strings.Contains(strings.ToLower(name), query) {
			continue
		}
		kind := f.Kind
		if f.Sourced {
			kind += " · sourced"
		}
		p.paths = append(p.paths, f.Path)
		p.rows = append(p.rows, fmt.Sprintf("%-18s  %s", kind, name))
	}
}

func (b browser) updatePicker(msg tea.Msg) (tea.Model, tea.Cmd) {
	p := &b.picker
	switch x := msg.(type) {
	case tea.WindowSizeMsg:
		b.width, b.height = x.Width, x.Height
	case scanned:
		b.busy, b.notice = false, ""
		if x.err != nil {
			b.notice = x.err.Error()
			break
		}
		p.files = x.result.Files
		b.filterFiles(p.query)
		if len(x.result.Warnings) > 0 {
			b.notice = fmt.Sprintf("%d warning(s) · %s", len(x.result.Warnings), x.result.Warnings[0])
		}
	case opened:
		b.busy, b.notice = false, ""
		if x.err != nil {
			b.notice = x.err.Error()
			break
		}
		p.cursor = b.pos[3]
		b.r, b.load = x.r, x.load
		b.mode, b.focus, b.pos, b.nav = "Variables", 0, [4]int{}, navigation{}
	case tea.PasteMsg:
		if p.filtering && !b.busy {
			b.filterFiles(p.query + clean(x.Content))
		}
	case tea.KeyPressMsg:
		key := x.String()
		if key == "ctrl+c" || key == "q" && !p.filtering {
			return b, tea.Quit
		}
		if b.busy {
			return b, nil
		}
		if p.filtering && key == "enter" {
			p.filtering = false
		}
		if p.filtering {
			switch key {
			case "esc":
				p.filtering = false
				b.filterFiles("")
			case "up", "down":
				b.navigate(key)
			case "backspace":
				_, size := utf8.DecodeLastRuneInString(p.query)
				b.filterFiles(p.query[:len(p.query)-size])
			case "ctrl+u":
				b.filterFiles("")
			default:
				if x.Text != "" {
					b.filterFiles(p.query + x.Text)
				}
			}
			return b, nil
		}
		if b.navigate(key) {
			return b, nil
		}
		switch key {
		case "/":
			p.filtering = true
		case "esc":
			if p.query != "" {
				b.filterFiles("")
			} else if b.r != nil {
				p.cursor = b.pos[3]
				b.mode, b.focus, b.notice = "Variables", 0, ""
				b.pos[3], b.nav = 0, navigation{}
			}
		case "r":
			b.busy, b.notice = true, "Scanning…"
			return b, b.scanDirectory
		case "enter":
			if b.pos[3] >= len(p.paths) {
				return b, nil
			}
			path := p.paths[b.pos[3]]
			if path == "-" {
				path = "." + string(filepath.Separator) + path
			}
			open := p.open
			load := func(ctx context.Context, opts analyzer.Options) (*model.Report, error) {
				return open(ctx, opts, path)
			}
			b.busy, b.notice = true, "Analyzing…"
			return b, func() tea.Msg {
				r, err := load(b.ctx, b.opts)
				return opened{r, load, err}
			}
		}
	}
	return b, nil
}

func (b browser) pickerView() tea.View {
	p := b.picker
	header := " shexpand · " + clean(p.dir)
	if p.query != "" || p.filtering {
		header = " Filter /" + clean(p.query)
		if p.filtering {
			header += "▏"
		}
	}
	help := " j/k move · / filter · Enter analyze · r rescan · Esc back · q quit"
	if p.filtering {
		help = " ↑/↓ move · Enter analyze · Esc clear · Ctrl+u reset"
	} else if b.notice != "" {
		header += " · " + clean(b.notice)
	} else if len(p.rows) == 0 {
		help = " No matches · Esc clear · r rescan · q quit"
	}
	view := tea.NewView(strings.Join([]string{
		accent.Render(ansi.Truncate(header, b.width, "…")),
		b.panel(3, b.width, b.height-2),
		ansi.Truncate(help, b.width, "…"),
	}, "\n"))
	view.AltScreen = true
	return view
}
