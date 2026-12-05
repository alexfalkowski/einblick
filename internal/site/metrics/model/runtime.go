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

func runtimePanel(filters Filters, readings *storage.ServiceMetrics) SeriesPanel {
	streams := readings.Runtime.Series
	instanceIndexes := make(map[string]int)
	for _, stream := range streams {
		instanceIndexes[stream.Instance] = 0
	}

	labels := make([]SeriesLabel, len(instanceIndexes))
	for i, id := range slices.Sorted(maps.Keys(instanceIndexes)) {
		instanceIndexes[id] = i
		labels[i] = newSeriesLabel(filters, id, readings.Instances[id])
	}
	panel := SeriesPanel{Label: "metrics.runtime", Charts: runtimeCharts(filters, streams, instanceIndexes), Series: labels}
	if readings.Runtime.HasMoreInstances {
		panel.OmittedSeriesNotice = "metrics.more_instances"
	}
	return panel
}

func runtimeCharts(filters Filters, streams []storage.RuntimeSeries, instanceIndexes map[string]int) []Chart {
	instruments := make(map[string][][]storage.MetricBucket)
	for _, stream := range streams {
		if instruments[stream.Name] == nil {
			instruments[stream.Name] = make([][]storage.MetricBucket, len(instanceIndexes))
		}
		instruments[stream.Name][instanceIndexes[stream.Instance]] = stream.Buckets
	}

	memory := Chart{Label: "metrics.memory", Unit: "metrics.mib"}
	goroutines := Chart{Label: "metrics.goroutines", Unit: "metrics.goroutine_unit"}
	allocations := Chart{Label: "metrics.allocations", Unit: "metrics.allocations_per_second"}
	heapGoal := Chart{Label: "metrics.heap_goal", Unit: "metrics.mib"}

	return []Chart{
		buildSeriesChart(filters, memory, instruments[goMemoryUsedName], 1.0/bytesPerMebibyte),
		buildSeriesChart(filters, goroutines, instruments[goGoroutineCountName], 1),
		buildSeriesChart(filters, allocations, instruments[storage.GoMemoryAllocationsName], 1),
		buildSeriesChart(filters, heapGoal, instruments[goMemoryGCGoalName], 1.0/bytesPerMebibyte),
	}
}
