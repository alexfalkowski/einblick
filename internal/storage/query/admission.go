package query

import (
	"cmp"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-sync"
)

// NewAdmission shares the configured execution slots across all local queries.
func NewAdmission(cfg *Config) *Admission {
	return &Admission{config: cfg, slots: sync.NewSemaphore(cfg.Concurrency)}
}

// Admission bounds concurrent database reads independently of ingestion.
type Admission struct {
	config *Config
	slots  *sync.Semaphore
}

// Run applies a single deadline to admission and execution. It passes the
// current inclusive retention cutoff to the read after acquiring the slot.
func (a *Admission) Run(ctx context.Context, end time.Time, read func(context.Context, time.Time) error) error {
	return a.RunRetained(ctx, func(ctx context.Context, cutoff time.Time) error {
		if !end.After(cutoff) {
			return ErrExpiredRange
		}
		return read(ctx, cutoff)
	})
}

// RunRetained admits a read across local retention and supplies the cutoff at admission time.
func (a *Admission) RunRetained(ctx context.Context, read func(context.Context, time.Time) error) error {
	ctx, cancel := context.WithTimeout(ctx, a.config.Timeout)
	defer cancel()

	if err := a.slots.Acquire(ctx, 1); err != nil {
		return err
	}
	defer a.slots.Release(1)

	err := read(ctx, a.config.RetentionStart(time.Now()))
	return cmp.Or(ctx.Err(), err)
}
