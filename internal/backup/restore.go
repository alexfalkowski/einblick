package backup

import (
	"github.com/alexfalkowski/einblick/v2/internal/duckdb"
	"github.com/alexfalkowski/einblick/v2/internal/migrate"
	"github.com/alexfalkowski/einblick/v2/internal/r2"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-signal/v2"
)

// RestoreParams holds the dependencies for startup restore.
type RestoreParams struct {
	// In lets the server module resolve the fields through go-signal.
	signal.In

	// Stores supplies snapshot discovery and downloads. Nil disables restore.
	Stores *Stores

	// Config identifies the live DuckDB path and the limits for opening a staged copy.
	Config *duckdb.Config

	// FS provides access to the live database directory for staging and installation.
	FS *os.FS

	// Migrator validates the staged snapshot's schema before installation.
	Migrator *migrate.Migrator
}

// NewRestore prepares startup recovery. Nil stores disable recovery and return nil.
func NewRestore(params RestoreParams) *Restore {
	stores := params.Stores
	if stores == nil {
		return nil
	}

	return &Restore{store: stores.discovery, cfg: params.Config, fs: params.FS, prefix: stores.prefix, migrator: params.Migrator}
}

// Restore recovers a missing DuckDB file from a completed snapshot.
type Restore struct {
	store    *r2.Store
	cfg      *duckdb.Config
	fs       *os.FS
	migrator *migrate.Migrator
	prefix   string
}

// Run restores a missing database before DuckDB opens the live file. On success
// it returns the capture time, or zero when no restore was needed or available.
func (r *Restore) Run(ctx context.Context) (_ time.Time, err error) {
	file, err := openMissingDatabase(r.fs, r.cfg.Path)
	if err != nil || file == nil {
		return time.Time{}, err
	}
	defer func() {
		err = errors.Join(err, file.clearStage(), file.close())
	}()

	latest, err := r.latest(ctx)
	if err != nil || latest.captured.IsZero() {
		return time.Time{}, err
	}

	key := r.prefix + latest.name()

	if err := r.fetch(ctx, key, latest.checksum, file); err != nil {
		return time.Time{}, errors.Prefix(key, err)
	}

	if err := r.validate(ctx, file.stagedPath()); err != nil {
		return time.Time{}, errors.Prefix(key, err)
	}

	return latest.captured, file.install(ctx)
}

func (r *Restore) validate(ctx context.Context, path string) (err error) {
	db, err := duckdb.OpenReadOnly(r.cfg, path)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, db.Close())
	}()

	return r.migrator.ValidateSnapshot(ctx, db)
}

func (r *Restore) fetch(ctx context.Context, key, checksum string, file *databaseFile) (err error) {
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

func (r *Restore) latest(ctx context.Context) (snapshot, error) {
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
