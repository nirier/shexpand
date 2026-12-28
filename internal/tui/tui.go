// Package tui provides an interactive report browser.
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

	"shexpand/internal/analyzer"
	"shexpand/internal/output"
	"shexpand/pkg/model"
)

type refresh func(context.Context, analyzer.Options) (*model.Report, error)
type browser struct {
	ctx                         context.Context
	load                        refresh
	r                           *model.Report
	opts                        analyzer.Options
	editor                      sourceEditor
	picker                      filePicker
	groups                      []string
	nav                         navigation
	width, height, focus        int
	pos                         [4]int
	mode, detail, query, notice string
	search, busy                bool
}
type loaded struct {
	opts analyzer.Options
	r    *model.Report
	err  error
}

func Run(ctx context.Context, r *model.Report, opts analyzer.Options, load refresh) error {
	return runBrowser(browser{ctx: ctx, r: r, opts: opts, mode: "Variables", load: load})
}

func runBrowser(m browser) error {
	if !term.IsTerminal(os.Stdout.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
		return fmt.Errorf("tui requires an interactive terminal")
	}
	_, err := tea.NewProgram(m, tea.WithContext(m.ctx), tea.WithEnvironment([]string{"TERM=xterm-256color"})).Run()
	return err
}
func (b browser) Init() tea.Cmd {
	if b.mode == "Scan" {
		return b.scanDirectory
	}
	return nil
}
func (b browser) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if b.mode == "Scan" {
		return b.updatePicker(msg)
	}
	switch x := msg.(type) {
	case tea.WindowSizeMsg:
		b.width, b.height = x.Width, x.Height
	case groupsListed:
		b.busy = false
		if x.err != nil {
			b.notice = x.err.Error()
			break
		}
		b.notice, b.mode, b.groups = "", "Groups", x.names
		b.focus, b.pos[3], b.nav.start[3] = 3, 0, 0
		b.search = false
		b.nav = navigation{start: b.nav.start}
	case groupDetails:
		b.busy = false
		if x.err != nil {
			b.notice = x.err.Error()
			break
		}
		b.focus, b.pos[3], b.nav.start[3] = 3, 0, 0
		b.notice, b.mode, b.search = "", "Group", false
		b.detail = x.name + "\n" + strings.Join(ruleRows(x.rules.Maps, x.rules.Dirs), "\n")
	case groupSaved:
		b.saved(x)
	case loaded:
		b.busy = false
		if x.err != nil {
			b.notice = x.err.Error()
		} else {
			changedGroups := !slices.Equal(b.opts.SourceGroups, x.opts.SourceGroups)
			b.r, b.opts = x.r, x.opts
			b.pos = [4]int{}
			b.nav = navigation{}
			b.notice = ""
			if b.editor.kind != "" || changedGroups || b.mode == "Groups" {
				b.editor = sourceEditor{}
				b.focus, b.mode = 3, "Sources"
				if !b.opts.On("resolve-source") {
					b.notice = "Source resolution disabled"
				}
			} else if b.mode != "Sources" {
				b.mode = "Variables"
			}
		}
	case completions:
		if b.editor.pending == x.request {
			b.editor.pending = nil
			b.editor.matches = x.matches
			b.notice = x.notice
			b.editor.next()
		}
	case tea.PasteMsg:
		if b.editor.kind != "" && !b.busy {
			b.editor.insert(clean(x.Content))
			b.notice = ""
		}
	case tea.KeyPressMsg:
		key := x.String()
		if key == "ctrl+c" {
			return b, tea.Quit
		}
		if b.editor.kind != "" {
			return b.editSource(x)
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
			b.nav.start[3] = 0
			return b, nil
		}
		if b.navigate(key) {
			return b, nil
		}
		if b.focus == 3 && b.mode == "Groups" && (key == "enter" || key == "a" || key == "x" || key == "space") {
			return b.selectGroup(key)
		}
		switch key {
		case "f":
			if !b.busy && b.picker.dir != "" {
				b.mode, b.focus, b.notice = "Scan", 3, ""
				b.pos[3], b.nav = b.picker.cursor, navigation{}
			}
		case "p":
			if !b.busy {
				b.busy = true
				b.notice = "Reading groups…"
				return b, listGroups
			}
		case "m", "i", "w":
			if !b.busy {
				b.editor.kind = map[string]string{"m": "source-map", "i": "source-dir", "w": "save-group"}[key]
				b.notice = ""
			}
		case "q":
			return b, tea.Quit
		case "h", "left":
			b.focus = (b.focus + 3) % 4
		case "tab", "l", "right":
			b.focus = (b.focus + 1) % 4
		case "v", "s", "u", "d", "/", "?", "esc":
			b.focus = 3
			b.pos[3] = 0
			b.nav.start[3] = 0
			b.query = ""
			b.mode = map[string]string{"v": "Variables", "s": "Sources", "u": "Unresolved", "d": "Diff", "/": "Search", "?": "Help", "esc": "Variables"}[key]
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
				b.nav.start[3] = 0
			case 3:
				if b.mode == "Variables" || b.mode == "Search" {
					rows := b.rows(3)
					if len(rows) > b.pos[3] {
						name, _, _ := strings.Cut(rows[b.pos[3]], " ")
						if v, ok := b.r.Variables[name]; ok {
							b.mode = "Definition"
							b.detail = output.Variable(b.r, v, output.Options{History: true, Dependencies: true})
							b.pos[3] = 0
							b.nav.start[3] = 0
						}
					}
				}
			}
		case "+", "-", "r":
			if b.busy {
				return b, nil
			}
			opts := b.opts
			if key == "+" {
				opts.Level = min(5, opts.Level+1)
			} else if key == "-" {
				opts.Level = max(0, opts.Level-1)
			}
			return b.reload(opts)
		}
	}
	return b, nil
}

