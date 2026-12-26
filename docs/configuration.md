# Configuration

conba reads the first file it finds:

1. The path given with `-c` or `--config`
2. `~/.config/conba/conba.yaml`
3. `/etc/conba/conba.yaml`

It does not search the working directory. An unknown key is an error, so a typo cannot go
unnoticed.

## All keys

| Key | Default | Description |
| --- | --- | --- |
| `hostname` | Host name of the system | Name of this host in the backups. Set it when conba runs in a container, because a container has a random name. Without commas or spaces. |
| `restic.repository` | Required | The [repository](#repository). |
| `restic.password` | | Password of the repository. |
| `restic.password_file` | | File with the password. Either this or `restic.password` is required. |
| `restic.environment` | | [Environment variables](#environment-of-restic) for restic, such as access keys. |
| `restic.lock_timeout` | `10m` | How long to wait while another host uses the repository. `0` does not wait. |
| `restic.binary` | `restic` | restic to run, as a path or as a name in `PATH`. |
| `retention.keep_daily` | `0` | Days to keep a backup of. See [Retention](retention.md). |
| `retention.keep_weekly` | `0` | Weeks to keep a backup of. |
| `retention.keep_monthly` | `0` | Months to keep a backup of. |
| `retention.keep_yearly` | `0` | Years to keep a backup of. |
| `discovery.opt_in_only` | `false` | Only back up containers with the label `conba.enabled=true`. |
| `discovery.include` | | Containers to back up. |
| `discovery.exclude` | | Containers to leave out. |
| `pre_backup_commands.enabled` | `false` | Run commands from container labels. See [Databases](databases.md). |
| `runtime.type` | `docker` | The container runtime. Only `docker` exists. |
| `runtime.docker.host` | `unix:///var/run/docker.sock` | Address of the Docker API. |
| `output.format` | `text` | `text` or `json`. |
| `logging.level` | `info` | `debug`, `info`, `warn` or `error`. |

## Repository

`restic.repository` takes every address that restic knows, for example:

| Storage | Address |
| --- | --- |
| Local directory | `/srv/backup` |
| S3 | `s3:https://s3.example.com/bucket` |
| SFTP | `sftp:user@host:/backup` |
| REST server | `rest:https://user:password@host:8000/` |

The [restic documentation](https://restic.readthedocs.io/en/stable/030_preparing_a_new_repo.html)
lists all of them and the variables they need.

## Choosing containers

conba backs up all running containers. `include` and `exclude` change that. Both take lists
of names, IDs and regular expressions:

```yaml
discovery:
  include:
    names: ["app", "database"]
    name_patterns: ["^shop-"]
  exclude:
    names: ["cache"]
    ids: []
    id_patterns: []
```

- With an `include` list, only the listed containers are backed up.
- With `opt_in_only: true`, only containers with the label `conba.enabled=true` are backed
  up. An entry in `include` is not enough.
- An entry in `exclude` always wins, also against the label.

`conba inspect` shows the result with a reason for every container that is left out.
[Labels](container-labels.md) also select single volumes.

## Environment variables

A variable overrides its key in the file. The name is `CONBA_` and the key in capitals, with
`_` for every dot:

```sh
CONBA_RESTIC_PASSWORD=...
CONBA_RETENTION_KEEP_DAILY=14
```

This works for all keys except `discovery.include`, `discovery.exclude` and
`restic.environment`, which only the file can set.

## Environment of restic

`restic.environment` sets variables for restic. Their names are converted to upper case.
restic also gets these variables from conba, unless the config sets them:

- `HOME`, `PATH`, `TMPDIR`, `XDG_CACHE_HOME`, `SSH_AUTH_SOCK`, `SSL_CERT_FILE`,
  `SSL_CERT_DIR` and the proxy variables
- Everything that starts with `RESTIC_`, `AWS_`, `B2_`, `AZURE_`, `GOOGLE_`, `OS_`,
  `RCLONE_` or `ST_`

The repository and the password always come from the config. No other variable is passed on.
