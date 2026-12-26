package redact_test

import (
	"testing"

	"github.com/lazybytez/conba/internal/support/redact"
)

type credentialsCase struct {
	name string
	in   string
	want string
}

func runCredentialsCases(t *testing.T, tests []credentialsCase) {
	t.Helper()

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := redact.Credentials(test.in)
			if got != test.want {
				t.Errorf("Credentials(%q) = %q, want %q", test.in, got, test.want)
			}
		})
	}
}

func TestCredentials_Masked(t *testing.T) {
	t.Parallel()

	runCredentialsCases(t, []credentialsCase{
		{
			name: "s3 url with key and secret",
			in:   "s3:https://AKIAKEY:wJalrSecret@s3.amazonaws.com/bucket",
			want: "s3:https://AKIAKEY:***@s3.amazonaws.com/bucket",
		},
		{
			name: "rest url with user, password and port",
			in:   "rest:https://user:p4ssw0rd@host:8000/repo",
			want: "rest:https://user:***@host:8000/repo",
		},
		{
			name: "surrounding text",
			in:   "Fatal: unable to open repo at rest:https://u:topsecret@h/r: denied",
			want: "Fatal: unable to open repo at rest:https://u:***@h/r: denied",
		},
		{
			name: "password containing an at sign",
			in:   "rest:https://user:top@secret@host/repo",
			want: "rest:https://user:***@host/repo",
		},
		{
			name: "password containing a slash",
			in:   "rest:https://user:top/secret@host/repo",
			want: "rest:https://user:***@host/repo",
		},
		{
			name: "password without user",
			in:   "rest:https://:topsecret@host/repo",
			want: "rest:https://:***@host/repo",
		},
		{
			name: "several urls",
			in:   "rest:https://a:one@h/r and rest:https://b:two@h/r",
			want: "rest:https://a:***@h/r and rest:https://b:***@h/r",
		},
	})
}

func TestCredentials_ParseErrorMasked(t *testing.T) {
	t.Parallel()

	runCredentialsCases(t, []credentialsCase{
		{
			name: "plain",
			in:   `parse "https://user:top/secret@host": invalid port ":top" after host`,
			want: `parse "https://user:***@host": invalid port ":***" after host`,
		},
		{
			name: "inside a json string",
			in:   `{"message":"parse \"https://user:top/secret@host\": invalid port \":top\" after host"}`,
			want: `{"message":"parse \"https://user:***@host\": invalid port \":***\" after host"}`,
		},
	})
}

func TestCredentials_Unchanged(t *testing.T) {
	t.Parallel()

	for _, value := range []string{
		"",
		"/var/backups/restic",
		"b2:bucketname:path/to/repo",
		"s3:http://minio:9000/bucket",
		"s3:http://minio:9000/bucket@home",
		"sftp:user@host:/srv/restic",
	} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			got := redact.Credentials(value)
			if got != value {
				t.Errorf("Credentials(%q) = %q, want it unchanged", value, got)
			}
		})
	}
}
