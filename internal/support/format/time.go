package format

import "time"

// DateTime is the datetime layout of text output.
const DateTime = "2006-01-02 15:04:05 MST"

// Time formats t in UTC for text output.
func Time(t time.Time) string {
	return t.UTC().Format(DateTime)
}

// Timestamp formats t in UTC for JSON output.
func Timestamp(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
