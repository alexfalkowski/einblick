package service

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/series"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v4/time"
)

// FilesystemUsed identifies the bytes in use on a mount.
const FilesystemUsed storage.Measurement = "used"

// FilesystemFree identifies the bytes available on a mount.
const FilesystemFree storage.Measurement = "free"

// NewFilesystem prepares the readings of one mount across the selected periods.
func NewFilesystem(mountpoint string, periods []query.ActivityBucket) *Filesystem {
	return &Filesystem{mountpoint: mountpoint, periods: periods, buckets: make([]filesystemBucket, len(periods))}
}

// Filesystem calculates capacity, free space, utilization and consumption across reporter changes.
type Filesystem struct {
	mountpoint string
	periods    []query.ActivityBucket
	buckets    []filesystemBucket
	lookback   filesystemSample
}

// Add records one part of a collection or a lookback sample for a negative bucket.
// A nonzero source identifies one reporter and device. A zero capacitySinceNS means the capacity history is unknown.
func (f *Filesystem) Add(point *series.Point, measurement storage.Measurement, source int64, capacitySinceNS uint64) {
	sample := &f.lookback
	if point.Bucket >= 0 {
		sample = &f.buckets[point.Bucket].latest
	}
	sample.source = source
	if measurement == storage.FilesystemCapacity {
		sample.capacity.update(point, capacitySinceNS)
		return
	}
	if measurement == FilesystemUsed {
		sample.used.update(point, capacitySinceNS)
		return
	}
	if measurement == FilesystemFree {
		sample.available.update(point, capacitySinceNS)
	}
}

// AddPriorFree supplies the preceding free-space reading within a bucket for a consumption rate.
func (f *Filesystem) AddPriorFree(point *series.Point, capacitySinceNS uint64) {
	f.buckets[point.Bucket].priorAvailable.update(point, capacitySinceNS)
}

// Series returns the aligned readings for this mount.
func (f *Filesystem) Series() storage.FilesystemSeries {
	periods := f.periods
	values := storage.FilesystemSeries{
		Mountpoint:  f.mountpoint,
		Consumption: make([]storage.MetricBucket, len(periods)), Available: make([]storage.MetricBucket, len(periods)),
		Capacity: make([]storage.MetricBucket, len(periods)), Utilization: make([]storage.MetricBucket, len(periods)),
	}
	previous := f.lookback
	for i, period := range periods {
		bucket := &f.buckets[i]
		sample := &bucket.latest
		values.Available[i] = sample.available.bucket(period)
		values.Capacity[i] = sample.capacity.bucket(period)
		utilization := sample.utilization()
		values.Utilization[i] = utilization.bucket(period)
		consumption := bucket.consumption(previous)
		values.Consumption[i] = consumption.bucket(period)

		hasFreeReading := sample.available.coverage != storage.NoData
		sourceChanged := sample.source != 0 && sample.source != previous.source
		if hasFreeReading || sourceChanged {
			previous = *sample
		}
		if !hasFreeReading && bucket.priorAvailable.coverage != storage.NoData {
			previous.available = bucket.priorAvailable
		}
	}
	return values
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
	source    int64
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
	if previous.source != 0 && b.latest.source != previous.source {
		return filesystemReading{}
	}
	if prior.coverage == storage.NoData {
		prior = previous.available
	}
	if current.coverage == storage.NoData || prior.coverage == storage.NoData {
		return filesystemReading{}
	}
	previousCapacitySinceNS := previous.available.capacitySinceNS
	if previousCapacitySinceNS != 0 && previousCapacitySinceNS != current.capacitySinceNS {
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
	sameCapacity := r.capacitySinceNS != 0 && r.capacitySinceNS == prior.capacitySinceNS
	hasValues := r.value != nil && prior.value != nil
	return sameCapacity && hasValues && r.timestamp > prior.timestamp
}

func (r *filesystemReading) update(point *series.Point, capacitySinceNS uint64) {
	if r.coverage != storage.NoData {
		*r = filesystemReading{coverage: storage.Unavailable}
		return
	}
	value, ok := point.NumericValue()
	validBytes := ok && value >= 0
	switch {
	case point.Stale():
		r.coverage = storage.Stale
	case point.Recorded() && validBytes:
		*r = filesystemReading{value: &value, timestamp: point.EndNS, capacitySinceNS: capacitySinceNS, coverage: storage.Observed}
	default:
		r.coverage = storage.Unavailable
	}
}

func (r *filesystemReading) bucket(period query.ActivityBucket) storage.MetricBucket {
	return storage.MetricBucket{StartTime: period.StartTime, EndTime: period.EndTime, DoubleValue: r.value, Coverage: r.coverage}
}
