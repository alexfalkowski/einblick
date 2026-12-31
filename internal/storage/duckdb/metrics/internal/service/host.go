package service

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/service"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v4/database/sql"
)

func (w *queryWindow) readHostReporter(rows *sql.Rows, first *servicePoint, s *storage.ServiceMetrics) (*servicePoint, error) {
	measurements := make(service.HostReporter)
	point := first
	for point != nil && point.group == first.group && point.instanceKey == first.instanceKey {
		group := instrumentGroup{values: service.NewHostAggregation(w.Window, point.measurement)}
		next, err := group.read(rows, point)
		if err != nil {
			return nil, err
		}

		measurements[point.measurement] = group.metricBuckets()
		point = next
	}

	measurements.MergeInto(s)
	return point, nil
}
