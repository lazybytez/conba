# Troubleshooting

Look for the message in the output. `--dry-run`, `conba inspect` and the log level `debug`
(`CONBA_LOGGING_LEVEL=debug`) also help.

## Config and restic

| Message | Cause and fix |
| --- | --- |
| `has invalid keys` | A key is misspelled or does not exist. See [all keys](configuration.md#all-keys). |
| `restic not found` | Install restic, or set `restic.binary`. |
| `restic is too old` | conba needs restic 0.17.0 or newer. |
| `invalid hostname` | `hostname` must not contain commas or spaces. |

## Repository

| Message | Cause and fix |
| --- | --- |
| `repository does not exist` or `not initialized` | Run `conba init`, or check `restic.repository`. With a container, check the mount as well. |
| `wrong password or no key found` | Compare `restic.password` with the password the repository was created with. |
| `repository is already locked` | Another host is working for longer than `restic.lock_timeout`. If none is, an aborted run left the lock: run `conba unlock`. |
| `unsupported repository version` | A newer restic created the repository. Update restic on this host. |

## Backup

| Message | Cause and fix |
| --- | --- |
| A container is missing | Run `conba inspect`. It gives the reason. Stopped containers are not found. |
| `source unreadable` | conba cannot open the volume. In a container, [mount the source](container-labels.md#bind-mounts). As a binary, run it as root. |
| `on network storage` | conba only backs up [volumes on the host](several-hosts.md#volumes-on-network-storage). |
| `list docker volumes` | A proxy for the Docker socket does not allow the list of volumes. |
| `exec command exited non-zero` | The dump command failed. The message ends with what it printed. |
| `invalid pre-backup mode` | `conba.pre-backup.mode` is `replace` or `alongside`. |
| The dump command does not run | Set `pre_backup_commands.enabled: true`. |

## Retention and restore

| Message | Cause and fix |
| --- | --- |
| Old backups are never deleted | conba ran in a container without `hostname`, so each backup belongs to another host. Set it. Then delete the old ones once with restic: `restic forget --group-by paths --keep-daily 7 --prune`, but only if no other host uses the repository. Or the container is [no longer running](retention.md#removed-containers). |
| `invalid retention label` | Write it like `7d,4w,6m,2y`. |
| `destination path is not empty` | Choose an empty directory, or use `--force`. |
| `snapshot not found` for another host | Add `--all-hosts`. |
| `container is not running` | A dump goes back through its container. Start it first. |

## Still stuck?

Search the [issues](https://github.com/lazybytez/conba/issues) or open a new one with the
output of `conba version` and of the failed command. Remove passwords and access keys first.
