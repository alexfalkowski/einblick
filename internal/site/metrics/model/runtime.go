package model

import (
	"maps"

	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v3/slices"
	"go.opentelemetry.io/otel/semconv/v1.45.0/goconv"
)

const bytesPerMebibyte = 1024 * 1024

var (
	goMemoryUsedName     = goconv.MemoryUsed{}.Name()
	goGoroutineCountName = goconv.GoroutineCount{}.Name()
	goMemoryGCGoalName   = goconv.MemoryGCGoal{}.Name()
)

func runtimePanel(filters Filters, readings storage.InstanceSeries[storage.RuntimeSeries]) SeriesPanel {
	instances := make(map[string]struct{})
	metrics := make(map[string]map[string][]storage.MetricBucket)
	for _, stream := range readings.Series {
		instances[stream.Instance] = struct{}{}
		if metrics[stream.Name] == nil {
			metrics[stream.Name] = make(map[string][]storage.MetricBucket)
		}
		metrics[stream.Name][stream.Instance] = stream.Buckets
	}

	ids := slices.Sorted(maps.Keys(instances))
	labels := make([]SeriesLabel, len(ids))
	for i, id := range ids {
		labels[i] = SeriesLabel{Instance: id}
	}
	memory := Chart{Label: "metrics.memory", Unit: "metrics.mib"}
	goroutines := Chart{Label: "metrics.goroutines", Unit: "metrics.goroutine_unit"}
	allocations := Chart{Label: "metrics.allocations", Unit: "metrics.allocations_per_second"}
	heapGoal := Chart{Label: "metrics.heap_goal", Unit: "metrics.mib"}

	charts := []Chart{
		buildRuntimeChart(filters, memory, ids, metrics[goMemoryUsedName], 1.0/bytesPerMebibyte),
		buildRuntimeChart(filters, goroutines, ids, metrics[goGoroutineCountName], 1),
		buildRuntimeChart(filters, allocations, ids, metrics[storage.GoMemoryAllocationsName], 1),
		buildRuntimeChart(filters, heapGoal, ids, metrics[goMemoryGCGoalName], 1.0/bytesPerMebibyte),
	}
	panel := SeriesPanel{Label: "metrics.runtime", Charts: charts, Series: labels}
	if readings.HasMoreInstances {
		panel.OmittedSeriesNotice = "metrics.more_instances"
	}
	return panel
}

func buildRuntimeChart(filters Filters, chart Chart, ids []string, streams map[string][]storage.MetricBucket, factor float64) Chart {
	ordered := make([][]storage.MetricBucket, len(ids))
	for i, id := range ids {
		ordered[i] = streams[id]
	}
	return buildSeriesChart(filters, chart, ordered, factor)
}
