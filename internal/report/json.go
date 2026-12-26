package report

import (
	"encoding/json"
	"io"
	"time"

	"github.com/lazybytez/conba/internal/support/redact"
)

// coreJSONKeys is the number of common keys (time, level, event, message)
// pre-sized into each record map alongside the event's own fields.
const coreJSONKeys = 4

type jsonReporter struct {
	out         io.Writer
	diagnostics io.Writer
	now         func() time.Time
}

func newJSONReporter(out, diagnostics io.Writer) *jsonReporter {
	return &jsonReporter{out: out, diagnostics: diagnostics, now: time.Now}
}

func (r *jsonReporter) Mode() Mode { return ModeJSON }

func (r *jsonReporter) Out() io.Writer { return r.out }

func (r *jsonReporter) Colorize(_ Style, text string) string { return text }

func (r *jsonReporter) Emit(event Event) { r.write(r.out, event) }

func (r *jsonReporter) Warn(name, message string, fields ...Field) {
	r.write(r.diagnostics, newWarning(name, message, fields))
}

func (r *jsonReporter) write(out io.Writer, event Event) {
	level := event.Level
	if level == "" {
		level = LevelInfo
	}

	record := make(map[string]any, len(event.Fields)+coreJSONKeys)
	record["time"] = r.now().UTC().Format(time.RFC3339)
	record["level"] = string(level)
	record["event"] = event.Name

	if event.Message != "" {
		record["message"] = redact.Credentials(event.Message)
	}

	for _, field := range event.Fields {
		record[field.Key] = maskValue(field.Value)
	}

	// Best-effort: write and encode failures are not actionable
	// mid-command, and the exit code still reflects the operation outcome.
	//nolint:errchkjson // record holds only command-supplied JSON-safe values.
	_ = json.NewEncoder(out).Encode(record)
}

// maskValue masks URL credentials in string values.
func maskValue(value any) any {
	text, ok := value.(string)
	if !ok {
		return value
	}

	return redact.Credentials(text)
}
