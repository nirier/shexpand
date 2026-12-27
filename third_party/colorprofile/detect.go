// Package colorprofile is the v0.4.3 renderer with process-free detection.
// Lip Gloss creates a global writer before main, so a runtime flag cannot
// suppress the upstream tmux probe. Do not access terminfo or launch probes.
package colorprofile

import (
	"github.com/charmbracelet/x/term"
	"io"
)

func Detect(w io.Writer, _ []string) Profile {
	if f, ok := w.(term.File); ok && term.IsTerminal(f.Fd()) {
		return ANSI256
	}
	return NoTTY
}
