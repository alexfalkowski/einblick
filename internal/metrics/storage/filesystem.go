package storage

// FilesystemSeries holds measurements for a mountpoint across the selected instances.
type FilesystemSeries struct {
	// Mountpoint is the path reported by the collector.
	Mountpoint string
	// Used holds the latest occupied space in bytes in each bucket.
	Used []MetricBucket
	// Available holds the latest writable free space in bytes in each bucket.
	Available []MetricBucket
	// Capacity holds the latest total space in bytes in each bucket.
	Capacity []MetricBucket
	// Utilization holds the fraction of writable space in use in each bucket.
	Utilization []MetricBucket
}
