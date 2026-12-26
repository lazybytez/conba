# Databases

The files of a running database change while they are copied, and the copy may be useless.
Instead, conba can run the dump command of the database in its container and store the output.

- [Turn it on](#turn-it-on)
- [MySQL and MariaDB](#mysql-and-mariadb)
- [PostgreSQL](#postgresql)
- [How it works](#how-it-works)

## Turn it on

```yaml
# conba.yaml
pre_backup_commands:
  enabled: true
```

It is off by default for a reason: whoever can set labels on a container can then make conba
run commands in it.

## MySQL and MariaDB

```yaml
# compose.yaml
services:
  mysql:
    image: mysql:8
    environment:
      MYSQL_ROOT_PASSWORD: "${MYSQL_ROOT_PASSWORD}"
    volumes:
      - mysql-data:/var/lib/mysql
    labels:
      conba.pre-backup.command: 'MYSQL_PWD="$$MYSQL_ROOT_PASSWORD" mysqldump --all-databases -uroot'
      conba.pre-backup.restore-command: 'MYSQL_PWD="$$MYSQL_ROOT_PASSWORD" mysql -uroot'
      conba.pre-backup.filename: "mysql.sql"
```

Compose turns `$$` into `$`, so the variable is read in the container and the password does
not end up in the label. `MYSQL_PWD` also keeps it out of the process list.

## PostgreSQL

```yaml
# compose.yaml
services:
  postgres:
    image: postgres:18
    environment:
      POSTGRES_PASSWORD: "${POSTGRES_PASSWORD}"
    volumes:
      - postgres-data:/var/lib/postgresql
    labels:
      conba.pre-backup.command: "pg_dumpall --clean -U postgres"
      conba.pre-backup.restore-command: "psql -q -o /dev/null -U postgres -d postgres"
      conba.pre-backup.filename: "postgres.sql"
```

`psql` goes on after an error, so read the output of a restore. `-q` and `-o` hide the rest.

## How it works

- The command runs in a shell in the container. Its standard output becomes one snapshot with
  the tag `kind=stream`. Nothing is written to a disk in between.
- When the command fails, no snapshot is made, and the backup of the container counts as failed.
- With the default mode `replace`, the volumes of the container are not backed up. Use
  `conba.pre-backup.mode: alongside` when it also has other data, such as uploads.
- `conba backup --dry-run` shows the command without running it.
- Retention applies to dumps like to volumes.

To get a dump back, see [Restore](restore.md#a-dump).
