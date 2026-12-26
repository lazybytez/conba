package restic

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrResticVersionParse indicates restic's `version` output did not match the
// expected "restic <version> ..." shape.
var ErrResticVersionParse = errors.New("could not parse restic version")

// majorMinorParts is the number of leading dotted components compared when
// deciding restic compatibility (major and minor, not patch).
const majorMinorParts = 2

// versionLineFields is the number of fields restic's version line must have
// before the version token can be read from it.
const versionLineFields = 2

// maxVersionTokenLen bounds the version token accepted from the probed
// binary, with room for distro patch suffixes and git-describe strings.
const maxVersionTokenLen = 64

// probeWaitDelay bounds how long Wait blocks once the probed binary has exited
// or the context is done, so a descendant holding stdout cannot outlive it.
const probeWaitDelay = time.Second

// DetectVersion runs `<binary> version` and returns the restic version it
// reports (for example "0.18.1"). binary is the restic executable name or
// path. Callers pass the configured value or the default "restic". The probe
// runs with an empty environment so repository secrets stay out of it. The
// binary name is still resolved against the caller's PATH.
func DetectVersion(ctx context.Context, binary string) (string, error) {
	cmd := exec.CommandContext(ctx, binary, "version")
	cmd.Env = []string{}

	return readVersion(cmd)
}

// readVersion runs cmd, a call of restic's version command, and returns the
// version it prints.
func readVersion(cmd *exec.Cmd) (string, error) {
	cmd.WaitDelay = probeWaitDelay

	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("running %q version: %w", cmd.Path, err)
	}

	version := parseResticVersion(string(out))
	if version == "" {
		return "", fmt.Errorf("%w: %q", ErrResticVersionParse, strings.TrimSpace(string(out)))
	}

	return version, nil
}

// parseResticVersion extracts the version token from restic's version line,
// e.g. "restic 0.18.1 compiled with go1.25.1 on linux/arm64" -> "0.18.1".
func parseResticVersion(output string) string {
	fields := strings.Fields(output)
	if len(fields) < versionLineFields || !strings.EqualFold(fields[0], "restic") {
		return ""
	}

	if !plausibleVersionToken(fields[1]) {
		return ""
	}

	return fields[1]
}

// plausibleVersionToken reports whether a token read from the probed binary's
// stdout can be rendered as a version: bounded length, printable ASCII only.
// Rejecting everything else keeps terminal escapes and control characters from
// a hostile binary out of the output.
func plausibleVersionToken(token string) bool {
	if token == "" || len(token) > maxVersionTokenLen {
		return false
	}

	for _, char := range token {
		if char <= ' ' || char > '~' {
			return false
		}
	}

	return true
}

// VersionsCompatible reports whether two restic version strings share the
// same major and minor component. Patch differences are treated as
// compatible. The first result is the compatibility verdict. The second is
// false when either version cannot be parsed, in which case the caller must
// not assert (in)compatibility.
func VersionsCompatible(a, b string) (bool, bool) {
	versionA, okA := majorMinor(a)
	versionB, okB := majorMinor(b)

	if !okA || !okB {
		return false, false
	}

	return versionA == versionB, true
}

// IsTooOld reports whether version is below MinimumVersion. It is false for a
// version that cannot be parsed.
func IsTooOld(version string) bool {
	installed, installedOK := majorMinor(version)
	minimum, minimumOK := majorMinor(MinimumVersion)

	return installedOK && minimumOK && slices.Compare(installed[:], minimum[:]) < 0
}

// majorMinor returns the major and minor component of a dotted version string
// and whether both parsed as integers. "0.18.1" -> {0, 18}, true.
func majorMinor(version string) ([majorMinorParts]int, bool) {
	var result [majorMinorParts]int

	parts := strings.Split(version, ".")
	if len(parts) < majorMinorParts {
		return result, false
	}

	for index := range result {
		value, err := strconv.Atoi(parts[index])
		if err != nil {
			return result, false
		}

		result[index] = value
	}

	return result, true
}
