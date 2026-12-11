package service

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/time"
)

type filesystemMount struct {
	mountpoint string
	buckets    []filesystemBucket
	lookback   filesystemSample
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
	if point.Bucket < 0 {
		mount.lookback.add(point)
		return
	}
	bucket := &mount.buckets[point.Bucket]
	switch point.measurement {
	case "prior_free":
		bucket.priorAvailable.update(point)
	default:
		bucket.latest.add(point)
	}
}

func (m *filesystemMounts) series(periods []query.ActivityBucket) []storage.FilesystemSeries {
	series := make([]storage.FilesystemSeries, len(m.mounts))
	for i, mount := range m.mounts {
		values := storage.FilesystemSeries{
			Mountpoint:  mount.mountpoint,
			Consumption: make([]storage.MetricBucket, len(periods)), Available: make([]storage.MetricBucket, len(periods)),
			Capacity: make([]storage.MetricBucket, len(periods)), Utilization: make([]storage.MetricBucket, len(periods)),
		}
		previous := mount.lookback
		for j, period := range periods {
			bucket := &mount.buckets[j]
			sample := &bucket.latest
			values.Available[j] = sample.available.bucket(period)
			values.Capacity[j] = sample.capacity.bucket(period)
			utilization := sample.utilization()
			values.Utilization[j] = utilization.bucket(period)
			consumption := bucket.consumption(previous)
			values.Consumption[j] = consumption.bucket(period)
			if sample.available.coverage != storage.NoData || (sample.sourceKey != 0 && sample.sourceKey != previous.sourceKey) {
				previous = *sample
			}
			if sample.available.coverage == storage.NoData && bucket.priorAvailable.coverage != storage.NoData {
				previous.available = bucket.priorAvailable
			}
		}
		series[i] = values
	}
	return series
}

type filesystemBucket struct {
	priorAvailable filesystemReading
	latest         filesystemSample
}

// All readings in a filesystemSample come from the same instance and device.
type filesystemSample struct {
	used      filesystemReading
	available filesystemReading
	capacity  filesystemReading
	sourceKey int64
}

func (b *filesystemSample) add(point *servicePoint) {
	b.sourceKey = point.mountSourceKey
	switch point.measurement {
	case "capacity":
		b.capacity.update(point)
	case "used":
		b.used.update(point)
	case "free":
		b.available.update(point)
	}
}

func (b *filesystemSample) utilization() filesystemReading {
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

func (b *filesystemBucket) consumption(previous filesystemSample) filesystemReading {
	current, prior := b.latest.available, b.priorAvailable
	if previous.sourceKey != 0 && b.latest.sourceKey != previous.sourceKey {
		return filesystemReading{}
	}
	if prior.coverage == storage.NoData {
		prior = previous.available
	}
	if current.coverage == storage.NoData || prior.coverage == storage.NoData {
		return filesystemReading{}
	}
	if previous.available.capacitySinceNS != 0 && previous.available.capacitySinceNS != current.capacitySinceNS {
		return filesystemReading{coverage: storage.Unavailable}
	}
	if !current.comparable(prior) {
		return filesystemReading{coverage: storage.Unavailable}
	}
	elapsed := float64(current.timestamp-prior.timestamp) / float64(time.Second)
	value := (*prior.value - *current.value) / elapsed
	return filesystemReading{value: &value, coverage: storage.Observed}
}

type filesystemReading struct {
	// value holds the byte count or utilization fraction when usable.
	value           *float64
	timestamp       uint64
	capacitySinceNS uint64
	coverage        storage.Coverage
}

func (r *filesystemReading) comparable(prior filesystemReading) bool {
	return r.capacitySinceNS != 0 && r.capacitySinceNS == prior.capacitySinceNS &&
		r.value != nil && prior.value != nil && r.timestamp > prior.timestamp
}

func (r *filesystemReading) update(point *servicePoint) {
	if r.coverage != storage.NoData {
		*r = filesystemReading{coverage: storage.Unavailable}
		return
	}
	value, ok := point.NumericValue()
	switch {
	case point.Stale():
		r.coverage = storage.Stale
	case point.Recorded() && ok && value >= 0:
		*r = filesystemReading{value: &value, timestamp: point.EndNS, capacitySinceNS: point.capacitySinceNS, coverage: storage.Observed}
	default:
		r.coverage = storage.Unavailable
	}
}

func (r *filesystemReading) bucket(period query.ActivityBucket) storage.MetricBucket {
	return storage.MetricBucket{StartTime: period.StartTime, EndTime: period.EndTime, DoubleValue: r.value, Coverage: r.coverage}
}
