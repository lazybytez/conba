# Container labels

Labels on a container decide what conba does with it.

```yaml
# compose.yaml
services:
  app:
    image: example/app
    labels:
      conba.retention: "7d,4w,6m"
      conba.exclude-mount-destinations: "/var/log,/app/cache"
```

| Label | Description |
| --- | --- |
| `conba.enabled` | `false` leaves the container out. `true` includes it, even when `opt_in_only` is set or it is missing in `discovery.include`. |
| `conba.retention` | [Retention](retention.md#per-container) of this container, such as `7d,4w,6m,2y`. |
| `conba.exclude-volumes` | Names of volumes to leave out, separated by commas. |
| `conba.exclude-mount-destinations` | Paths in the container to leave out, separated by commas. Works for volumes and bind mounts. |
| `conba.exclude-bind-mounts` | `true` leaves out all bind mounts of the container. |
| `conba.pre-backup.command` | Command to run in the container. Its output becomes the backup. See [Databases](databases.md). |
| `conba.pre-backup.mode` | `replace` (default) backs up the output instead of the volumes, `alongside` backs up both. |
| `conba.pre-backup.filename` | Name of the output in the backup. Default: the name of the container. |
| `conba.pre-backup.restore-command` | Command that `conba restore` passes the output to. |

The labels with `pre-backup` need `pre_backup_commands.enabled: true` in the config.
Labels can only be set when a container is created, so recreate it after a change.

## Bind mounts

conba backs up bind mounts too, and opens them at their path on the host. When conba runs in a
container, mount the source there at the same path:

```sh
-v /srv/app/data:/srv/app/data:ro
```

Without it, conba skips the mount with the message `source unreadable` and goes on.

To leave out a bind mount, use its path in the container with
`conba.exclude-mount-destinations`. That path is the same on every host.
