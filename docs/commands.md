# Commands

`conba <command> --help` shows all flags.

| Command | Purpose |
| --- | --- |
| `conba run` | Create the repository if needed, back up, apply the retention. The one for a timer. |
| `conba inspect` | Show which containers and volumes are included, and why others are not. |
| `conba init` | Create the repository. |
| `conba backup` | Back up all included volumes and dumps. |
| `conba snapshots` | List the backups. Filter with `--container`, `--volume` and `--hostname`. |
| `conba restore` | [Restore](restore.md) a volume or a dump. |
| `conba forget` | Apply the [retention](retention.md). |
| `conba diff <a> <b>` | Show the changed files between two snapshots. |
| `conba status` | Show the state of the repository and the latest backup of every host. |
| `conba verify` | Check the repository. `--read-data` also reads all data, which is slow. |
| `conba unlock` | Remove locks that an aborted restic left behind. |
| `conba version` | Show the version, and whether the installed restic fits. |

`run`, `backup`, `restore` and `forget` have `--dry-run`. These flags work everywhere:

| Flag | Purpose |
| --- | --- |
| `-c`, `--config` | Path of the config file |
| `-o`, `--output` | `text` or `json` |
| `--no-color` | Plain text. The variable `NO_COLOR` does the same. |

## Output

Results go to stdout. Warnings, the log and the final error go to stderr.

With `-o json`, every line is a JSON object. Results have `time`, `level`, `event` and the
fields of the event, most also a `message` for people:

```sh
conba snapshots -o json | jq -r 'select(.event == "snapshot") | .id'
conba backup -o json | jq 'select(.outcome == "failed")'
```

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Everything worked. |
| `1` | Something you can fix: a wrong argument or config, a wrong password, a repository that is locked or does not exist. |
| `2` | Some volumes failed, others worked. `conba run` still applies the retention. |
| `3` | Every volume failed, conba was interrupted, or an unexpected error. |

## Stopping conba

Ctrl+C or `SIGTERM` lets restic finish cleanly for up to 10 seconds. A second signal ends
conba at once, which can leave a lock behind. Volumes that were already done stay in the
repository.
