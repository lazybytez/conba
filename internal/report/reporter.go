package report

import "io"

// Reporter renders command output as either human text or JSON events.
//
// Emit handles the common case (one line / one object). List commands that
// need aligned text tables or richly typed JSON rows can branch on Mode and
// write through Out, using Colorize for any color.
type Reporter interface {
	// Emit renders one event as part of the results.
	Emit(event Event)
	// Warn renders a warning that is not a result. It goes to the diagnostics.
	Warn(name, message string, fields ...Field)
	// Mode reports the active render mode.
	Mode() Mode
	// Out returns the destination writer, for table rendering in text mode.
	Out() io.Writer
	// Colorize wraps s in the ANSI color for style when color is enabled,
	// and returns s unchanged otherwise (always in JSON mode).
	Colorize(style Style, text string) string
}

// New builds a Reporter for the given mode. Results go to out and warnings to
// diagnostics, so that scripts can read one without the other. Color applies
// only in text mode.
//
//nolint:ireturn // factory returns the Reporter abstraction by design.
func New(mode Mode, out, diagnostics Stream) Reporter {
	if mode == ModeJSON {
		return newJSONReporter(out.Writer, diagnostics.Writer)
	}

	return newTextReporter(out, diagnostics)
}

// Nop returns a reporter that discards all output. It is the zero-value
// reporter returned by FromContext when none is set.
//
//nolint:ireturn // returns the Reporter abstraction by design.
func Nop() Reporter {
	discard := Stream{Writer: io.Discard, Color: false}

	return newTextReporter(discard, discard)
}
