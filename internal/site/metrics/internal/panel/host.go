package panel

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/internal/filter"
)

func hostPanel(filters filter.Selection, host *storage.HostMetrics) Panel {
	process := Chart{Label: "metrics.process_cpu", Unit: "metrics.cores"}
	cpu := Chart{Label: "metrics.host_cpu", Unit: "metrics.percent", Maximum: percentScale}
	memory := Chart{Label: "metrics.host_memory_available", Unit: "metrics.gib"}
	network := Chart{
		Label: "metrics.network_throughput", Unit: "metrics.mib_per_second",
		Series: []string{"metrics.network_receive", "metrics.network_transmit"},
	}
	return Panel{Label: "metrics.host", Charts: []Chart{
		buildSeriesChart(filters, process, [][]storage.MetricBucket{host.ProcessCPU}, 1),
		buildSeriesChart(filters, cpu, [][]storage.MetricBucket{host.CPU}, percentScale),
		buildSeriesChart(filters, memory, [][]storage.MetricBucket{host.MemoryAvailable}, 1.0/bytesPerGibibyte),
		buildSeriesChart(filters, network, [][]storage.MetricBucket{host.NetworkReceive, host.NetworkTransmit}, 1.0/bytesPerMebibyte),
	}}
}