func (b browser) reload(opts analyzer.Options) (tea.Model, tea.Cmd) {
	b.busy = true
	b.notice = "Analyzing…"
	return b, func() tea.Msg {
		if b.editor.kind != "" {
			if err := b.validateSource(); err != nil {
				return loaded{err: err}
			}
		}
		r, err := b.load(b.ctx, opts)
		return loaded{opts, r, err}
	}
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
	if panel == 3 && b.mode == "Scan" {
		return b.picker.rows
	}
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
		case "Groups":
			return b.groupRows()
		case "Help":
			rows = []string{
				"Tab h/l  focus panel    j/k  move    gg/G  first/last",
				"10j  move 10 lines    42G or 42gg  go to line 42",
				"Ctrl+d/u  half page    Ctrl+f/b or PgDn/PgUp  page",
				"H/M/L  top/middle/bottom    zt/zz/zb  align cursor",
				"Enter  inspect    /  search    +/-  level    r  reload",
				"v  variables    s  sources    u  issues    d  diff",
				"m  map FROM=TO    i  add source directory",
				"w  save paths as group    p  select saved groups",
				"Tab  complete/cycle    Right  accept    Enter  apply",
				"Esc  cancel/back    Ctrl+u  clear input    q  quit",
			}
			if b.picker.dir != "" {
				rows = append(rows, "f  return to directory scan")
			}
			if b.opts.AllowSourceOutsideRoot {
				rows = append(rows, "--allow-source-outside-root")
			}
			for _, name := range b.opts.SourceGroups {
				rows = append(rows, "--source-group "+name)
			}
			rows = append(rows, ruleRows(b.opts.SourceMaps, b.opts.SourceDirs)...)
		case "Group", "Line", "Definition":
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
	start := b.windowStart(i, len(rows), h-3)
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
	if b.mode == "Scan" {
		return b.pickerView()
	}
	groupLabel := ""
	if len(b.opts.SourceGroups) != 0 {
		groupLabel = "[" + clean(strings.Join(b.opts.SourceGroups, ", ")) + "]  "
	}
	header := fmt.Sprintf(" shexpand   L%d   %d unresolved   %s  %s%s", b.opts.Level, len(b.r.Unresolved), clean(b.notice), groupLabel, clean(b.r.Files[b.pos[0]].Path))
	left := max(15, w/5)
	middle := (w - left) / 2
	top := b.topHeight()
	main := lip.JoinHorizontal(lip.Top, b.panel(0, left, top), b.panel(1, middle, top), b.panel(2, w-left-middle, top))
	help := " ? help · q quit · s tree · m map · i dir · w save · p groups · Tab focus · j/k gg/G · ^d/^u scroll · Enter inspect · / find · r reload"
	if b.picker.dir != "" {
		help = " f files ·" + help
	}
	if b.focus == 3 && b.mode == "Groups" {
		help = " Enter switch · a add · x unload all · Space view · Esc back"
	} else if b.mode == "Group" {
		help = " p groups · j/k move · Esc back"
	}
	if b.editor.kind != "" {
		header = b.editor.prompt(w)
		help = " Tab cycle · → accept · Enter apply · Esc cancel · ^u clear"
		if b.editor.kind == "save-group" {
			help = " Tab names · Enter save · Esc cancel · ^u clear"
		}
		if b.notice != "" {
			help = " " + clean(b.notice)
		}
	}
	view := tea.NewView(strings.Join([]string{accent.Render(ansi.Truncate(header, w, "…")), main, b.panel(3, w, h-2-top), ansi.Truncate(help, w, "…")}, "\n"))
	view.AltScreen = true
	return view
}
