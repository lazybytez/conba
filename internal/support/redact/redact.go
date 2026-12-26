// Package redact masks secrets in strings before they are surfaced to a
// user or a log. It targets credentials embedded in restic repository URLs
// (for example "s3:https://KEY:SECRET@host/bucket").
package redact

import "regexp"

const mask = "***"

// urlUserinfo matches "://user:password@" up to the last "@" of the word, so
// a password that is not percent-encoded is covered as a whole.
var urlUserinfo = regexp.MustCompile(`(://[^/@:\s]*:)(\S*)@`)

// portAndPath matches what follows the colon in "host:port/path".
var portAndPath = regexp.MustCompile(`^\d+/`)

// invalidPort matches the part of a Go URL parse error that repeats the start
// of a password containing a slash. The quotes are escaped inside JSON.
var invalidPort = regexp.MustCompile(`invalid port (\\*"):[^"]*?(\\*")`)

// Credentials returns s with every URL password masked. Scheme, user and host
// are kept, and strings without URL credentials are returned unchanged.
func Credentials(s string) string {
	masked := urlUserinfo.ReplaceAllStringFunc(s, func(match string) string {
		groups := urlUserinfo.FindStringSubmatch(match)
		if portAndPath.MatchString(groups[2]) {
			return match
		}

		return groups[1] + mask + "@"
	})

	return invalidPort.ReplaceAllString(masked, "invalid port ${1}:"+mask+"${2}")
}
