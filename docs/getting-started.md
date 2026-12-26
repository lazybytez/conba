# Getting started

- [Install](#install)
- [Write the config](#write-the-config)
- [Make the first backup](#make-the-first-backup)
- [Run it every night](#run-it-every-night)

## Install

### Container image

`ghcr.io/lazybytez/conba` contains conba and a tested version of restic, for amd64 and arm64.

| Tag | Content |
| --- | --- |
| `latest` | The latest release |
| `v1.0` | The latest fixes of a minor version |
| `v1.0.0` | One exact release |
| `edge` | The current state of `main`, for testing only |

The container needs these mounts:

| Mount | Reason |
| --- | --- |
| `/etc/conba:/etc/conba:ro` | The config |
| `/var/run/docker.sock:/var/run/docker.sock` | To find containers and to run commands in them |
| `/var/lib/docker/volumes:/var/lib/docker/volumes:ro` | To read the volumes |
| `conba-cache:/var/cache/restic` | The cache of restic, which makes remote repositories faster |
| The source of every bind mount, at the same path, read-only | To back up [bind mounts](container-labels.md#bind-mounts) |
| The directory of a local repository | Only for a repository on a disk |

### Binary

Download the archive for your system from the [releases](https://github.com/lazybytez/conba/releases)
and put `conba` into `/usr/local/bin`. Install restic 0.17.0 or newer as well. `conba version`
shows whether both fit together.

conba has to read `/var/lib/docker/volumes`, so it usually runs as root.

## Write the config

conba reads `/etc/conba/conba.yaml` or `~/.config/conba/conba.yaml`. This example uses S3:

```yaml
hostname: "web1"

restic:
  repository: "s3:https://s3.example.com/backups"
  password_file: "/etc/conba/restic-password"
  environment:
    AWS_ACCESS_KEY_ID: "..."
    AWS_SECRET_ACCESS_KEY: "..."

retention:
  keep_daily: 7
  keep_weekly: 4
  keep_monthly: 6
```

The file contains secrets, and whoever can write it controls conba:

```sh
chown root:root /etc/conba/conba.yaml
chmod 600 /etc/conba/conba.yaml
```

[Configuration](configuration.md) lists all keys.

## Make the first backup

```sh
conba inspect            # which containers and volumes are included, and why others are not
conba backup --dry-run   # what a backup would do
conba run                # create the repository, back up, apply the retention
conba snapshots          # what is in the repository
```

Then [restore](restore.md) something into an empty directory. A backup is only worth
something once a restore has worked.

## Run it every night

conba has no scheduler of its own. A systemd timer works well. Create
`/etc/systemd/system/conba.service`:

```ini
[Unit]
Description=Back up container volumes
Wants=network-online.target
After=network-online.target docker.service

[Service]
Type=oneshot
ExecStart=/usr/local/bin/conba run
```

With the container image, use the `docker run` command as `ExecStart` instead. Create
`/etc/systemd/system/conba.timer`:

```ini
[Unit]
Description=Back up container volumes every night

[Timer]
OnCalendar=*-*-* 02:00:00
RandomizedDelaySec=30m
Persistent=true

[Install]
WantedBy=timers.target
```

Turn it on, and test the service once:

```sh
systemctl daemon-reload
systemctl enable --now conba.timer
systemctl start conba.service
journalctl -u conba.service
```

`RandomizedDelaySec` spreads several hosts over time. `Persistent` catches up on a run that
was missed while the host was off.

Next, make sure you [notice a missing backup](monitoring.md), and check the repository from
time to time with `conba verify`.
