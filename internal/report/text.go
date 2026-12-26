package report

import (
	"fmt"
	"io"

	"github.com/lazybytez/conba/internal/support/redact"
)

// ANSI color codes used in text mode.
const (
	ansiReset  = "\x1b[0m"
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
)

type textReporter struct {
	out         Stream
	diagnostics Stream
}

func newTextReporter(out, diagnostics Stream) *textReporter {
	return &textReporter{out: out, diagnostics: diagnostics}
}

func (r *textReporter) Mode() Mode { return ModeText }

func (r *textReporter) Out() io.Writer { return r.out.Writer }

func (r *textReporter) Emit(event Event) { r.out.writeLine(event) }

func (r *textReporter) Warn(name, message string, fields ...Field) {
	r.diagnostics.writeLine(newWarning(name, message, fields))
}

func (r *textReporter) Colorize(style Style, text string) string {
	return r.out.colorize(style, text)
}

func (s Stream) writeLine(event Event) {
	message := redact.Credentials(event.Message)
	if event.Level == LevelWarn {
		message = "WARNING: " + message
	}

	// Write failures are not actionable mid-command.
	_, _ = fmt.Fprintln(s.Writer, s.colorize(event.Style, message))
}

func (s Stream) colorize(style Style, text string) string {
	if !s.Color {
		return text
	}

	code := colorCode(style)
	if code == "" {
		return text
	}

	return code + text + ansiReset
}

func colorCode(style Style) string {
	switch style {
	case StyleSuccess:
		return ansiGreen
	case StyleWarning:
		return ansiYellow
	case StyleError:
		return ansiRed
	case StyleNone:
		return ""
	default:
		return ""
	}
}
