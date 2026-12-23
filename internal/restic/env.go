package restic

import (
	"slices"
	"sort"
	"strings"

	"github.com/lazybytez/conba/internal/config"
)

// inheritedEnv lists the process variables restic needs to locate its cache.
func inheritedEnv() []string {
	return []string{"HOME", "XDG_CACHE_HOME"}
}

// BuildEnv returns a slice of KEY=VALUE strings representing the environment
// variables required by restic. Allowed entries of inherited are applied first,
// then the configured environment, then explicit config fields. PasswordFile
// takes priority over Password. Other inherited variables are dropped.
func BuildEnv(cfg config.ResticConfig, inherited []string) []string {
	env := make(map[string]string)

	for _, entry := range inherited {
		key, value, _ := strings.Cut(entry, "=")
		if slices.Contains(inheritedEnv(), key) {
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
