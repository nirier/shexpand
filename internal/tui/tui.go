// Package tui provides an interactive, read-only report browser.
package tui

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	lip "charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"

	"shexpand/internal/output"
	"shexpand/pkg/model"
)

type refresh func(context.Context, int) (*model.Report, error)
type browser struct {
	ctx                         context.Context
	load                        refresh
	r                           *model.Report
	level, width, height, focus int
	pos                         [4]int
	mode, detail, query, notice string
	search, busy                bool
}
type loaded struct {
	level int
	r     *model.Report
	err   error
}

func Run(ctx context.Context, r *model.Report, level int, load refresh) error {
	if !term.IsTerminal(os.Stdout.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
		return fmt.Errorf("tui requires an interactive terminal")
	}
	m := browser{ctx: ctx, r: r, level: level, mode: "Variables", load: load}
	_, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithEnvironment([]string{"TERM=xterm-256color"})).Run()
	return err
}
func (b browser) Init() tea.Cmd { return nil }
func (b browser) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch x := msg.(type) {
	case tea.WindowSizeMsg:
		b.width, b.height = x.Width, x.Height
	case loaded:
		b.busy = false
		if x.err != nil {
			b.notice = x.err.Error()
		} else {
			b.r, b.level = x.r, x.level
			b.pos = [4]int{}
			b.notice = ""
			b.mode = "Variables"
		}
	case tea.KeyPressMsg:
		key := x.String()
		if key == "ctrl+c" {
			return b, tea.Quit
		}
		if b.search {
			switch key {
			case "esc":
				b.search = false
				b.query = ""
			case "enter":
				b.search = false
			case "backspace":
				if b.query != "" {
					s := []rune(b.query)
					b.query = string(s[:len(s)-1])
				}
			default:
				b.query += x.Text
			}
			b.pos[3] = 0
			return b, nil
		}
		switch key {
		case "q":
			return b, tea.Quit
		case "h", "left":
			b.focus = (b.focus + 3) % 4
		case "tab", "l", "right":
			b.focus = (b.focus + 1) % 4
		case "k", "up", "j", "down":
			delta := 1
			if key == "k" || key == "up" {
				delta = -1
			}
			i := b.focus
			b.pos[i] = max(0, min(len(b.rows(i))-1, b.pos[i]+delta))
			if i == 0 {
				b.pos[1], b.pos[2] = 0, 0
			}
			if i == 1 || i == 2 {
				b.pos[3-i] = b.pos[i]
			}
		case "v", "s", "u", "d", "/", "esc":
			b.focus = 3
			b.pos[3] = 0
			b.query = ""
			b.mode = map[string]string{"v": "Variables", "s": "Sources", "u": "Unresolved", "d": "Diff", "/": "Search", "esc": "Variables"}[key]
			b.search = key == "/"
		case "enter":
			switch b.focus {
			case 0:
				b.focus = 1
			case 1, 2:
				b.mode = "Line"
				b.detail = b.line()
				b.focus = 3
				b.pos[3] = 0
			case 3:
				if b.mode == "Variables" || b.mode == "Search" {
					rows := b.rows(3)
					if len(rows) > b.pos[3] {
						name, _, _ := strings.Cut(rows[b.pos[3]], " ")
						if v, ok := b.r.Variables[name]; ok {
							b.mode = "Definition"
							b.detail = output.Variable(b.r, v, output.Options{History: true, Dependencies: true})
							b.pos[3] = 0
						}
					}
				}
			}
		case "+", "-", "r":
			if b.busy {
				return b, nil
			}
			level := b.level
			if key == "+" {
				level = min(5, level+1)
			} else if key == "-" {
				level = max(0, level-1)
			}
			b.busy = true
			b.notice = "Analyzing…"
			return b, func() tea.Msg { r, err := b.load(b.ctx, level); return loaded{level, r, err} }
		}
	}
	return b, nil
}
func (b browser) line() string {
	var rows []string
	for _, x := range b.r.Results {
		if x.File == b.r.Files[b.pos[0]].Path && int(x.Line) == b.pos[1]+1 {
			rows = append(rows, fmt.Sprintf("%s → %s  [%s]", x.Original, output.Summary(x), x.Status))
		}
	}
	return strings.Join(rows, "\n")
}
func (b browser) rows(panel int) []string {
	f := b.r.Files[b.pos[0]]
	var rows []string
	switch panel {
	case 0:
		for _, file := range b.r.Files {
			prefix := ""
			if !file.Entry {
				prefix = strings.Repeat("  ", file.Depth) + "↳ "
			}
			rows = append(rows, prefix+filepath.Base(file.Path))
		}
	case 1:
		return strings.Split(f.Original, "\n")
	case 2:
		return strings.Split(f.Expanded, "\n")
	case 3:
		switch b.mode {
		case "Line", "Definition":
			return strings.Split(b.detail, "\n")
		case "Diff":
			return strings.Split(output.Diff(f), "\n")
		case "Sources":
			for _, s := range b.r.Sources {
				rows = append(rows, output.Source(s))
			}
		case "Unresolved":
			for _, x := range b.r.Unresolved {
				rows = append(rows, fmt.Sprintf("%s  %s  %s", output.Position(x.Location), x.Original, output.Summary(x)))
			}
		default:
			for _, k := range slices.Sorted(maps.Keys(b.r.Variables)) {
				rows = append(rows, k+" = "+output.Summary(b.r.Variables[k].Result))
			}
			if b.mode == "Search" {
				for _, x := range b.r.Results {
					rows = append(rows, fmt.Sprintf("%s  %s → %s", output.Position(x.Location), x.Original, output.Summary(x)))
				}
				rows = slices.DeleteFunc(rows, func(s string) bool { return !strings.Contains(strings.ToLower(s), strings.ToLower(b.query)) })
			}
		}
	}
	return rows
}
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

