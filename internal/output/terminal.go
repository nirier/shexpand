package output

import (
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/term"
)

// Terminal keeps untrusted escape sequences from being interpreted by a TTY.
// Piped output preserves the input bytes.
func Terminal(w io.Writer) io.Writer {
	if f, ok := w.(term.File); ok && term.IsTerminal(f.Fd()) {
		return terminalWriter{w}
	}
	return w
}

type terminalWriter struct{ out io.Writer }

func (w terminalWriter) Write(data []byte) (int, error) {
	var b strings.Builder
	for _, r := range string(data) {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			fmt.Fprintf(&b, "\\x%02x", r)
		} else {
			b.WriteRune(r)
		}
	}
	if _, err := io.WriteString(w.out, b.String()); err != nil {
		return 0, err
	}
	return len(data), nil
}
