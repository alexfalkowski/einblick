package backup

import (
	"github.com/alexfalkowski/einblick/v2/internal/duckdb"
	"github.com/alexfalkowski/einblick/v2/internal/migrate"
	"github.com/alexfalkowski/einblick/v2/internal/r2"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
	"github.com/alexfalkowski/go-signal/v2"
)

type snapshotReader interface {
	snapshotStore
	Download(ctx context.Context, key string, version r2.ObjectVersion, dst io.Writer) error
}

// RegisterRestore adds the restore hook before DuckDB opens the live file.
func RegisterRestore(lc signal.Lifecycle, stores *stores, cfg *duckdb.Config, fs *os.FS, migrator *migrate.Migrator, log *logger.Logger) {
	if stores == nil {
		return
	}

	r := &recovery{store: stores.discovery, cfg: cfg, fs: fs, prefix: stores.prefix, migrator: migrator}
	logged := &loggingRecovery{recovery: r, logger: log}
	lc.Append(signal.Hook{
		OnStart: logged.restore,
	})
}

type recovery struct {
	store    snapshotReader
	cfg      *duckdb.Config
	fs       *os.FS
	migrator *migrate.Migrator
	prefix   string
}

func (r *recovery) restore(ctx context.Context) (_ snapshot, err error) {
	file, err := openMissingDatabase(r.fs, r.cfg.Path)
	if err != nil || file == nil {
		return snapshot{}, err
	}
	defer func() {
		err = errors.Join(err, file.clearStage(), file.close())
	}()

	latest, err := r.latest(ctx)
	if err != nil || latest.captured.IsZero() {
		return snapshot{}, err
	}

	key := r.prefix + latest.name()

	if err := r.fetch(ctx, key, latest.checksum, file); err != nil {
		return snapshot{}, errors.Prefix(key, err)
	}

	if err := r.validate(ctx, file.stagedPath()); err != nil {
		return snapshot{}, errors.Prefix(key, err)
	}

	return latest, file.install(ctx)
}

func (r *recovery) validate(ctx context.Context, path string) (err error) {
	db, err := duckdb.OpenReadOnly(r.cfg, path)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, db.Close())
	}()

	return r.migrator.ValidateSnapshot(ctx, db)
}

func (r *recovery) fetch(ctx context.Context, key, checksum string, file *databaseFile) (err error) {
	version, err := markedVersion(ctx, r.store, key, checksum)
	if err != nil {
		return err
	}
	if strings.IsEmpty(version.Checksum) {
		return errors.New("completed snapshot or its marker disappeared")
	}

	dst, err := file.createStage()
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, dst.Close())
	}()
	if err := r.store.Download(ctx, key, version, dst); err != nil {
		return err
	}
	return dst.Sync()
}

func (r *recovery) latest(ctx context.Context) (snapshot, error) {
	files, markers, err := listSnapshots(ctx, r.store, r.prefix)
	if err != nil {
		return snapshot{}, err
	}

	var latest snapshot
	for candidate := range markers {
		if _, ok := files[candidate]; !ok {
			continue
		}
		if candidate.captured.After(latest.captured) ||
			(candidate.captured.Equal(latest.captured) && candidate.checksum > latest.checksum) {
			latest = candidate
		}
	}
	return latest, nil
}
