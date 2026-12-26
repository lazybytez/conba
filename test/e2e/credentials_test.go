//go:build e2e

package e2e_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TestCredentials_RepositoryPasswordStaysOutOfOutput asserts that a password
// embedded in the repository URL never reaches stdout or stderr, in either output format.
func TestCredentials_RepositoryPasswordStaysOutOfOutput(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)

	const secret = "hunter2secret"

	host := strings.TrimPrefix(server.URL, "http://")

	repositories := map[string]string{
		"missing repository": "rest:http://user:" + secret + "@" + host + "/repo",
		"invalid url":        "rest:http://user:" + secret + "/x@" + host + "/repo",
	}

	for name, repository := range repositories {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, configOpts{ResticRepoPath: repository})

			for _, format := range []string{"text", "json"} {
				cfg := runConfig{
					Dir:   dir,
					Stdin: nil,
					Env:   append(os.Environ(), "CONBA_OUTPUT_FORMAT="+format),
				}

				for _, command := range []string{"status", "snapshots", "verify"} {
					res := runConba(t, cfg, command)
					combined := res.Stdout + res.Stderr

					if combined == "" {
						t.Errorf("conba %s (%s) printed nothing", command, format)
					}

					if strings.Contains(combined, secret) {
						t.Errorf("conba %s (%s) printed the repository password:\n%s",
							command, format, combined)
					}
				}
			}
		})
	}
}
