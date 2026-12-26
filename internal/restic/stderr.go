package restic

import (
	"strings"

	"github.com/lazybytez/conba/internal/support/redact"
)

// maxStderrTail bounds how much of restic's stderr ends up in an error or log.
const maxStderrTail = 4 * 1024

const truncationMarker = "...(truncated) "

// sanitizeStderr trims restic's stderr, masks credentials in repository URLs
// and keeps only the last maxStderrTail bytes.
func sanitizeStderr(stderr []byte) string {
	text := redact.Credentials(strings.TrimSpace(string(stderr)))

	if len(text) > maxStderrTail {
		text = truncationMarker + text[len(text)-maxStderrTail:]
	}

	return text
}
