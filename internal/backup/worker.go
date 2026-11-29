package backup

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/alexfalkowski/einblick/v2/internal/duckdb"
	"github.com/alexfalkowski/einblick/v2/internal/r2"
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
	run(ctx context.Context) (publicationResult, error)
}

func newStores(lc signal.Lifecycle, cfg *Config, fs *os.FS) (*stores, error) {
	if cfg == nil {
		return nil, nil
	}

	publication, discovery, err := r2.Connect(lc, cfg.R2, fs)
	if err != nil {
		return nil, errors.Prefix("backup.r2", err)
	}
	return &stores{publication: publication, discovery: discovery, prefix: strings.TrimRight(cfg.Prefix, "/") + "/"}, nil
}

type stores struct {
	publication *r2.Store
	discovery   *r2.Store
	prefix      string
}

type workerParams struct {
	signal.In

	Config *Config
	DB     *duckdb.DB
	FS     *os.FS
	Logger *logger.Logger
	Stores *stores
}

func registerWorker(lc signal.Lifecycle, params workerParams) {
	cfg := params.Config
	if cfg == nil {
		return
	}

	prefix := params.Stores.prefix
	endpoint := strings.TrimSuffix(cfg.R2.Client.Endpoint, "/")
	destination := sha256.Sum256([]byte(strings.Concat(endpoint, "\x00", cfg.R2.Bucket, "\x00", prefix)))
	path := params.FS.Join(cfg.Workspace, "snapshots", hex.EncodeToString(destination[:]))
	work := &workspace{fs: params.FS, db: params.DB, path: path}
	backup := &service{workspace: work, publication: params.Stores.publication, discovery: params.Stores.discovery, prefix: prefix}

	worker := &worker{workspace: work, service: &loggingPublisher{publisher: backup, logger: params.Logger}}
	lc.Append(signal.Hook{
		OnStart: worker.start,
		OnStop:  worker.stop,
	})
}

type worker struct {
	service   publisher
	workspace *workspace
	cancel    context.CancelFunc
	task      *sync.Task
}

func (w *worker) start(ctx context.Context) error {
	if err := w.workspace.prepare(); err != nil {
		return errors.Prefix("backup workspace", err)
	}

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
	defer func() { err = errors.Join(err, w.workspace.root.Close()) }()
	delay := time.Duration(0)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
			result, err := w.service.run(ctx)
			if err != nil {
				delay = backupInterval
			} else {
				delay = min(backupInterval, time.Until(result.latest.Add(backupInterval.Duration())))
			}
		}
	}
}
