package model

import (
	"maps"

	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v3/slices"
	"go.opentelemetry.io/otel/semconv/v1.43.0/goconv"
)

const bytesPerMebibyte = 1024 * 1024

var (
	goMemoryUsedName     = goconv.MemoryUsed{}.Name()
	goGoroutineCountName = goconv.GoroutineCount{}.Name()
	goMemoryGCGoalName   = goconv.MemoryGCGoal{}.Name()
)

func runtimeCharts(filters Filters, series []storage.RuntimeSeries) ([]Chart, []string) {
	instances := make(map[string]struct{})
	metrics := make(map[string]map[string][]storage.MetricBucket)
	for _, stream := range series {
		instances[stream.Instance] = struct{}{}
		if metrics[stream.Name] == nil {
			metrics[stream.Name] = make(map[string][]storage.MetricBucket)
		}
		metrics[stream.Name][stream.Instance] = stream.Buckets
	}

	ids := slices.Sorted(maps.Keys(instances))
	memory := Chart{Label: "metrics.memory", Unit: "metrics.mib"}
	goroutines := Chart{Label: "metrics.goroutines", Unit: "metrics.goroutine_unit"}
	allocations := Chart{Label: "metrics.allocations", Unit: "metrics.allocations_per_second"}
	heapGoal := Chart{Label: "metrics.heap_goal", Unit: "metrics.mib"}

	return []Chart{
		buildRuntimeChart(filters, memory, ids, metrics[goMemoryUsedName], 1.0/bytesPerMebibyte),
		buildRuntimeChart(filters, goroutines, ids, metrics[goGoroutineCountName], 1),
		buildRuntimeChart(filters, allocations, ids, metrics[storage.GoMemoryAllocationsName], 1),
		buildRuntimeChart(filters, heapGoal, ids, metrics[goMemoryGCGoalName], 1.0/bytesPerMebibyte),
	}, ids
}

func buildRuntimeChart(filters Filters, chart Chart, ids []string, streams map[string][]storage.MetricBucket, factor float64) Chart {
	var periods []storage.MetricBucket
	ordered := make([][]storage.MetricBucket, len(ids))
	for i, id := range ids {
		ordered[i] = streams[id]
		if len(periods) == 0 {
			periods = ordered[i]
		}
	}
	// The repository supplies the same bucket boundaries for every series.
	return buildChart(filters, chart, len(periods), func(i int) (storage.MetricBucket, []Value) {
		period := periods[i]
		period.Coverage = storage.NoData
		values := make([]Value, len(ordered))
		var missingSample bool
		for j, samples := range ordered {
			if len(samples) == 0 {
				continue
			}
			if samples[i].Coverage == storage.NoData {
				missingSample = true
				continue
			}
			sample := samples[i]
			values[j] = chartValue(scale(sample.DoubleValue, factor))
			values[j].Coverage = coverageLabel(sample.Coverage)
			period.Coverage = period.Coverage.Merge(sample.Coverage)
		}
		if missingSample && period.Coverage == storage.Observed {
			period.Coverage = storage.Partial
		}
		return period, values
	})
}
