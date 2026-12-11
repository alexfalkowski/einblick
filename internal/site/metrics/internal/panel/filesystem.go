package panel

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/internal/filter"
	"github.com/alexfalkowski/go-service/v3/time"
)

const (
	bytesPerGibibyte = 1024 * 1024 * 1024
	secondsPerHour   = float64(time.Hour / time.Second)
)

func filesystemPanel(filters filter.Selection, mounts []storage.FilesystemSeries) Panel {
	labels := make([]string, len(mounts))
	utilization := make([][]storage.MetricBucket, len(mounts))
	available := make([][]storage.MetricBucket, len(mounts))
	consumption := make([][]storage.MetricBucket, len(mounts))
	capacity := make([][]storage.MetricBucket, len(mounts))
	for i, mount := range mounts {
		labels[i] = mount.Mountpoint
		utilization[i] = mount.Utilization
		available[i] = mount.Available
		consumption[i] = mount.Consumption
		capacity[i] = mount.Capacity
	}

	utilizationChart := Chart{Label: "metrics.filesystem_utilization", Unit: "metrics.percent", Maximum: percentScale}
	consumptionChart := Chart{Label: "metrics.filesystem_consumption", Unit: "metrics.gib_per_hour"}
	charts := []Chart{
		buildSeriesChart(filters, utilizationChart, utilization, percentScale),
		buildSeriesChart(filters, Chart{Label: "metrics.filesystem_available", Unit: "metrics.gib"}, available, 1.0/bytesPerGibibyte),
		buildSeriesChart(filters, consumptionChart, consumption, secondsPerHour/bytesPerGibibyte),
		buildSeriesChart(filters, Chart{Label: "metrics.filesystem_capacity", Unit: "metrics.gib"}, capacity, 1.0/bytesPerGibibyte),
	}
	return Panel{Label: "metrics.filesystem", Charts: charts, Series: labels}
}
