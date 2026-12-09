package model

import "github.com/alexfalkowski/einblick/v2/internal/metrics/storage"

func databaseClientPanel(filters Filters, label string, client storage.ClientMetrics, milliseconds float64) Panel {
	failureVolume := Chart{Label: "metrics.operation_errors", Unit: "metrics.operations_per_second"}
	panel := Panel{
		Label: label, DetailsLabel: "metrics.connection_pool",
		Charts: newRequestCharts("metrics.operations", failureVolume).withBuckets(filters, client.Operations, milliseconds),
	}
	if len(client.Connections) > 0 {
		connections := Chart{Label: "metrics.open_connections", Unit: "metrics.connection_count"}
		panel.Details = []Chart{
			buildChart(filters, connections, len(client.Connections), func(i int) (storage.MetricBucket, []Value) {
				bucket := client.Connections[i]
				return bucket, []Value{chartValue(bucket.DoubleValue)}
			}),
		}
	}
	return panel
}
