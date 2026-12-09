# Monitoring

barnacle writes its metrics to `metrics_file` (default `/var/lib/node_exporter/barnacle.prom`) after every run.
Point node_exporter's `--collector.textfile.directory` at that directory and the metrics show up as part of the
node_exporter target.

| File               | Contents                                     |
|--------------------|----------------------------------------------|
| `dashboard.json`   | Grafana dashboard (import via Dashboards → New → Import) |
| `alerts.yaml`      | Prometheus alerting rules                    |
| `alerts_test.yaml` | Unit tests: `promtool test rules alerts_test.yaml` |

Adjust two values in `alerts.yaml` to your setup:

- **6h** run staleness: a few times your run interval.
- **90d** trash retention: must match `trash_retention_days`. The dashboard's retention thresholds also assume 90d.
