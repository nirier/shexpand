package tui

import (
	"cmp"
	"strings"
)

type navigation struct {
	start  [4]int
	count  int
	prefix string
}

func (b browser) topHeight() int { return (b.height - 2) * 2 / 3 }

// Keep the cursor inside the viewport even after a resize or a shorter report.
func (b browser) windowStart(i, rows, height int) int {
	first := min(b.nav.start[i], b.pos[i], rows-height)
	return max(0, first, b.pos[i]-height+1)
}

func (b browser) rowCount(i int) int {
	switch i {
	case 0:
		return len(b.r.Files)
	case 1:
		return strings.Count(b.r.Files[b.pos[0]].Original, "\n") + 1
	case 2:
		return strings.Count(b.r.Files[b.pos[0]].Expanded, "\n") + 1
	default:
		return len(b.rows(i))
	}
}

func (b *browser) navigate(key string) bool {
	n := &b.nav
	if n.prefix == "" {
		if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
			// Saturate long counts before integer overflow, including on 32-bit.
			n.count = min(100_000_000, n.count*10+int(key[0]-'0'))
			return true
		}
		if key == "g" || key == "z" {
			n.prefix = key
			return true
		}
	}
	count, prefix := n.count, n.prefix
	n.count, n.prefix = 0, ""
	if prefix != "" {
		switch prefix + key {
		case "gg", "zt", "zz", "zb":
			key = prefix + key
		default:
			count = 0
		}
	}

	i := b.focus
	height := b.topHeight()
	if b.mode == "Scan" {
		height = b.height - 2
	} else if i == 3 {
		height = b.height - 2 - height
	}
	page := max(1, height-3) // two borders and a heading
	step := max(1, count)
	old := b.pos[i]
	pos := old
	scroll := 0
	switch key {
	case "j", "down":
		pos += step
	case "k", "up":
		pos -= step
	case "gg", "home":
		pos = step - 1
	case "ctrl+d", "ctrl+u":
		scroll = cmp.Or(count, max(1, page/2))
		if key == "ctrl+u" {
			scroll = -scroll
		}
	case "ctrl+f", "pgdown":
		scroll = page
	case "ctrl+b", "pgup":
		scroll = -page
	case "G", "end", "H", "M", "L", "zt", "zz", "zb":
		// These motions depend on the current viewport below.
	default:
		return false
	}

	rows := b.rowCount(i)
	start := b.windowStart(i, rows, page)
	last := min(rows, start+page) - 1
	switch key {
	case "G", "end":
		pos = cmp.Or(count, rows) - 1
	case "H":
		pos = min(last, start+step-1)
	case "M":
		pos = (start + last) / 2
	case "L":
		pos = max(start, last-step+1)
	case "zt":
		start = pos
	case "zz":
		start = pos - page/2
	case "zb":
		start = pos - page + 1
	}

	b.pos[i] = max(0, min(rows-1, pos+scroll))
	n.start[i] = start + scroll
	n.start[i] = b.windowStart(i, rows, page)
	switch i {
	case 0:
		if b.pos[0] == old {
			break
		}
		if b.mode == "Diff" {
			b.pos[3], n.start[3] = 0, 0
		}
		b.pos[1], b.pos[2] = 0, 0
		n.start[1], n.start[2] = 0, 0
	case 1, 2:
		other := 3 - i
		lines := b.rowCount(other)
		b.pos[other] = min(b.pos[i], lines-1)
		n.start[other] = n.start[i]
		n.start[other] = b.windowStart(other, lines, page)
	}
	return true
}
