package model

import "github.com/alexfalkowski/einblick/v2/internal/metrics/storage"

const bytesPerGibibyte = 1024 * 1024 * 1024

func filesystemPanel(filters Filters, mounts []storage.FilesystemSeries) SeriesPanel {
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

	charts := []Chart{
		buildSeriesChart(filters, Chart{Label: "metrics.filesystem_utilization", Unit: "metrics.percent"}, utilization, percentScale),
		buildSeriesChart(filters, Chart{Label: "metrics.filesystem_available", Unit: "metrics.gib"}, available, 1.0/bytesPerGibibyte),
		buildSeriesChart(filters, Chart{Label: "metrics.filesystem_used", Unit: "metrics.gib"}, used, 1.0/bytesPerGibibyte),
		buildSeriesChart(filters, Chart{Label: "metrics.filesystem_capacity", Unit: "metrics.gib"}, capacity, 1.0/bytesPerGibibyte),
	}
	return SeriesPanel{Label: "metrics.filesystem", Charts: charts, Series: labels}
}
