package backup

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"

	"github.com/alexfalkowski/einblick/v2/internal/duckdb"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

const (
	captureLayout = "20060102T150405.000000000Z"
	fileSuffix    = ".duckdb"
	workingDir    = ".working"
	directoryMode = 0o700
)

type workspace struct {
	fs   *os.FS
	db   *duckdb.DB
	root *os.Root
	path string
}

type snapshot struct {
	captured time.Time
	checksum string
}

func (s snapshot) name() string {
	return strings.Concat(s.captured.Format(captureLayout), "-", s.checksum, fileSuffix)
}

func (w *workspace) prepare() error {
	if w.root != nil {
		return w.checkDirectory(".")
	}

	for _, path := range []string{w.fs.Dir(w.path), w.path} {
		if err := w.prepareDirectory(path); err != nil {
			return err
		}
	}

	root, err := os.OpenRoot(w.path)
	if err != nil {
		return err
	}
	w.root = root
	if err := w.checkDirectory("."); err != nil {
		w.root = nil
		return errors.Join(err, root.Close())
	}
	return nil
}

func (w *workspace) prepareDirectory(path string) error {
	if err := w.fs.Mkdir(path, directoryMode); err != nil && !errors.Is(err, io.ErrExist) {
		return err
	}

	info, err := w.fs.Lstat(path)
	if err != nil {
		return err
	}

	return validateDirectory(path, info)
}

func (w *workspace) checkDirectory(name string) error {
	opened, err := w.root.Stat(name)
	if err != nil {
		return err
	}

	path := w.fs.Join(w.path, name)
	current, err := w.fs.Lstat(path)
	if err != nil {
		return errors.Prefix("snapshot staging directory changed since startup", err)
	}
	if !w.fs.SameFile(current, opened) {
		return errors.New("snapshot staging directory changed since startup: " + path)
	}

	return validateDirectory(path, opened)
}

func validateDirectory(path string, info os.FileInfo) error {
	if !info.IsDir() {
		return errors.New("snapshot staging requires a directory at " + path)
	}
	return nil
}

func (w *workspace) pending() (snapshot, error) {
	if err := w.prepare(); err != nil {
		return snapshot{}, errors.Prefix("backup workspace", err)
	}

	entries, err := io.ReadDir(w.root.FS(), ".")
	if err != nil {
		return snapshot{}, err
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
	return snapshot{}, nil
}

func (w *workspace) capture(ctx context.Context, captured time.Time) (_ snapshot, err error) {
	if err := w.reclaimWorking(ctx); err != nil {
		return snapshot{}, err
	}

	// DuckDB needs a filesystem path. Create an unpredictable child in the pinned directory
	// so a replacement workspace cannot already contain the destination parent.
	attempt := w.fs.Join(workingDir, rand.Text())
	if err := w.root.MkdirAll(attempt, directoryMode); err != nil {
		return snapshot{}, err
	}
	if err := w.checkDirectory(attempt); err != nil {
		return snapshot{}, err
	}

	path := w.fs.Join(attempt, "snapshot.duckdb")
	if err := w.db.Copy(ctx, w.fs.Join(w.path, path)); err != nil {
		// DuckDB may still own the file if detach failed. Reclaim it before the next capture.
		return snapshot{}, err
	}
	defer func() {
		err = errors.Join(err, w.root.RemoveAll(workingDir))
	}()

	if err := w.checkDirectory("."); err != nil {
		return snapshot{}, err
	}

	checksum, err := w.seal(ctx, path)
	if err != nil {
		return snapshot{}, err
	}

	staged := snapshot{captured: captured, checksum: checksum}
	if err := w.root.Rename(path, staged.name()); err != nil {
		return snapshot{}, err
	}
	return staged, syncDirectory(w.root)
}

func (w *workspace) reclaimWorking(ctx context.Context) error {
	if err := w.checkDirectory("."); err != nil {
		return err
	}

	_, err := w.root.Lstat(workingDir)
	if errors.Is(err, io.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	if err := w.db.DiscardCopy(ctx); err != nil {
		return err
	}

	return w.root.RemoveAll(workingDir)
}

func (w *workspace) seal(ctx context.Context, path string) (_ string, err error) {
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

func (w *workspace) remove(s snapshot) error {
	if err := w.checkDirectory("."); err != nil {
		return err
	}
	if err := w.root.Remove(s.name()); err != nil {
		return err
	}
	return syncDirectory(w.root)
}

func parseSnapshot(name string) (snapshot, bool) {
	if !strings.HasSuffix(name, fileSuffix) {
		return snapshot{}, false
	}
	timestamp, checksum, ok := strings.Cut(strings.TrimSuffix(name, fileSuffix), "-")
	if !ok || len(checksum) != sha256.Size*2 || checksum != strings.ToLower(checksum) {
		return snapshot{}, false
	}
	if _, err := hex.DecodeString(checksum); err != nil {
		return snapshot{}, false
	}
	captured, err := time.Parse(captureLayout, timestamp)
	if err != nil {
		return snapshot{}, false
	}

	parsed := snapshot{captured: captured, checksum: checksum}
	return parsed, parsed.name() == name
}

func snapshotChecksum(ctx context.Context, file io.Reader) (string, int64, error) {
	hash := sha256.New()

	size, err := io.Copy(hash, contextReader{ctx: ctx, reader: file})
	if err != nil {
		return strings.Empty, 0, err
	}

	return hex.EncodeToString(hash.Sum(nil)), size, nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func syncDirectory(root *os.Root) error {
	file, err := root.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(file.Sync(), file.Close())
}
