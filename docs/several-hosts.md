# Several hosts, one repository

Hosts can share a repository. restic then stores data that several of them have only once.

## Set up

Give every host its own `hostname`, and the same repository and password:

```yaml
hostname: "web1"
```

`forget`, `run` and `restore` then only use the backups of their own host. `--all-hosts`
turns that off.

Use the same restic version everywhere, because a repository can have a format that an older
version does not know.

> [!IMPORTANT]
> Every host that knows the password can read and delete the backups of all others. Use
> separate repositories for hosts that must not trust each other.

## Running at the same time

Backups of several hosts can run at once. Deleting old data needs the repository for itself,
so conba waits for the others, up to `restic.lock_timeout`. Raise it when a retention run
takes longer than 10 minutes, and spread the start times with `RandomizedDelaySec` in the
[timer](getting-started.md#run-it-every-night).

The slow part is freeing the space. With many hosts, let each run `conba run --no-forget` and
then `conba forget --no-prune`, and let only one of them run `conba forget`.

## Volumes on network storage

A volume on NFS or SMB, or from a volume plugin, can be used by several hosts, and each of
them would back it up. conba skips these volumes and shows a warning. Back them up where the
storage is. A [dump](databases.md) of a database works no matter where its volume is.

Bind mounts are always backed up, because Docker does not know what is behind their path.
Leave them out with a [label](container-labels.md#bind-mounts) where that is not wanted.

## See all hosts

```console
$ conba status
Repository: s3:https://s3.example.com/backups
Status:     ready
Snapshots:  218
Latest:     2026-04-09 02:12:41 UTC
Total size: 41.20 GiB

HOST  SNAPSHOTS  LATEST
web1  120        2026-04-09 02:12:41 UTC
web2  98         2026-04-03 02:04:10 UTC
```

Here `web2` has not made a backup for days. [Monitoring](monitoring.md) tells you without
looking.
