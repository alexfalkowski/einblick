package backup

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/alexfalkowski/einblick/v2/internal/backup/telemetry"
	"github.com/alexfalkowski/einblick/v2/internal/duckdb"
	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/alexfalkowski/go-sync"
)

const backupInterval = 24 * time.Hour

// WorkerParams holds the dependencies for scheduled snapshots and log expiration.
type WorkerParams struct {
	// In lets the server module resolve the fields through go-signal.
	signal.In

	// Config selects the backup destination and staging directory. Nil enables local expiration only.
	Config *Config

	// Stores supplies publication and discovery for Config. Use NewStores to create it.
	Stores *Stores

	// DB creates a consistent copy of the live database for publication.
	DB *duckdb.DB

	// FS provides access to the snapshot staging directory.
	FS *os.FS

	// Logs expires records from the live database.
	Logs storage.Repository

	// Logger records snapshot publication outcomes.
	Logger *logger.Logger
}

// NewWorker prepares a worker for one service run. Start it after DuckDB startup and migrations.
// With a nil Config field, the worker runs local expiration only.
func NewWorker(params WorkerParams) *Worker {
	worker := &Worker{logs: params.Logs}
	cfg := params.Config
	if cfg == nil {
		return worker
	}

	stores := params.Stores
	prefix := stores.prefix
	endpoint := strings.TrimSuffix(cfg.R2.Client.Endpoint, "/")
	destination := sha256.Sum256([]byte(strings.Concat(endpoint, "\x00", cfg.R2.Bucket, "\x00", prefix)))
	path := params.FS.Join(cfg.Workspace, "snapshots", hex.EncodeToString(destination[:]))
	work := &workspace{fs: params.FS, db: params.DB, path: path}
	publication := &snapshotPublisher{
		workspace: work, publication: stores.publication, discovery: stores.discovery,
		prefix: prefix, logs: params.Logs,
	}
	worker.workspace = work
	publicationLog := telemetry.NewPublicationLogger(params.Logger)
	worker.publishDue = func(ctx context.Context) (publicationResult, error) {
		result, err := publication.publishDue(ctx)
		publicationLog.Log(ctx, result.latestCapture, result.discoveryComplete, result.expirationErr, err)
		return result, err
	}
	return worker
}

// Worker owns scheduled snapshot publication and log expiration.
type Worker struct {
	publishDue func(context.Context) (publicationResult, error)
	workspace  *workspace
	cancel     context.CancelFunc
	task       *sync.Task
	logs       storage.Repository
}

// Start launches background work that runs until Stop is called.
func (w *Worker) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	w.cancel = cancel
	w.task = sync.Go(runCtx, w.run)
	return nil
}

// Stop cancels a started worker and waits for it to release staging resources.
// Call Stop before closing the live database.
func (w *Worker) Stop(ctx context.Context) error {
	w.cancel()
	return w.task.Await(ctx)
}

func (w *Worker) run(ctx context.Context) (err error) {
	defer func() {
		if w.workspace != nil && w.workspace.root != nil {
			err = errors.Join(err, w.workspace.root.Close())
		}
	}()
	delay := time.Duration(0)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
			if w.publishDue == nil {
				_, _ = w.logs.Expire(ctx, strings.Empty)
				delay = backupInterval
				continue
			}

			result, err := w.publishDue(ctx)
			if err != nil {
				delay = backupInterval
			} else {
				nextCapture := result.latestCapture.Add(backupInterval.Duration())
				delay = min(backupInterval, time.Until(nextCapture))
			}
		}
	}
}
