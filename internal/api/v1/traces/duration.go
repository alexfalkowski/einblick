package traces

import (
	"math"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/time"
	"google.golang.org/protobuf/types/known/durationpb"
)

const nanosPerSecond = uint64(time.Second)

func minimumNanoseconds(duration *durationpb.Duration) (uint64, error) {
	if duration == nil {
		return 0, nil
	}

	if err := duration.CheckValid(); err != nil {
		return 0, query.ErrInvalidQuery
	}

	secondPart, nanoPart := duration.GetSeconds(), duration.GetNanos()
	if secondPart < 0 || nanoPart < 0 {
		return 0, query.ErrInvalidQuery
	}

	seconds, nanos := uint64(secondPart), uint64(nanoPart)
	if seconds > (math.MaxUint64-nanos)/nanosPerSecond {
		return 0, query.ErrInvalidQuery
	}

	return seconds*nanosPerSecond + nanos, nil
}

func spanDuration(nanos uint64) *durationpb.Duration {
	seconds, fraction := query.SplitNanoseconds(nanos)
	return &durationpb.Duration{Seconds: seconds, Nanos: fraction}
}
