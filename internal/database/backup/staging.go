package backup

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Pending returns a staged snapshot awaiting publication, or the zero Snapshot if none exists.
func (w *Workspace) Pending() (Snapshot, error) {
	if err := w.prepare(); err != nil {
		return Snapshot{}, errors.Prefix("backup workspace", err)
	}

	entries, err := io.ReadDir(w.root.FS(), ".")
	if err != nil {
		return Snapshot{}, err
	}

	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}

		staged, ok := parseSnapshot(entry.Name())
		if ok {
			return staged, nil
		}
	}
	return Snapshot{}, nil
}

// Capture stages a consistent copy of the live database and returns its identity.
// Finish publishing or removing a pending capture before starting another.
func (w *Workspace) Capture(ctx context.Context) (_ Snapshot, err error) {
	captured := time.Now().UTC()
	if err := w.reclaimWorking(ctx); err != nil {
		return Snapshot{}, err
	}

	attempt, err := w.newAttempt()
	if err != nil {
		return Snapshot{}, err
	}

	path := w.fs.Join(attempt, "snapshot.duckdb")
	if err := w.db.Copy(ctx, w.fs.Join(w.path, path)); err != nil {
		// DuckDB may still own the file if detach failed. Reclaim it before the next capture.
		return Snapshot{}, err
	}
	defer func() {
		err = errors.Join(err, w.root.RemoveAll(workingDir))
	}()

	if err := w.checkDirectory("."); err != nil {
		return Snapshot{}, err
	}

	compressed := w.fs.Join(attempt, strings.Concat("snapshot", databaseExtension, ".", w.compressor))
	if err := w.compressSnapshot(ctx, compressed, path); err != nil {
		return Snapshot{}, err
	}

	checksum, err := w.seal(ctx, compressed)
	if err != nil {
		return Snapshot{}, err
	}

	staged := Snapshot{captured: captured, checksum: checksum, compressor: w.compressor}
	if err := w.root.Rename(compressed, staged.Name()); err != nil {
		return Snapshot{}, err
	}

	return staged, syncDirectory(w.root)
}

// Remove deletes a staged snapshot from this workspace. Its R2 objects are unaffected.
func (w *Workspace) Remove(s Snapshot) error {
	if err := w.prepare(); err != nil {
		return err
	}

	if err := w.root.Remove(s.Name()); err != nil {
		return err
	}

	return syncDirectory(w.root)
}

// openStagedSnapshot checks the stored bytes and rewinds the file for upload.
// The caller closes the returned file.
func (w *Workspace) openStagedSnapshot(ctx context.Context, snapshot Snapshot) (_ *os.File, _ int64, err error) {
	if err := w.checkDirectory("."); err != nil {
		return nil, 0, err
	}

	file, err := w.root.Open(snapshot.Name())
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, file.Close())
		}
	}()

	checksum, size, err := snapshotChecksum(ctx, file)
	if err != nil {
		return nil, 0, err
	}
	if checksum != snapshot.checksum {
		return nil, 0, errSnapshotUnusable
	}
	if _, err := file.Seek(0, 0); err != nil {
		return nil, 0, err
	}

	if err := w.checkDirectory("."); err != nil {
		return nil, 0, err
	}

	return file, size, nil
}

// retireSnapshot expires covered rows after remote verification and removes
// the staged copy. It returns the expiration warning followed by any error
// that fails the publication pass.
func (w *Workspace) retireSnapshot(ctx context.Context, snapshot Snapshot, retention *Retention) (error, error) {
	if err := w.checkDirectory("."); err != nil {
		return nil, err
	}

	// The verified remote snapshot remains usable if local expiration is skipped.
	expirationErr := w.expireCoveredRows(ctx, snapshot, retention)
	if err := ctx.Err(); err != nil {
		return expirationErr, err
	}

	return expirationErr, w.Remove(snapshot)
}

func (w *Workspace) expireCoveredRows(ctx context.Context, snapshot Snapshot, retention *Retention) error {
	checksum, err := w.seal(ctx, snapshot.Name())
	if err != nil {
		return err
	}
	if checksum != snapshot.checksum {
		return errors.New("staged snapshot checksum mismatch")
	}

	attempt, err := w.newAttempt()
	if err != nil {
		return err
	}
	defer func() {
		_ = w.root.RemoveAll(workingDir)
	}()

	path := w.fs.Join(attempt, "snapshot.duckdb")
	if err := w.decompressSnapshot(ctx, path, snapshot); err != nil {
		return errors.Prefix("decompress snapshot", err)
	}
	if err := w.checkDirectory(attempt); err != nil {
		return err
	}

	retention.Expire(ctx, w.fs.Join(w.path, path))
	return nil
}

func (w *Workspace) seal(ctx context.Context, path string) (_ string, err error) {
	file, err := w.root.Open(path)
	if err != nil {
		return strings.Empty, err
	}
	defer func() {
		err = errors.Join(err, file.Close())
	}()

	if err := file.Sync(); err != nil {
		return strings.Empty, err
	}

	checksum, _, err := snapshotChecksum(ctx, file)
	return checksum, err
}
