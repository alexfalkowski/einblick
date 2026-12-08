package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
)

type filesystemMount struct {
	mountpoint string
	buckets    []filesystemBucket
}

type filesystemMounts struct {
	// mounts carries the selected mounts in query order.
	mounts []filesystemMount
	// mountKey identifies the mount currently being read.
	mountKey int64
}

func (m *filesystemMounts) add(point *servicePoint, periodCount int) {
	if point.mountKey != m.mountKey {
		m.mountKey = point.mountKey
		m.mounts = append(m.mounts, filesystemMount{
			mountpoint: point.mountpoint, buckets: make([]filesystemBucket, periodCount),
		})
	}

	mount := &m.mounts[len(m.mounts)-1]
	mount.buckets[point.bucket].add(point)
}

func (m *filesystemMounts) series(periods []query.ActivityBucket) []storage.FilesystemSeries {
	series := make([]storage.FilesystemSeries, len(m.mounts))
	for i, mount := range m.mounts {
		values := storage.FilesystemSeries{
			Mountpoint: mount.mountpoint,
			Used:       make([]storage.MetricBucket, len(periods)), Available: make([]storage.MetricBucket, len(periods)),
			Capacity: make([]storage.MetricBucket, len(periods)), Utilization: make([]storage.MetricBucket, len(periods)),
		}
		for j, period := range periods {
			bucket := &mount.buckets[j]
			values.Used[j] = bucket.used.bucket(period)
			values.Available[j] = bucket.available.bucket(period)
			values.Capacity[j] = bucket.capacity.bucket(period)
			utilization := bucket.utilization()
			values.Utilization[j] = utilization.bucket(period)
		}
		series[i] = values
	}
	return series
}

// All readings in a filesystemBucket come from the same instance and device.
type filesystemBucket struct {
	used      filesystemReading
	available filesystemReading
	capacity  filesystemReading
}

func (b *filesystemBucket) add(point *servicePoint) {
	switch point.filesystemMeasurement {
	case "capacity":
		b.capacity.update(point)
	case "used":
		b.used.update(point)
	case "free":
		b.available.update(point)
	}
}

func (b *filesystemBucket) utilization() filesystemReading {
	used, available := b.used, b.available
	if used.coverage == storage.NoData && available.coverage == storage.NoData {
		return filesystemReading{}
	}
	if used.value == nil || available.value == nil {
		return filesystemReading{coverage: storage.Unavailable}
	}
	total := *used.value + *available.value
	if total == 0 {
		return filesystemReading{coverage: storage.Unavailable}
	}
	value := *used.value / total
	return filesystemReading{value: &value, coverage: storage.Observed}
}

type filesystemReading struct {
	// value holds the byte count or utilization fraction when usable.
	value    *float64
	coverage storage.Coverage
}

func (r *filesystemReading) update(point *servicePoint) {
	if r.coverage != storage.NoData {
		*r = filesystemReading{coverage: storage.Unavailable}
		return
	}
	value, ok := numericValue(point.number)
	switch {
	case point.stale():
		r.coverage = storage.Stale
	case point.recorded() && ok && value >= 0:
		*r = filesystemReading{value: &value, coverage: storage.Observed}
	default:
		r.coverage = storage.Unavailable
	}
}

func (r *filesystemReading) bucket(period query.ActivityBucket) storage.MetricBucket {
	return storage.MetricBucket{StartTime: period.StartTime, EndTime: period.EndTime, DoubleValue: r.value, Coverage: r.coverage}
}
