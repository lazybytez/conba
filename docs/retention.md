# Retention

`conba forget` deletes old backups and frees the space. `conba run` does it after every backup.

```yaml
retention:
  keep_daily: 7
  keep_weekly: 4
  keep_monthly: 6
  keep_yearly: 0
```

This keeps the last backup of each of the last 7 days, 4 weeks and 6 months that have one.
Without a policy, nothing is deleted.

The policy applies to every volume and every dump on its own.

```sh
conba forget --dry-run
```

shows what would be deleted.

## Per container

A label replaces the whole policy for one container:

```yaml
labels:
  conba.retention: "14d,8w,12m,2y"
```

The letters stand for days, weeks, months and years. A missing one counts as `0`.

## Removed containers

conba applies the retention to the containers that are running and included. Backups of a
container that is stopped, removed or excluded stay until you delete them. This applies the
policy of the config to one of them:

```sh
conba forget --container old-app --dry-run
conba forget --container old-app
```

The policy always keeps the latest backups. To delete all of them, use restic:

```sh
restic forget --tag container=old-app --unsafe-allow-remove-all --prune
```

## Limits

- `forget` only touches backups of [this host](several-hosts.md). `--all-hosts` includes the
  backups that other hosts made of containers with the same name.
- `--container`, `--volume` and `--tag` limit it further.
- `--no-prune` deletes the snapshots but does not free the space, which is much faster. The
  next `forget` without it catches up.
