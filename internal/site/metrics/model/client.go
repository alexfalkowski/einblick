package model

import "github.com/alexfalkowski/einblick/v2/internal/metrics/storage"

func clientCharts(filters Filters, client storage.ClientMetrics, milliseconds float64) []Chart {
	if len(client.Operations) == 0 && len(client.Connections) == 0 {
		return nil
	}

	traffic := Chart{Label: "metrics.operations", Unit: "metrics.operations_per_second"}
	errors := Chart{Label: "metrics.operation_errors", Unit: "metrics.operations_per_second"}
	connections := Chart{Label: "metrics.open_connections", Unit: "metrics.connection_count"}

	return []Chart{
		latencyChart(filters, client.Operations, milliseconds),
		trafficChart(filters, traffic, client.Operations),
		buildChart(filters, errors, len(client.Operations), func(i int) (storage.MetricBucket, []Value) {
			bucket, value := errorReading(&client.Operations[i])
			return bucket, []Value{chartValue(value)}
		}),
		buildChart(filters, connections, len(client.Connections), func(i int) (storage.MetricBucket, []Value) {
			bucket := client.Connections[i]
			return bucket, []Value{chartValue(bucket.DoubleValue)}
		}),
	}
}
