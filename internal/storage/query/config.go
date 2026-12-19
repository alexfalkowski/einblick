package query

import (
	"math/big"

	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/time"
)

const timestampBits = 64

// ErrInvalidQuery identifies invalid filters, bounds or pagination tokens.
var ErrInvalidQuery = errors.New("query: invalid query")

// ErrTimeBounds identifies search dates outside the supported OTLP timestamp range.
var ErrTimeBounds = errors.New("query: dates outside the supported range")

// ErrTimeOrder identifies a search end time at or before its start time.
var ErrTimeOrder = errors.New("query: end time must be after start time")

// ErrTimeRangeTooWide identifies a search interval longer than the configured maximum.
var ErrTimeRangeTooWide = errors.New("query: search interval exceeds the configured maximum")

// ErrExpiredRange identifies a search entirely outside the local retention window.
var ErrExpiredRange = errors.New("query: search interval has expired")

// Config bounds local queries and controls how long telemetry is retained.
type Config struct {
	// Concurrency is the required positive limit on active reads across all signals.
	Concurrency int64 `yaml:"concurrency" json:"concurrency" toml:"concurrency" validate:"gt=0"`

	// MaxResults is the default and maximum result limit for paginated queries.
	MaxResults int `yaml:"max_results" json:"max_results" toml:"max_results" validate:"gt=0,lt=9223372036854775807"`

	// MaxRange is the maximum absolute event-time interval per query.
	MaxRange time.Duration `yaml:"max_range,omitempty" json:"max_range,omitempty" toml:"max_range,omitempty" validate:"gt=0"`

	// Timeout bounds queueing and database work together.
	Timeout time.Duration `yaml:"timeout,omitempty" json:"timeout,omitempty" toml:"timeout,omitempty" validate:"gt=0"`

	// Retention is the local event-time window. Zero uses seven days.
	Retention time.Duration `yaml:"retention,omitempty" json:"retention,omitempty" toml:"retention,omitempty" validate:"omitempty,gt=0"`
}

// RetentionStart returns the inclusive event-time cutoff at now.
func (c *Config) RetentionStart(now time.Time) time.Time {
	start := now.Add(-c.retention().Duration()).UTC()
	epoch := time.Unix(0).UTC()
	if start.Before(epoch) {
		return epoch
	}
	return start
}

// RecentRange is the longest rolling search available in the retained window.
func (c *Config) RecentRange() time.Duration {
	return min(c.MaxRange, c.retention())
}

// ValidateRange checks inclusive start and exclusive end against the OTLP range and the configured maximum.
func (c *Config) ValidateRange(startTime, endTime time.Time) error {
	start, end := UnixNanoseconds(startTime), UnixNanoseconds(endTime)
	if start.Sign() < 0 || start.BitLen() > timestampBits || end.Cmp(new(big.Int).Lsh(big.NewInt(1), timestampBits)) > 0 {
		return errors.Join(ErrInvalidQuery, ErrTimeBounds)
	}

	if end.Cmp(start) <= 0 {
		return errors.Join(ErrInvalidQuery, ErrTimeOrder)
	}

	if new(big.Int).Sub(end, start).Cmp(big.NewInt(int64(c.MaxRange))) > 0 {
		return errors.Join(ErrInvalidQuery, ErrTimeRangeTooWide)
	}

	return nil
}

func (c *Config) retention() time.Duration {
	if c.Retention == 0 {
		return 7 * 24 * time.Hour
	}
	return c.Retention
}
