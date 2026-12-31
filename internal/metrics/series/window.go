package series

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v4/time"
)

// Window bounds bucketed results while retaining earlier points for rate calculations.
type Window struct {
	// Cutoff is the earliest retained time, including lookback.
	Cutoff time.Time
	// Activity holds the aligned periods and their full interval.
	Activity *query.Activity
}

// NewWindow clips the range to retention and aligns buckets to at least the
// supplied reporting interval. Zero keeps the standard range resolution.
func NewWindow(start, end, cutoff time.Time, interval time.Duration) *Window {
	if cutoff.After(start) {
		start = cutoff
	}
	return &Window{Cutoff: cutoff, Activity: query.NewActivity(start, end, interval)}
}

// Periods returns the aligned buckets in chronological order.
func (w *Window) Periods() []query.ActivityBucket {
	return w.Activity.Buckets
}

// CutoffNS returns the retention cutoff in Unix nanoseconds.
func (w *Window) CutoffNS() uint64 {
	return query.UnixNanoseconds(w.Cutoff).Uint64()
}
