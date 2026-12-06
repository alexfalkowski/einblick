package backup

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/retry"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-sync"
)

const backupInterval = 24 * time.Hour

// NewWorker prepares a worker for one service run. Start it after DuckDB startup and migrations.
// Pass the value from NewRetention and a nil publisher to schedule local expiration only.
func NewWorker(r *Retention, publisher *Publisher, cfg *Config) *Worker {
	return &Worker{retention: r, publisher: publisher, retryDelay: cfg.GetRetryDelay()}
}

// Worker owns scheduled snapshot publication and local expiration.
type Worker struct {
	publisher *Publisher
	cancel    context.CancelFunc
	task      *sync.Task
	retention *Retention

	// retryDelay is the initial backoff and the pause after staged recovery
	// when a fresh capture is already due.
	retryDelay time.Duration
}

// Start launches background work that runs until Stop is called.
func (w *Worker) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	w.cancel = cancel
	w.task = sync.Go(runCtx, w.Run)
	return nil
}

// Stop cancels a started worker and waits for it to release staging resources.
// Call Stop before closing the live database.
func (w *Worker) Stop(ctx context.Context) error {
	w.cancel()
	return w.task.Await(ctx)
}

// Run performs scheduled work until ctx is canceled and releases the publisher on exit.
// Call Run directly for a blocking worker, or use Start and Stop to manage it in the background.
func (w *Worker) Run(ctx context.Context) (err error) {
	if w.publisher != nil {
		defer func() {
			err = errors.Join(err, w.publisher.Close())
		}()
	}

	delay := time.Duration(0)
	var failures uint64
	backoff := retry.WithCappedDuration(maxBackupRetryDelay, retry.NewBackoff("exponential", w.retryDelay))
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
			if w.publisher == nil {
				w.retention.Expire(ctx, strings.Empty)
				delay = backupInterval
				continue
			}

			captured, err := w.publisher.PublishDue(ctx)
			if err != nil {
				wait, _ := backoff(failures)
				delay = time.Duration(wait)
				failures++
				continue
			}

			failures = 0
			nextCapture := captured.Add(backupInterval.Duration())
			delay = min(backupInterval, time.Until(nextCapture))
			if delay <= 0 {
				// Leave a gap before capturing again after verifying an overdue staged copy.
				delay = w.retryDelay
			}
		}
	}
}
