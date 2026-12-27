<div align="center">

# Conba

[![License][license-badge]][license-url]
[![CI][ci-badge]][ci-url]
[![Last Commit][commit-badge]][commit-url]

**Con**tainer **Ba**ckup: automated Docker volume backups powered by restic.

</div>

conba backs up the volumes of your Docker containers with [restic](https://restic.net/). It
finds the containers by itself, so a new service is in the backup without extra work. Labels on
a container change what happens to it, for example to dump a database instead of copying its files.

- **Encrypted and deduplicated.** Backups go to any restic repository: S3, SFTP, a local disk and more.
- **Database dumps.** Run `mysqldump` or `pg_dumpall` in the container and store the output.
- **Restore included.** Volumes go back to a directory, dumps go back into the container.
- **Retention.** Keep daily, weekly, monthly and yearly backups, with exceptions per container.
- **Many hosts, one repository.** Hosts back up at the same time and only clean up their own backups.
- **Made for automation.** Exit codes, JSON output, and OpenTelemetry metrics and traces.

## Quick start

You need Docker. The image contains restic.

1. Create `/etc/conba/conba.yaml`, readable only by root:

   ```yaml
   hostname: "web1"

   restic:
     repository: "/backup"
     password: "change-me"

   retention:
     keep_daily: 7
     keep_weekly: 4
   ```

   Keep a copy of the password somewhere else. Without it, nobody can read the backups.

2. Let the shell run conba in a container:

   ```sh
   conba() {
     docker run --rm \
       -v /etc/conba:/etc/conba:ro \
       -v /var/run/docker.sock:/var/run/docker.sock \
       -v /var/lib/docker/volumes:/var/lib/docker/volumes:ro \
       -v conba-cache:/var/cache/restic \
       -v /srv/backup:/backup \
       ghcr.io/lazybytez/conba:latest "$@"
   }
   ```

3. See what conba would back up, then do it:

   ```sh
   conba inspect
   conba run
   conba snapshots
   ```

`conba run` creates the repository if needed, makes the backups and applies the retention.
[Getting started](docs/getting-started.md) shows how to run it every night, and how to install
the binary instead.

> [!NOTE]
> A backup on the same disk does not survive the loss of that disk. Use a
> [remote repository](docs/configuration.md#repository) for real data.

## Documentation

| Guide | Read it to |
| --- | --- |
| [Getting started](docs/getting-started.md) | Install conba and run it on a schedule. |
| [Configuration](docs/configuration.md) | Look up every key and environment variable. |
| [Container labels](docs/container-labels.md) | Choose what conba does with a container. |
| [Databases](docs/databases.md) | Back up MySQL, PostgreSQL and others consistently. |
| [Restore](docs/restore.md) | Get data back. |
| [Retention](docs/retention.md) | Decide how long to keep backups. |
| [Several hosts](docs/several-hosts.md) | Share one repository between hosts. |
| [Monitoring](docs/monitoring.md) | Notice when a backup is missing. |
| [Commands](docs/commands.md) | Look up commands, output formats and exit codes. |
| [Troubleshooting](docs/troubleshooting.md) | Fix a problem by its error message. |

## Development

Install Docker and [Task](https://taskfile.dev/installation/), which some Linux distributions
call `go-task`. Everything runs in containers, so you do not need Go.

```sh
task build    # build bin/conba
task test     # unit tests
task lint     # linters
task e2e      # tests against a real Docker daemon and restic
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the process.

[License][license-url] · [Security policy](SECURITY.md) · [Code of conduct][codeofconduct-url] · [Issues][issues-url] · [Pull requests][pulls-url]

Copyright (c) [LazyBytez][team-url] (Pascal Zarrad, Elias Knodel). Licensed under the MIT license.

## License

conba is released under the [MIT License](LICENSE). It is an independent project and not
affiliated with restic.

The container image also contains [restic](https://github.com/restic/restic), which is released
under the BSD 2-Clause License, and packages of Alpine Linux. The licenses are in
`/usr/share/licenses` in the image and in `licenses` in the release archives. `apk list -I` shows
the license of each Alpine package. Their sources are in
[aports](https://gitlab.alpinelinux.org/alpine/aports).

<!-- Badges -->

[license-badge]: https://img.shields.io/github/license/lazybytez/conba?style=for-the-badge&colorA=302D41&colorB=a6e3a1
[ci-badge]: https://img.shields.io/github/actions/workflow/status/lazybytez/conba/go.yml?style=for-the-badge&colorA=302D41&colorB=89b4fa&label=CI
[commit-badge]: https://img.shields.io/github/last-commit/lazybytez/conba?style=for-the-badge&colorA=302D41&colorB=cba6f7

<!-- Links -->

[license-url]: https://github.com/lazybytez/conba/blob/main/LICENSE
[ci-url]: https://github.com/lazybytez/conba/actions/workflows/go.yml
[commit-url]: https://github.com/lazybytez/conba/commits/main
[codeofconduct-url]: https://github.com/lazybytez/.github/blob/main/docs/CODE_OF_CONDUCT.md
[issues-url]: https://github.com/lazybytez/conba/issues
[pulls-url]: https://github.com/lazybytez/conba/pulls
[team-url]: https://github.com/lazybytez
