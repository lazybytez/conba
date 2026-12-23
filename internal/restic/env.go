package restic

import (
	"slices"
	"sort"
	"strings"

	"github.com/lazybytez/conba/internal/config"
)

// isInheritable reports whether restic may see the process variable name. The
// repository and password are left out because conba always takes them from its
// own config, and restic rejects a second source for them.
func isInheritable(name string) bool {
	if strings.HasPrefix(name, "RESTIC_REPOSITORY") || strings.HasPrefix(name, "RESTIC_PASSWORD") {
		return false
	}

	names := []string{
		"HOME", "PATH", "TMPDIR", "XDG_CACHE_HOME",
		"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "SSH_AUTH_SOCK", "SSL_CERT_DIR", "SSL_CERT_FILE",
	}
	if slices.Contains(names, strings.ToUpper(name)) {
		return true
	}

	prefixes := []string{
		"RESTIC_", "AWS_", "B2_", "AZURE_", "GOOGLE_", "OS_", "RCLONE_", "ST_",
	}

	return slices.ContainsFunc(prefixes, func(prefix string) bool {
		return strings.HasPrefix(name, prefix)
	})
}

// BuildEnv returns the environment for restic as KEY=VALUE strings. The allowed
// variables of inherited come first, then the configured environment, then the
// repository and password fields. Later values win. PasswordFile takes priority
// over Password.
func BuildEnv(cfg config.ResticConfig, inherited []string) []string {
	env := make(map[string]string)

	for _, entry := range inherited {
		key, value, _ := strings.Cut(entry, "=")
		if isInheritable(key) {
			env[key] = value
		}
	}

	for key, value := range cfg.Environment {
		env[strings.ToUpper(key)] = value
	}

	env["RESTIC_REPOSITORY"] = cfg.Repository

	switch {
	case cfg.PasswordFile != "":
		env["RESTIC_PASSWORD_FILE"] = cfg.PasswordFile
	case cfg.Password != "":
		env["RESTIC_PASSWORD"] = cfg.Password
	}

	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	result := make([]string, 0, len(keys))
	for _, key := range keys {
		result = append(result, key+"="+env[key])
	}

	return result
}
