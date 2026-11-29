package backup

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/alexfalkowski/einblick/v2/internal/duckdb"
	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/alexfalkowski/go-sync"
)

const backupInterval = 24 * time.Hour

type publisher interface {
	publishDue(ctx context.Context) (publicationResult, error)
}

type workerParams struct {
	signal.In

	Config *Config
	DB     *duckdb.DB
	FS     *os.FS
	Logger *logger.Logger
	Stores *stores
	Logs   storage.Repository
}

func registerWorker(lc signal.Lifecycle, params workerParams) {
	worker := &worker{logs: params.Logs}
	lc.Append(signal.Hook{
		OnStart: worker.start,
		OnStop:  worker.stop,
	})

	cfg := params.Config
	if cfg == nil {
		return
	}

	prefix := params.Stores.prefix
	endpoint := strings.TrimSuffix(cfg.R2.Client.Endpoint, "/")
	destination := sha256.Sum256([]byte(strings.Concat(endpoint, "\x00", cfg.R2.Bucket, "\x00", prefix)))
	path := params.FS.Join(cfg.Workspace, "snapshots", hex.EncodeToString(destination[:]))
	work := &workspace{fs: params.FS, db: params.DB, path: path}
	publication := &snapshotPublisher{
		workspace: work, publication: params.Stores.publication, discovery: params.Stores.discovery,
		prefix: prefix, logs: params.Logs,
	}
	worker.workspace = work
	worker.publisher = &loggingPublisher{publisher: publication, logger: params.Logger}
}

type worker struct {
	publisher publisher
	workspace *workspace
	cancel    context.CancelFunc
	task      *sync.Task
	logs      storage.Repository
}

func (w *worker) start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	w.cancel = cancel
	w.task = sync.Go(runCtx, w.run)
	return nil
}

func (w *worker) stop(ctx context.Context) error {
	w.cancel()
	return w.task.Await(ctx)
}

func (w *worker) run(ctx context.Context) (err error) {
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
			if w.publisher == nil {
				_, _ = w.logs.Expire(ctx, strings.Empty)
				delay = backupInterval
				continue
			}

			result, err := w.publisher.publishDue(ctx)
			if err != nil {
				delay = backupInterval
			} else {
				nextCapture := result.latestCapture.Add(backupInterval.Duration())
				delay = min(backupInterval, time.Until(nextCapture))
			}
		}
	}
}
