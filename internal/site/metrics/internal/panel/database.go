package panel

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/internal/filter"
)

func databasePanel(filters filter.Selection, client storage.ClientMetrics, label string, milliseconds float64) *Panel {
	if len(client.Operations) == 0 && client.Pool == nil {
		return nil
	}

	failures := Chart{Label: "metrics.operation_errors", Unit: "metrics.operations_per_second"}
	charts := newRequestCharts("metrics.operations", failures).withBuckets(filters, client.Operations, milliseconds)
	if client.Pool != nil {
		charts = append(charts, connectionPoolCharts(filters, label, client.Pool)...)
	}
	return &Panel{Label: label, Charts: charts}
}

func connectionPoolCharts(filters filter.Selection, label string, pool *storage.PoolMetrics) []Chart {
	open := Chart{
		Label: "metrics.open_connections", Unit: "metrics.connection_count",
		Series: []string{"metrics.pool_total", "metrics.pool_idle", "metrics.pool_in_use"},
	}
	waits := Chart{Label: "metrics.pool_waits", Unit: "metrics.waits_per_second"}
	wait := Chart{Label: "metrics.pool_average_wait", Unit: "metrics.ms"}
	last := Chart{Label: "metrics.pool_utilization", Unit: "metrics.percent", Maximum: percentScale}
	measurements, factor := pool.Utilization, float64(percentScale)
	if label == "metrics.redis" {
		last = Chart{Label: "metrics.pool_timeouts", Unit: "metrics.timeouts_per_second"}
		measurements, factor = pool.Timeouts, 1
	}
	return []Chart{
		buildSeriesChart(filters, open, [][]storage.MetricBucket{pool.Open, pool.Idle, pool.InUse}, 1),
		buildSeriesChart(filters, waits, [][]storage.MetricBucket{pool.Waits}, 1),
		buildSeriesChart(filters, wait, [][]storage.MetricBucket{pool.AverageWait}, 1),
		buildSeriesChart(filters, last, [][]storage.MetricBucket{measurements}, factor),
	}
}
