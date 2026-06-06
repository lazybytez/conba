package restic

// SanitizeStderr exposes the unexported stderr sanitizer for tests.
var SanitizeStderr = sanitizeStderr

// ParseDiffJSON exposes the unexported diff JSON parser for tests.
var ParseDiffJSON = parseDiffJSON
