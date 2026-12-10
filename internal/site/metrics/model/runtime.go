package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v3/strings"
	"go.opentelemetry.io/otel/semconv/v1.45.0/goconv"
)

const bytesPerMebibyte = 1024 * 1024

var (
	goMemoryUsedName     = goconv.MemoryUsed{}.Name()
	goGoroutineCountName = goconv.GoroutineCount{}.Name()
	goMemoryGCGoalName   = goconv.MemoryGCGoal{}.Name()
)

func runtimePanel(filters Filters, readings *storage.ServiceMetrics) Panel {
	memory := Chart{Label: "metrics.memory", Unit: "metrics.mib"}
	goroutines := Chart{Label: "metrics.goroutines", Unit: "metrics.goroutine_unit"}
	allocations := Chart{Label: "metrics.allocations", Unit: "metrics.allocations_per_second"}
	heapGoal := Chart{Label: "metrics.heap_goal", Unit: "metrics.mib"}

	if readings != nil {
		runtime := readings.Runtime
		memory = buildSeriesChart(filters, memory, [][]storage.MetricBucket{runtime[goMemoryUsedName]}, 1.0/bytesPerMebibyte)
		goroutines = buildSeriesChart(filters, goroutines, [][]storage.MetricBucket{runtime[goGoroutineCountName]}, 1)
		allocations = buildSeriesChart(filters, allocations, [][]storage.MetricBucket{runtime[storage.GoMemoryAllocationsName]}, 1)
		heapGoal = buildSeriesChart(filters, heapGoal, [][]storage.MetricBucket{runtime[goMemoryGCGoalName]}, 1.0/bytesPerMebibyte)
	}
	charts := []Chart{memory, goroutines, allocations, heapGoal}
	for i := range charts {
		if readings == nil {
			charts[i].Start, charts[i].End = filters.StartTime, filters.EndTime
		}
		if strings.IsEmpty(filters.Instance) {
			charts[i].Hint = charts[i].Label + "_overview_hint"
		}
	}
	return Panel{Label: "metrics.runtime", Charts: charts[:2], Details: charts[2:], DetailsLabel: "metrics.runtime_details"}
}
