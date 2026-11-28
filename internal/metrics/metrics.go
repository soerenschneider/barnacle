// Package metrics defines barnacle's Prometheus metrics and writes them to a file for node_exporter's textfile
// collector.
package metrics

import (
	"os"
	"path/filepath"

	"github.com/prometheus/client_golang/prometheus"
)

const namespace = "barnacle"

var (
	registry = newRegistry()

	TrashFiles = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "trash_files",
		Help:      "Number of files currently residing in the trash directory",
	})

	TrashBytes = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "trash_bytes",
		Help:      "Total size in bytes of the files currently residing in the trash directory",
	})

	TrashOldestFileTimestamp = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "trash_oldest_file_timestamp_seconds",
		Help:      "Timestamp of the oldest file in the trash directory, 0 if there is none",
	})

	TrashedFiles = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "trashed_files",
		Help:      "Number of files that were moved to the trash directory during the last run",
	})

	TrashPurgedFiles = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "trash_purged_files",
		Help: "Number of files that were deleted from the trash directory during the last run because they " +
			"exceeded the retention",
	})

	Errors = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "errors",
		Help:      "Number of errors that occurred during the last run",
	})

	LastRunSuccess = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "last_run_success",
		Help:      "Whether the last run finished without errors (1) or not (0)",
	})

	LastRunTimestamp = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "last_run_timestamp_seconds",
		Help:      "Timestamp of the last run",
	})
)

func newRegistry() *prometheus.Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		TrashFiles,
		TrashBytes,
		TrashOldestFileTimestamp,
		TrashedFiles,
		TrashPurgedFiles,
		Errors,
		LastRunSuccess,
		LastRunTimestamp,
	)
	return reg
}

// WriteToFile writes all metrics in Prometheus' text format to the given file, e.g. to be picked up by
// node_exporter's textfile collector. The file is written atomically.
func WriteToFile(file string) error {
	//nolint:gosec // G301: the metrics dir is shared with node_exporter, which runs as a different user
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return prometheus.WriteToTextfile(file, registry)
}
