# Contributing

Thank you for your interest in contributing to Conba.

## Code of Conduct

This project follows the [Lazy Bytez Code of Conduct](https://github.com/lazybytez/.github/blob/main/docs/CODE_OF_CONDUCT.md).
Please read it before participating.

## Questions, Bugs and Feature Requests

Use [GitHub Issues](https://github.com/lazybytez/conba/issues) to report bugs or
request features. Search existing issues before opening a new one.

### Security Issues

Do **NOT** open a public issue for security vulnerabilities. See [SECURITY.md](SECURITY.md)
for responsible disclosure instructions.

## Contributing Code

### Process

1. Open or pick an issue and comment to claim it.
2. Branch from `main` using the conventions below.
3. Implement your changes with tests.
4. Open a pull request against `main`.

**PR requirements:** CI passes, at least one maintainer approval, linked to an issue.

### Branching

| Branch | Purpose |
|--------|---------|
| `main` | Stable — all PRs target here |
| `feature/*` | New features |
| `fix/*` | Bug fixes |

### Commit Messages

This project uses [Conventional Commits](https://www.conventionalcommits.org/) enforced
by [commitlint](https://commitlint.js.org/).

Format: `prefix(scope): subject` (max 50 character subject)

**Prefixes:** `feat`, `fix`, `build`, `chore`, `ci`, `docs`, `perf`, `refactor`, `revert`,
`style`, `test`, `sec`

**Scopes:** `deps`, `devops`, `cli`, `backup`, `config`, `docker`, `restic`, `filter`,
`retention`, `logging`, `report`

### Development Setup

All build operations run inside Docker containers via [Task](https://taskfile.dev/installation/),
so no local Go installation is required:

```sh
task build     # Build the binary
task test      # Run tests with race detector
task lint      # Run golangci-lint
task go:fmt    # Format code
```

See the [README](README.md) for full details.

## Releases

Every push to `main` publishes the image `ghcr.io/lazybytez/conba:edge`. A tag such as
`v1.2.3` publishes the images `v1.2.3`, `v1.2` and `latest`, and a GitHub release with
binaries for Linux. GoReleaser builds everything. `task release:snapshot` does the same without
publishing, and `task docker:build` only builds the images for your platform.

Each image is based on Alpine. The same image based on Debian (slim) has the suffix `-debian`,
for example `v1.2.3-debian` or `edge-debian`.

The image and the archives contain the licenses of conba, restic and their Go modules. The build
collects them with `go-licenses` and fails when the license of a Go module is unknown or not allowed.

Released images and archives also come with an SBOM, a list of all components for scanners.
