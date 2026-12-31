package service

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/service"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
)

const priorFilesystemFree storage.Measurement = "prior_free"

type filesystemMounts struct {
	// mounts carries the selected mounts in query order.
	mounts []*service.Filesystem
	// mountKey identifies the mount currently being read.
	mountKey int64
}

func (m *filesystemMounts) add(point *servicePoint, periods []query.ActivityBucket) {
	if point.mountKey != m.mountKey {
		m.mountKey = point.mountKey
		m.mounts = append(m.mounts, service.NewFilesystem(point.mountpoint, periods))
	}

	mount := m.mounts[len(m.mounts)-1]
	if point.measurement == priorFilesystemFree {
		mount.AddPriorFree(&point.Point, point.capacitySinceNS)
		return
	}
	mount.Add(&point.Point, point.measurement, point.mountSourceKey, point.capacitySinceNS)
}

func (m *filesystemMounts) series() []storage.FilesystemSeries {
	values := make([]storage.FilesystemSeries, len(m.mounts))
	for i, mount := range m.mounts {
		values[i] = mount.Series()
	}
	return values
}
