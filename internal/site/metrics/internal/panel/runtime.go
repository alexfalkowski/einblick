package panel

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/internal/filter"
	"github.com/alexfalkowski/go-service/v3/strings"
	"go.opentelemetry.io/otel/semconv/v1.45.0/goconv"
)

const bytesPerMebibyte = 1024 * 1024

var (
	goMemoryUsedName     = goconv.MemoryUsed{}.Name()
	goGoroutineCountName = goconv.GoroutineCount{}.Name()
)

func runtimePanel(filters filter.Selection, readings *storage.ServiceMetrics) Panel {
	memory := Chart{Label: "metrics.memory", Unit: "metrics.mib"}
	goroutines := Chart{Label: "metrics.goroutines", Unit: "metrics.goroutine_unit"}
	allocations := Chart{Label: "metrics.allocations", Unit: "metrics.allocations_per_second"}
	gc := Chart{Label: "metrics.allocation_throughput", Unit: "metrics.mib_per_second"}

	if readings != nil {
		runtime := readings.Runtime
		memory = buildSeriesChart(filters, memory, [][]storage.MetricBucket{runtime[goMemoryUsedName]}, 1.0/bytesPerMebibyte)
		goroutines = buildSeriesChart(filters, goroutines, [][]storage.MetricBucket{runtime[goGoroutineCountName]}, 1)
		allocations = buildSeriesChart(filters, allocations, [][]storage.MetricBucket{runtime[storage.GoMemoryAllocationsName]}, 1)
		if pauses := runtime[storage.GoGCPauseDurationName]; len(pauses) > 0 {
			gc = Chart{Label: "metrics.gc_pause", Unit: "metrics.ms"}
			gc = buildSeriesChart(filters, gc, [][]storage.MetricBucket{pauses}, millisecondsPerSecond)
		} else {
			gc = buildSeriesChart(filters, gc, [][]storage.MetricBucket{runtime[storage.GoMemoryAllocatedName]}, 1.0/bytesPerMebibyte)
		}
	}
	charts := []Chart{memory, goroutines, allocations, gc}
	for i := range charts {
		if readings == nil {
			charts[i].Start, charts[i].End = filters.StartTime, filters.EndTime
		}
		if strings.IsEmpty(filters.Instance) {
			charts[i].Hint = charts[i].Label + "_overview_hint"
		}
	}
	return Panel{Label: "metrics.runtime", Charts: charts}
}
