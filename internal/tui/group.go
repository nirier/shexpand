package tui

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"shexpand/internal/sourcegroup"
)

type groupsListed struct {
	names []string
	err   error
}

type groupDetails struct {
	name  string
	rules sourcegroup.Rules
	err   error
}

type groupSaved struct {
	name string
	err  error
}

func listGroups() tea.Msg {
	names, err := sourcegroup.List()
	return groupsListed{names, err}
}

func (b browser) saveGroup() (tea.Model, tea.Cmd) {
	b.busy = true
	b.notice = "Saving…"
	return b, func() tea.Msg {
		rules, err := b.opts.SourceRules(b.ctx)
		if err == nil {
			err = sourcegroup.Save(b.editor.text, rules, b.editor.replace)
		}
		return groupSaved{b.editor.text, err}
	}
}

func (b *browser) saved(msg groupSaved) {
	b.busy = false
	if errors.Is(msg.err, os.ErrExist) {
		b.editor.replace = true
		b.notice = "Group exists · Enter again to replace · Esc cancel"
		return
	}
	if msg.err != nil {
		b.notice = msg.err.Error()
		return
	}
	// The saved group now owns the entire snapshot. Keeping the same rules
	// as session overrides would shadow the next group when switching.
	b.opts.SourceGroups = []string{msg.name}
	b.opts.SourceMaps, b.opts.SourceDirs = nil, nil
	b.editor = sourceEditor{}
	b.notice = fmt.Sprintf("Saved group %q", msg.name)
	if b.mode == "Groups" && !slices.Contains(b.groups, msg.name) {
		b.groups = append(slices.Clone(b.groups), msg.name)
		slices.Sort(b.groups)
		b.pos[3] = slices.Index(b.groups, msg.name)
	}
}

func (b browser) selectGroup(key string) (tea.Model, tea.Cmd) {
	if b.busy {
		return b, nil
	}
	opts := b.opts
	if key == "x" {
		opts.SourceGroups = nil
	} else {
		if b.pos[3] >= len(b.groups) {
			return b, nil
		}
		name := b.groups[b.pos[3]]
		if key == "space" {
			b.busy = true
			return b, func() tea.Msg {
				rules, err := sourcegroup.Resolve(b.ctx, []string{name}, sourcegroup.Rules{})
				return groupDetails{name, rules, err}
			}
		}
		if key == "enter" {
			opts.SourceGroups = []string{name}
		} else if !slices.Contains(opts.SourceGroups, name) {
			opts.SourceGroups = append(slices.Clip(opts.SourceGroups), name)
		}
	}
	return b.reload(opts)
}

func (b browser) groupRows() []string {
	if len(b.groups) == 0 {
		return []string{"No saved groups · add rules with m/i, then w to save"}
	}
	var rows []string
	for _, name := range b.groups {
		prefix := "    "
		if index := slices.Index(b.opts.SourceGroups, name); index >= 0 {
			prefix = fmt.Sprintf("[%d] ", index+1)
		}
		rows = append(rows, prefix+name)
	}
	return rows
}

func completeGroups(prefix string, result completions) completions {
	names, err := sourcegroup.List()
	if err != nil {
		result.notice = err.Error()
		return result
	}
	for _, name := range names {
		if strings.HasPrefix(name, prefix) {
			result.matches = append(result.matches, name)
		}
	}
	if len(result.matches) == 0 {
		result.notice = "No matching groups · type a new name"
	}
	return result
}

func ruleRows(maps, dirs []string) []string {
	var rows []string
	for _, rule := range maps {
		rows = append(rows, "--source-map "+rule)
	}
	for _, dir := range dirs {
		rows = append(rows, "--source-dir "+dir)
	}
	return rows
}
