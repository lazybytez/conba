# Working on conba

Facts for contributors and coding agents that are not obvious from a single file.

## Commands

Everything runs in containers through [Task](https://taskfile.dev). Do not call `go` on the host.

```sh
task build    # bin/conba
task test     # unit tests with the race detector
task lint     # golangci-lint, very strict
task go:fmt   # format, also shortens long lines
task e2e      # real Docker daemon and restic, takes several minutes
```

`task go:test-e2e:up` and `task go:test-e2e:run` keep the test containers between runs.

## Layout

| Path | Content |
| --- | --- |
| `internal/cli` | One file per command. Flags, wiring and exit codes |
| `internal/config` | Config file, environment and validation |
| `internal/runtime` | Containers and commands in them. `docker` is the only implementation |
| `internal/discovery`, `internal/filter` | Which volumes are backed up |
| `internal/backup`, `internal/forget`, `internal/restore` | The operations |
| `internal/restic` | The only package that runs restic |
| `internal/report` | All output for users, as text or JSON |
| `internal/telemetry` | Traces and metrics |
| `test/e2e` | Tests of the compiled binary |

## Rules

- **Output.** Results go through `report.Reporter` to stdout. The log and warnings go to
  stderr. Never print directly.
- **Errors.** Something the user can fix is a `precondition` error and exits with 1. A failed
  volume never stops the others.
- **Secrets.** Text from restic, URLs and errors pass through `redact.Credentials` before they
  are shown. Commands from labels do not go into logs or traces.
- **Snapshots.** Tags such as `container=`, `volume=`, `hostname=` and `kind=` are how conba
  finds its backups again. Changing them orphans existing ones.
- **Public interface.** Commands, config keys, labels, JSON events and exit codes only change
  incompatibly in a major version. Update `docs/` in the same pull request.
- **Tests.** Write the failing test first. Anything that touches restic or Docker also needs a
  test in `test/e2e`.

[CONTRIBUTING.md](CONTRIBUTING.md) has the rules for branches, commits and pull requests.
