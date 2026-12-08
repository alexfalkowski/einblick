package backup

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/migrate"
	"github.com/alexfalkowski/einblick/v2/internal/database/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/r2"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/compress/stream"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/alexfalkowski/go-sync"
)

// RestoreSnapshot runs startup recovery with the configured timeout before the live
// DuckDB pool opens. A nil restore skips recovery.
func RestoreSnapshot(restore *Restore, cfg *Config) error {
	if restore == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.GetRestoreTimeout())
	defer cancel()

	_, err := restore.Run(ctx)
	return errors.Prefix("DuckDB restore failed", err)
}

// NewRestore adds startup diagnostics to snapshot recovery. A nil snapshot restore
// disables the startup hook. A nil logger disables diagnostics.
func NewRestore(snapshots *SnapshotRestore, log *logger.Logger) *Restore {
	if snapshots == nil {
		return nil
	}
	return &Restore{snapshots: snapshots, logger: log}
}

// Restore recovers a missing DuckDB file and reports the startup outcome.
type Restore struct {
	snapshots *SnapshotRestore
	logger    *logger.Logger
}

// SnapshotRestoreParams supplies the backup source and local recovery dependencies.
type SnapshotRestoreParams struct {
	// In marks the fields as constructor dependencies for go-signal.
	signal.In

	// Stores supplies the R2 discovery connection. A nil value disables recovery.
	Stores *Stores
	// Config identifies the live DuckDB file.
	Config *sql.Config
	// FS opens the recovery target and installs the validated database.
	FS *os.FS
	// Migrator checks the recovered database schema.
	Migrator migrate.Migrator
	// Compressors supplies the decoder identified by the verified R2 snapshot's suffix.
	Compressors *stream.Map
}

// NewSnapshotRestore prepares recovery using the discovery connection in params.Stores.
// Nil stores disable recovery. The live database is opened separately after Run.
func NewSnapshotRestore(params SnapshotRestoreParams) *SnapshotRestore {
	if params.Stores == nil {
		return nil
	}
	return &SnapshotRestore{
		stores:      params.Stores,
		cfg:         params.Config,
		fs:          params.FS,
		migrator:    params.Migrator,
		compressors: params.Compressors,
	}
}

// SnapshotRestore verifies a completed snapshot and installs it at the missing database's path.
type SnapshotRestore struct {
	migrator    migrate.Migrator
	compressors *stream.Map
	stores      *Stores
	cfg         *sql.Config
	fs          *os.FS
}

// RestoreOutcome describes a successful startup recovery check.
// A zero outcome means the local database already exists.
type RestoreOutcome struct {
	// CapturedAt is the capture time of the installed snapshot, when present.
	CapturedAt time.Time
	// NoCompletedSnapshot means discovery succeeded and found no completed snapshot.
	NoCompletedSnapshot bool
}

// Run restores the latest completed snapshot before DuckDB opens the live database.
func (r *SnapshotRestore) Run(ctx context.Context) (_ RestoreOutcome, err error) {
	target, err := OpenRestoreTarget(r.fs, r.cfg.Path)
	if err != nil || target == nil {
		return RestoreOutcome{}, err
	}
	defer func() {
		err = errors.Join(err, target.Close())
	}()

	latest, err := r.latest(ctx)
	if err != nil {
		return RestoreOutcome{}, err
	}
	if latest.captured.IsZero() {
		return RestoreOutcome{NoCompletedSnapshot: true}, nil
	}

	key := r.stores.prefix + latest.Name()

	if err := r.fetch(ctx, latest, target); err != nil {
		return RestoreOutcome{}, errors.Prefix(key, err)
	}

	if err := r.validate(ctx, target.stagedPath()); err != nil {
		return RestoreOutcome{}, errors.Prefix(key, err)
	}

	return RestoreOutcome{CapturedAt: latest.captured}, target.install(ctx)
}

func (r *SnapshotRestore) validate(ctx context.Context, path string) (err error) {
	db, err := sql.OpenReadOnly(r.cfg, path)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, db.Close())
	}()

	return r.migrator.ValidateSnapshot(ctx, db)
}

func (r *SnapshotRestore) fetch(ctx context.Context, snapshot Snapshot, target *RestoreTarget) (err error) {
	key := r.stores.prefix + snapshot.Name()
	version, err := markedVersion(ctx, r.stores.discovery, key, snapshot.checksum)
	if err != nil {
		return err
	}
	if strings.IsEmpty(version.Checksum) {
		return errors.New("completed snapshot or its marker disappeared")
	}

	dst, err := target.createStage()
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, dst.Close())
	}()

	if err := r.download(ctx, key, version, snapshot.compressor, dst); err != nil {
		return err
	}

	return dst.Sync()
}

func (r *SnapshotRestore) download(ctx context.Context, key string, version r2.ObjectVersion, compressor string, dst io.Writer) error {
	codec := r.compressors.Get(compressor)
	src, sink := io.Pipe()
	var transfer sync.ErrorGroup
	transfer.Go(func() error {
		err := r.stores.discovery.Download(ctx, key, version, sink)
		_ = sink.CloseWithError(err)
		return err
	})

	err := errors.Prefix("decompress snapshot", codec.Decompress(ctx, dst, src))
	_ = src.CloseWithError(err)
	return errors.Join(err, transfer.Wait())
}

func (r *SnapshotRestore) latest(ctx context.Context) (Snapshot, error) {
	files, markers, err := listSnapshots(ctx, r.stores.discovery, r.stores.prefix)
	if err != nil {
		return Snapshot{}, err
	}

	var latest Snapshot
	for candidate := range markers {
		if _, ok := files[candidate]; !ok {
			continue
		}
		if candidate.captured.After(latest.captured) ||
			(candidate.captured.Equal(latest.captured) && candidate.Name() > latest.Name()) {
			latest = candidate
		}
	}
	return latest, nil
}
