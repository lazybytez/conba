package restic

// SanitizeStderr exposes the unexported stderr sanitizer for tests.
var SanitizeStderr = sanitizeStderr

// ParseDiffJSON exposes the unexported diff JSON parser for tests.
var ParseDiffJSON = parseDiffJSON

// ParseResticVersion exposes the unexported restic version-line parser.
var ParseResticVersion = parseResticVersion

// PlausibleVersionToken exposes the version-token validity predicate.
var PlausibleVersionToken = plausibleVersionToken
