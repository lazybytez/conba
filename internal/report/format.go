package report

import (
	"fmt"
	"os"
	"strings"

	"github.com/lazybytez/conba/internal/support/precondition"
)

// ErrInvalidMode indicates an output format that is not supported.
var ErrInvalidMode = precondition.New("invalid output format")

// Mode is the output rendering mode.
type Mode string

// Supported rendering modes.
const (
	ModeText Mode = "text"
	ModeJSON Mode = "json"
)

// ParseMode returns the mode that value names. An empty value is ModeText.
func ParseMode(value string) (Mode, error) {
	switch mode := Mode(strings.ToLower(value)); mode {
	case "":
		return ModeText, nil
	case ModeText, ModeJSON:
		return mode, nil
	default:
		return "", fmt.Errorf("%w: %q must be %s or %s", ErrInvalidMode, value, ModeText, ModeJSON)
	}
}

// ColorEnabled reports whether text written to out should be colored. That is
// the case on a terminal, unless the NO_COLOR environment variable is set.
func ColorEnabled(out *os.File) bool {
	return useColor(isTerminal(out), os.Getenv("NO_COLOR"))
}

func useColor(tty bool, noColor string) bool {
	return tty && noColor == ""
}

func isTerminal(file *os.File) bool {
	if file == nil {
		return false
	}

	info, err := file.Stat()
	if err != nil {
		return false
	}

	return info.Mode()&os.ModeCharDevice != 0
}
