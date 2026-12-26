package report

import (
	"io"
	"os"
)

// Stream is a writer and whether text written to it is colored.
type Stream struct {
	Writer io.Writer
	Color  bool
}

// NewStream returns a Stream for out. It is colored when out is a terminal,
// unless noColor or the NO_COLOR environment variable is set.
func NewStream(out io.Writer, noColor bool) Stream {
	file, isFile := out.(*os.File)

	return Stream{Writer: out, Color: isFile && !noColor && ColorEnabled(file)}
}
