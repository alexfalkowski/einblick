package storage

// Coverage describes how much observed data contributes a usable value.
type Coverage int

// NoData means the bucket contains no observations.
const NoData Coverage = 0

// Observed means the bucket has a usable value with no known omissions.
const Observed Coverage = 1

// Partial means the bucket has a usable value with known omissions.
const Partial Coverage = 2

// Unavailable means observations could not produce a usable value.
const Unavailable Coverage = 3

// Stale means that the observations explicitly marked the value as missing.
const Stale Coverage = 4

// HasValue reports whether the bucket contains a usable observation.
func (c Coverage) HasValue() bool {
	return c == Observed || c == Partial
}

// Merge combines coverage within a bucket. A partial result requires at least one usable reading.
func (c Coverage) Merge(other Coverage) Coverage {
	switch {
	case c == NoData:
		return other
	case other == NoData || c == other:
		return c
	case c.HasValue() || other.HasValue():
		return Partial
	default:
		return Unavailable
	}
}
