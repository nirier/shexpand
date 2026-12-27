package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"shexpand/pkg/model"
)

func navigationBrowser() browser {
	r := &model.Report{}
	for range 60 {
		text := strings.Repeat("line\n", 59) + "end"
		r.Files = append(r.Files, &model.File{Original: text, Expanded: text})
		r.Sources = append(r.Sources, model.Source{Path: "file"})
	}
	return browser{width: 110, height: 29, r: r, mode: "Sources"}
}

func TestNavigationPanels(t *testing.T) {
	// A height of 29 leaves 15 rows above and 6 rows below the divider.
	for i, page := range []int{15, 15, 15, 6} {
		b := navigationBrowser()
		b.focus = i
		for _, tc := range []struct {
			keys string
			want int
		}{
			{"G", 59}, {"j", 59}, {"g g", 0}, {"k", 0},
			{"ctrl+d", page / 2}, {"ctrl+u", 0},
			{"pgdown", page}, {"ctrl+f", 2 * page}, {"ctrl+b", page}, {"pgup", 0},
			{"L", page - 1}, {"M", (page - 1) / 2}, {"H", 0},
			{"1 0 j", 10}, {"4 k", 6}, {"4 2 G", 41}, {"2 0 g g", 19},
			{"end", 59}, {"home", 0}, {"down", 1}, {"up", 0},
		} {
			for key := range strings.FieldsSeq(tc.keys) {
				if !b.navigate(key) {
					t.Fatalf("unhandled %q", key)
				}
			}
			if b.pos[i] != tc.want {
				t.Fatalf("panel %d, %q: got %d want %d", i, tc.keys, b.pos[i], tc.want)
			}
			if (i == 1 || i == 2) && (b.pos[1] != b.pos[2] || b.nav.start[1] != b.nav.start[2]) {
				t.Fatalf("panels diverged: %v %v", b.pos, b.nav.start)
			}
		}
	}
}

func TestNavigationViewport(t *testing.T) {
	b := navigationBrowser()
	b.focus = 1
	key := func(k rune) {
		m, _ := b.Update(tea.KeyPressMsg{Code: k})
		b = m.(browser)
	}
	for _, tc := range []struct {
		keys  string
		start int
	}{{"31Gzt", 30}, {"zz", 23}, {"zb", 16}, {"H", 16}} {
		for _, k := range tc.keys {
			key(k)
		}
		if b.nav.start[1] != tc.start || b.nav.start[2] != tc.start {
			t.Fatalf("%s: %v", tc.keys, b.nav.start)
		}
	}
	key('g')
	key('h')
	key('g')
	if b.pos[1] != 16 || b.nav.prefix != "g" {
		t.Fatal("focus change must discard pending motion")
	}
	key('j')
	if b.pos != [4]int{1} || b.nav.start != [4]int{} {
		t.Fatal("changing file should reset both code panels")
	}
}

func TestNavigationBounds(t *testing.T) {
	b := navigationBrowser()
	b.height = 0
	b.focus = 3
	b.r.Sources = nil
	for key := range strings.FieldsSeq("G ctrl+u L M H ctrl+f") {
		b.navigate(key)
		if b.pos[3] != 0 || b.nav.start[3] != 0 {
			t.Fatal("empty panel moved")
		}
	}
	b.focus = 1
	b.r.Files[0].Expanded = "line"
	for range 100 {
		b.navigate("9")
	}
	b.navigate("j")
	if b.pos[1] != 59 || b.pos[2] != 0 {
		t.Fatal(b.pos)
	}
	b.height = 29
	if start := b.windowStart(1, 60, 15); start != 45 {
		t.Fatalf("unexpected start after resize: %d", start)
	}
}
