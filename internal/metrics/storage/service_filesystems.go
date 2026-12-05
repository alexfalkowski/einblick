package storage

import "github.com/alexfalkowski/einblick/v2/internal/database/query"

// FilesystemMetrics contains the selected filesystem mount series for a service.
type FilesystemMetrics struct {
	// Series contains readings for each selected instance and mountpoint.
	Series []FilesystemSeries
	// HasMoreMounts reports whether the query omitted additional mount series.
	HasMoreMounts bool
}

// FilesystemSeries holds measurements for a mount as seen by one service instance.
type FilesystemSeries struct {
	// Instance is the original service.instance.id, which can be empty.
	Instance string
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

type filesystemMount struct {
	// instance identifies the reporting process.
	instance string
	// mountpoint identifies the directory seen by that process.
	mountpoint string
	// buckets contain the readings for this mount.
	buckets []filesystemBucket
}

type filesystemMounts struct {
	// instance holds the label sent on the first row of the current instance.
	instance string
	// mounts carries the selected mounts in query order.
	mounts []filesystemMount
	// instanceKey identifies the instance currently being read.
	instanceKey int64
	// mountKey identifies the mount currently being read.
	mountKey int64
	// hasMoreMounts reports whether the query omitted additional mount series.
	hasMoreMounts bool
}

func (m *filesystemMounts) add(point *servicePoint, periodCount int) {
	if point.instanceKey != m.instanceKey {
		m.instanceKey, m.instance = point.instanceKey, point.instance
	}
	if point.mountKey != m.mountKey {
		m.mountKey, m.hasMoreMounts = point.mountKey, point.hasMoreMounts
		m.mounts = append(m.mounts, filesystemMount{
			instance: m.instance, mountpoint: point.mountpoint, buckets: make([]filesystemBucket, periodCount),
		})
	}

	mount := &m.mounts[len(m.mounts)-1]
	mount.buckets[point.bucket].add(point)
}

func (m *filesystemMounts) series(periods []query.ActivityBucket) FilesystemMetrics {
	series := make([]FilesystemSeries, len(m.mounts))
	for i, mount := range m.mounts {
		values := FilesystemSeries{
			Instance: mount.instance, Mountpoint: mount.mountpoint,
			Used: make([]MetricBucket, len(periods)), Available: make([]MetricBucket, len(periods)),
			Capacity: make([]MetricBucket, len(periods)), Utilization: make([]MetricBucket, len(periods)),
		}
		for j, period := range periods {
			bucket := &mount.buckets[j]
			values.Used[j] = bucket.used.reading.bucket(period)
			values.Available[j] = bucket.available.reading.bucket(period)
			values.Capacity[j] = bucket.capacity.reading.bucket(period)
			values.Utilization[j] = bucket.utilization().bucket(period)
		}
		series[i] = values
	}
	return FilesystemMetrics{Series: series, HasMoreMounts: m.hasMoreMounts}
}

type filesystemBucket struct {
	// used holds the latest used-space sample.
	used filesystemSample
	// available holds the latest free-space sample.
	available filesystemSample
	// capacity holds the latest total-space sample.
	capacity filesystemSample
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
	used, available := b.used.reading, b.available.reading
	if used.coverage == NoData && available.coverage == NoData {
		return filesystemReading{}
	}
	sameSample := b.used.timestamp == b.available.timestamp && b.used.deviceKey == b.available.deviceKey
	if !sameSample || used.value == nil || available.value == nil {
		return filesystemReading{coverage: Unavailable}
	}
	total := *used.value + *available.value
	if total == 0 {
		return filesystemReading{coverage: Unavailable}
	}
	value := *used.value / total
	return filesystemReading{value: &value, coverage: Observed}
}

type filesystemSample struct {
	// reading records the value and its coverage.
	reading filesystemReading
	// deviceKey identifies the source for matching measurements.
	deviceKey int64
	// timestamp is the sample's collection time in nanoseconds.
	timestamp uint64
}

func (s *filesystemSample) update(point *servicePoint) {
	if point.endNS < s.timestamp {
		return
	}
	if point.endNS == s.timestamp && s.reading.coverage != NoData {
		s.reading = filesystemReading{coverage: Unavailable}
		return
	}

	reading := filesystemReading{coverage: Unavailable}
	value, ok := numericValue(point.number)
	switch {
	case point.stale():
		reading.coverage = Stale
	case point.recorded() && ok && value >= 0:
		reading = filesystemReading{value: &value, coverage: Observed}
	}
	*s = filesystemSample{reading: reading, timestamp: point.endNS, deviceKey: point.deviceKey}
}

type filesystemReading struct {
	// value holds the byte count or utilization fraction when usable.
	value *float64
	// coverage describes the state of the measurement.
	coverage Coverage
}

func (r filesystemReading) bucket(period query.ActivityBucket) MetricBucket {
	return MetricBucket{StartTime: period.StartTime, EndTime: period.EndTime, DoubleValue: r.value, Coverage: r.coverage}
}
