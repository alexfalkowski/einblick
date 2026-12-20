package request

import "github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/metrics/internal/series"

// Stream accepts either chronological points or precomputed histogram buckets
// for one outcome. Call Finish after the last reading.
type Stream struct {
	overview *Overview
	previous *series.Point
	traffic  series.Bucket
	latency  series.Bucket
	outcome  Outcome
}

// AddPoint accepts an optional lookback point followed by in-range readings.
func (s *Stream) AddPoint(point *series.Point) {
	// AddPoint flushes the previous bucket, so capture its outcome rate first.
	if point.Bucket >= 0 && point.Bucket != s.traffic.Index() {
		s.recordRate()
	}
	s.traffic.AddPoint(point, s.previous, s.overview.traffic)
	s.latency.AddPoint(point, s.previous, s.overview.latency)
	s.previous = point
}

// AddSummary accepts a histogram already reduced to one bucket by DuckDB.
func (s *Stream) AddSummary(point *series.Point, seconds float64, missingBaseline bool) {
	s.overview.latency.AddDistribution(point, missingBaseline)
	if rate, observed := s.overview.traffic.AddHistogramRate(point, seconds, missingBaseline); observed {
		s.overview.buckets[point.Bucket].addRate(s.outcome, rate)
	}
}

// Finish contributes the last open bucket. Summaries were already applied in full.
func (s *Stream) Finish() {
	if s.previous == nil {
		return
	}
	s.recordRate()
	s.traffic.AddTo(s.overview.traffic)
	s.latency.AddTo(s.overview.latency)
}

func (s *Stream) recordRate() {
	if rate, observed := s.traffic.Rate(); observed {
		s.overview.buckets[s.traffic.Index()].addRate(s.outcome, rate)
	}
}