var accent = lip.NewStyle().Foreground(lip.Color("#51D5C0")).Bold(true)

func (b browser) panel(i, w, h int) string {
	rows := b.rows(i)
	pos := b.pos[i]
	label := []string{"Files", "Original", "Expanded", b.mode}[i]
	if b.mode == "Search" && i == 3 {
		label += " /" + clean(b.query)
	}
	head := fmt.Sprintf(" %s  %d/%d", label, min(pos+1, len(rows)), len(rows))
	style := lip.NewStyle().Border(lip.RoundedBorder()).BorderForeground(lip.Color("#485468")).Width(w).Height(h)
	if b.focus == i {
		style = style.BorderForeground(lip.Color("#51D5C0"))
	}
	body := []string{accent.Render(ansi.Truncate(head, w-2, "…"))}
	start := max(0, pos-h+4)
	for j := start; j < min(len(rows), start+h-3); j++ {
		text := clean(rows[j])
		if i == 1 || i == 2 {
			text = fmt.Sprintf("%4d  %s", j+1, text)
		}
		text = ansi.Truncate(text, w-2, "…")
		if j == pos {
			text = lip.NewStyle().Background(lip.Color("#234254")).Bold(true).Render(text)
		}
		body = append(body, text)
	}
	return style.Render(strings.Join(body, "\n"))
}
func (b browser) View() tea.View {
	w, h := b.width, b.height
	if w < 64 || h < 15 {
		return tea.NewView("shexpand · enlarge terminal to 64×15 · q quit")
	}
	header := fmt.Sprintf(" shexpand   L%d   %d unresolved   %s  %s", b.level, len(b.r.Unresolved), clean(b.notice), clean(b.r.Files[b.pos[0]].Path))
	left := max(15, w/5)
	middle := (w - left) / 2
	top := (h - 2) * 2 / 3
	main := lip.JoinHorizontal(lip.Top, b.panel(0, left, top), b.panel(1, middle, top), b.panel(2, w-left-middle, top))
	help := " q quit · Tab focus · j/k move · Enter inspect · +/- level · / find · d diff · v vars · s tree · u issues · r reload"
	view := tea.NewView(strings.Join([]string{accent.Render(ansi.Truncate(header, w, "…")), main, b.panel(3, w, h-2-top), ansi.Truncate(help, w, "…")}, "\n"))
	view.AltScreen = true
	return view
}
