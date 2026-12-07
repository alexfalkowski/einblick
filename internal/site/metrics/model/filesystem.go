package model

import "github.com/alexfalkowski/einblick/v2/internal/metrics/storage"

const bytesPerGibibyte = 1024 * 1024 * 1024

func filesystemPanel(filters Filters, mounts []storage.FilesystemSeries) Panel {
	labels := make([]string, len(mounts))
	utilization := make([][]storage.MetricBucket, len(mounts))
	available := make([][]storage.MetricBucket, len(mounts))
	used := make([][]storage.MetricBucket, len(mounts))
	capacity := make([][]storage.MetricBucket, len(mounts))
	for i, mount := range mounts {
		labels[i] = mount.Mountpoint
		utilization[i] = mount.Utilization
		available[i] = mount.Available
		used[i] = mount.Used
		capacity[i] = mount.Capacity
	}

	utilizationChart := Chart{Label: "metrics.filesystem_utilization", Unit: "metrics.percent", Maximum: percentScale}
	charts := []Chart{
		buildSeriesChart(filters, utilizationChart, utilization, percentScale),
		buildSeriesChart(filters, Chart{Label: "metrics.filesystem_available", Unit: "metrics.gib"}, available, 1.0/bytesPerGibibyte),
		buildSeriesChart(filters, Chart{Label: "metrics.filesystem_used", Unit: "metrics.gib"}, used, 1.0/bytesPerGibibyte),
		buildSeriesChart(filters, Chart{Label: "metrics.filesystem_capacity", Unit: "metrics.gib"}, capacity, 1.0/bytesPerGibibyte),
	}
	return Panel{
		Label: "metrics.filesystem", Charts: charts[:2], Details: charts[2:], DetailsLabel: "metrics.filesystem_details", Series: labels,
	}
}
