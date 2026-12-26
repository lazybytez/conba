package restic

import (
	"bytes"
	"cmp"
	"encoding/json"
	"strings"

	"github.com/lazybytez/conba/internal/support/redact"
)

// maxStderrTail bounds how much of restic's stderr ends up in an error or log.
const maxStderrTail = 4 * 1024

// maxStderrCapture bounds how much of restic's stderr is held in memory.
const maxStderrCapture = 64 * 1024

const truncationMarker = "...(truncated) "

// sanitizeStderr trims restic's stderr, masks credentials in repository URLs
// and keeps only the last maxStderrTail bytes. cut tells that the start of stderr
// is missing. The first line is then dropped, since the masking does not
// recognize a URL without its beginning.
func sanitizeStderr(stderr []byte, cut bool) string {
	if cut {
		_, stderr, _ = bytes.Cut(stderr, []byte("\n"))
	}

	text := redact.Credentials(readMessages(strings.TrimSpace(string(stderr))))

	if len(text) > maxStderrTail {
		cut = true
		text = text[len(text)-maxStderrTail:]
	}

	if cut {
		return truncationMarker + text
	}

	return text
}

// readMessages replaces the lines that restic writes as JSON with the message
// in them.
func readMessages(stderr string) string {
	lines := strings.Split(stderr, "\n")

	for index, line := range lines {
		var event struct {
			Message string `json:"message"`
			Error   struct {
				Message string `json:"message"`
			} `json:"error"`
		}

		err := json.Unmarshal([]byte(line), &event)
		if err == nil {
			lines[index] = cmp.Or(event.Message, event.Error.Message, line)
		}
	}

	return strings.Join(lines, "\n")
}
