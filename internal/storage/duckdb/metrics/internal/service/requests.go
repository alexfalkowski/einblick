package service

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/request"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v4/database/sql"
)

func (w *queryWindow) readRequests(rows *sql.Rows, first *servicePoint, s *storage.ServiceMetrics) (*servicePoint, error) {
	overview := request.NewOverview(w.Window)
	point := first
	for point != nil && point.sameInstrument(first) {
		key := point.seriesKey
		stream := overview.StartStream(point.firstExpectedBucket, point.lastExpectedBucket, point.status.Outcome(point.name))
		for point != nil && point.seriesKey == key {
			if point.elapsedSeconds.Valid {
				stream.AddSummary(&point.Point, point.elapsedSeconds.Float64, point.missingBaseline)
			} else {
				stream.AddPoint(&point.Point)
			}

			var err error
			point, err = nextServicePoint(rows)
			if err != nil {
				return nil, err
			}
		}
		stream.Finish()
	}

	overview.Apply(s, first.name)
	return point, nil
}
