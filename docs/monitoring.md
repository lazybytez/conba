# Monitoring

Find out whether every host still makes backups, and why one does not.

- [Exit codes](#exit-codes)
- [Status](#status)
- [Metrics and traces](#metrics-and-traces)
- [Alerts](#alerts)

## Exit codes

| Code | Meaning |
|------|---------|
| `0` | Everything worked. |
| `1` | The arguments or the config are wrong. Nothing was done. |
| `2` | Some backups or retention runs failed, others worked. |
| `3` | Everything failed, or conba was interrupted. |

This is enough for a systemd timer or a cron wrapper that reports failures.

## Status

`conba status` lists the latest backup of every host in the repository:

```sh
conba status -o json | jq -r 'select(.event == "repo.host") | [.host, .latest] | @tsv'
```

## Metrics and traces

conba sends both to any OpenTelemetry collector that accepts OTLP over HTTP. It is off
until one of the [standard variables][otlp] is set:

| Variable | Purpose |
|----------|---------|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Collector for both, for example `http://collector:4318`. |
| `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` | Full URL for metrics only. |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | Full URL for traces only. |
| `OTEL_EXPORTER_OTLP_HEADERS` | Headers, for example for a login. |
| `OTEL_RESOURCE_ATTRIBUTES` | More attributes, for example `deployment.environment.name=prod`. |

A collector that is down never fails a backup. conba logs a warning and exits at most a few
seconds later.

Traces contain the names of containers and volumes and the text of errors. Commands from
labels are not part of them, and passwords in repository URLs are masked.

### Prometheus

Start Prometheus with `--web.enable-otlp-receiver`:

```sh
OTEL_EXPORTER_OTLP_METRICS_ENDPOINT=http://prometheus:9090/api/v1/otlp/v1/metrics
```

### Jaeger

```sh
OTEL_EXPORTER_OTLP_TRACES_ENDPOINT=http://jaeger:4318/v1/traces
```

### OpenObserve

`default` is the organization. The login is `user:password` in Base64, and `%20` stands for
the space in the header:

```sh
OTEL_EXPORTER_OTLP_ENDPOINT=https://openobserve.example.com/api/default
OTEL_EXPORTER_OTLP_HEADERS="Authorization=Basic%20<login>"
```

### Metrics

The names are those in Prometheus. Every metric has the host as `instance`.

| Metric | Labels | Meaning |
|--------|--------|---------|
| `conba_command_last_success_seconds` | `conba_command` | Unix time of the last run without a failure. |
| `conba_command_duration_seconds` | `conba_command`, `conba_outcome` | Duration of the last run. |
| `conba_backup_targets` | `conba_outcome` | Number of volumes and streams in the last run. |
| `conba_backup_last_success_seconds` | `conba_container`, `conba_volume` | Unix time of the last backup. |
| `conba_backup_added_bytes` | `conba_container`, `conba_volume` | Growth of the repository. |
| `conba_backup_processed_bytes` | `conba_container`, `conba_volume` | Size of the data. |

`conba_outcome` is `success`, `partial` or `failure` for a command, and `success`, `skipped`
or `failure` for targets. Dry runs send no metrics.

## Alerts

conba only sends metrics while it runs, so a query has to look back with `last_over_time`.
This rule fires when a host has made no complete backup for 26 hours:

```yaml
groups:
  - name: conba
    rules:
      - alert: BackupTooOld
        expr: >
          time() - max by (instance) (
            last_over_time(conba_command_last_success_seconds{conba_command="conba backup"}[7d])
          ) > 26 * 3600
        annotations:
          summary: "{{ $labels.instance }} has no complete backup for 26 hours"
```

Use `conba run` as the command if your hosts run that. A host that sends nothing for 7 days
drops out of the query, so handle the alert before that.

[otlp]: https://opentelemetry.io/docs/languages/sdk-configuration/otlp-exporter/
