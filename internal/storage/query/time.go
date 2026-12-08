package query

import (
	"math/big"

	"github.com/alexfalkowski/go-service/v3/time"
)

// UnixNanoseconds converts an absolute time without UnixNano's signed overflow.
func UnixNanoseconds(value time.Time) *big.Int {
	seconds := new(big.Int).Mul(big.NewInt(value.Unix()), big.NewInt(int64(time.Second)))
	return seconds.Add(seconds, big.NewInt(int64(value.Nanosecond())))
}

// Timestamp converts an unsigned OTLP nanosecond timestamp to UTC.
func Timestamp(nanoseconds uint64) time.Time {
	seconds, fraction := SplitNanoseconds(nanoseconds)
	return time.Unix(seconds).Add(time.Duration(fraction).Duration()).UTC()
}

// SplitNanoseconds converts an unsigned OTLP nanosecond count into seconds and a fractional second.
func SplitNanoseconds(nanoseconds uint64) (int64, int32) {
	//nolint:gosec // The quotient is at most 18446744073 and the remainder is below 1e9.
	return int64(nanoseconds / uint64(time.Second)), int32(nanoseconds % uint64(time.Second))
}
