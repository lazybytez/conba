# Restore

- [Find the backup](#find-the-backup)
- [A volume](#a-volume)
- [A dump](#a-dump)
- [Without conba](#without-conba)

`--dry-run` shows what a restore would do. Without `--snapshot`, conba takes the latest backup
of this host.

## Find the backup

```sh
conba snapshots --container app
conba diff 1a2b3c4d latest
```

`--snapshot` takes the ID or the start of it.

## A volume

Restore into an empty directory first and look at the data:

```sh
conba restore --container app --volume app-data --to /srv/restore
```

The directory then has the content of the volume, with owners and permissions.

To replace the content of the live volume:

1. Stop the container. conba does not do that for you.
2. Restore into the directory of the volume. `--force` is needed when it is not empty:

   ```sh
   conba restore --container app --volume app-data --force \
     --to /var/lib/docker/volumes/app-data/_data
   ```

   This overwrites changed files and brings back deleted ones. Files that are newer than the
   backup stay.

3. Start the container.

For a bind mount, `--volume` is its path on the host. If it is a single file, `--to` is the
directory for the file.

When conba runs in a container, `--to` is a path in that container. Mount the target
directory. To restore into a volume, mount
`/var/lib/docker/volumes` without `:ro`.

## A dump

The container has to run, and `pre_backup_commands.enabled` has to be on. With the label
`conba.pre-backup.restore-command`, this is enough:

```sh
conba restore --container mysql
```

Or give the command yourself. The single quotes make sure that the variable is read in the
container:

```sh
conba restore --container mysql \
  --to-command 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot'
```

The dump replaces what is in the database.

## Without conba

The repository is a normal restic repository. If conba is not at hand, restic alone can read it:

```sh
restic -r /srv/backup snapshots --tag container=app
restic -r /srv/backup restore <id> --target /srv/restore
restic -r /srv/backup dump <id> /mysql.sql > mysql.sql
```

To restore backups of another host, use `--all-hosts`.
